// Copyright Netboot Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package networkboot_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

const at = "/api/v1/settings/network-boot"

type body = map[string]string

type networkBoot struct {
	Settings, Fixed map[string]string
	Address         string
	GivesOut        bool `json:"gives_out"`
	TFTP, DHCP      struct {
		Status    string
		Since     *time.Time
		Addresses []string
		Why       string
	}
}

func TestAnAdminSetsHowMachinesFindTheServer(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t, func(c *config.Config) {
		c.Addr, c.Settings = "10.20.0.5:8080", body{"DHCP_ADDR": "127.0.0.1:0"}
	})
	admin := server.As(models.RoleAdmin)
	got := apptest.Read[networkBoot](admin.Survive("GET", at, nil).Is(200))
	want := body{
		"tftp_enabled": "true", "tftp_addr": "", "dhcp_mode": "off", "dhcp_addr": "127.0.0.1:0", "dhcp_proxy_addr": "", "dhcp_server_ip": "", "media_allowed_cidrs": "",
	}
	check.Equal(t, "what the settings say", got.Settings, want)
	check.Equal(t, "what the environment says", got.Fixed, body{"dhcp_addr": "DHCP_ADDR"})
	check.Equal(t, "where machines find it", got.Address, "10.20.0.5")
	check.True(t, "no network gives any addresses out", !got.GivesOut)
	check.Equal(t, "how TFTP is, which nobody has started", []any{got.TFTP.Status, got.TFTP.Since, got.TFTP.Addresses, got.TFTP.Why},
		[]any{"off", (*time.Time)(nil), []string{}, ""})

	seed.Network(t, server.DB, "Lab", "10.40.0.0/24", func(n *models.Network) { n.RangeFrom, n.RangeTo = seed.IP("10.40.0.10"), seed.IP("10.40.0.20") })
	got = apptest.Read[networkBoot](admin.Survive("PATCH", at, body{"dhcp_mode": "server", "media_allowed_cidrs": "10.40.0.0/24"}).Is(200))
	want["dhcp_mode"], want["media_allowed_cidrs"] = "server", "10.40.0.0/24"
	check.Equal(t, "what they say then", got.Settings, want)
	check.True(t, "a network gives some out", got.GivesOut)

	wrong := apptest.Read[response.ErrorBody](admin.Patch(at, body{"dhcp_addr": "67", "tftp_addr": "0"}).Is(422))
	check.Contains(t, wrong.Fields["dhcp_addr"], "DHCP_ADDR says this")
	check.Contains(t, wrong.Fields["tftp_addr"], "from 1 to 65535")
	got = apptest.Read[networkBoot](admin.Survive("POST", at, nil).Is(200))
	check.Equal(t, "how TFTP is, which there is nothing to try again of", got.TFTP.Status, "off")
	admin.Patch(at, body{"public_url": "http://10.20.0.5"}).Is(400)
	admin.Patch(at, "nonsense").Is(400)
}

// None of them runs here, because the machines on the network of this computer ask at these ports.
func TestEachOfThePortsThatMachinesAskAtIsForOneOnly(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t, func(c *config.Config) { c.Ports = config.Ports{TFTP: ":69", DHCP: ":67", DHCPProxy: ":4011"} })
	admin := server.As(models.RoleAdmin)
	for name, port := range map[string]string{"tftp_addr": "67", "dhcp_addr": "4011", "dhcp_proxy_addr": "69"} {
		change := body{"dhcp_mode": "proxy", "dhcp_server_ip": "10.20.0.5", name: port}
		wrong := apptest.Read[response.ErrorBody](admin.Patch(at, change).Is(422))
		check.Contains(t, wrong.Fields[name], "Each of them needs its own.")
	}
}

// All of them listen where only this computer can ask, on whatever ports are free.
func TestItSaysWhatRunsAndWhatDoesNot(t *testing.T) {
	t.Parallel()
	other, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "udp4", "127.0.0.1:0")
	check.OK(t, err)
	defer func() { _ = other.Close() }()
	folder := t.TempDir()
	server := apptest.Start(t, func(c *config.Config) {
		c.DataDir = folder
		c.Settings = body{
			"TFTP_ADDR": other.LocalAddr().String(), "DHCP_MODE": "proxy", "DHCP_ADDR": "127.0.0.1:0", "DHCP_PROXY_ADDR": "127.0.0.1:0",
			"DHCP_SERVER_IP": "10.20.0.5",
		}
	})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.App.Run(ctx) }()
	defer func() { stop(); check.OK(t, <-done) }()

	admin := server.As(models.RoleAdmin)
	var got networkBoot
	for began := time.Now(); got.TFTP.Status != "failed" || got.DHCP.Status != "listening"; time.Sleep(time.Millisecond) {
		check.True(t, "it runs", time.Since(began) < 10*time.Second)
		got = apptest.Read[networkBoot](admin.Get(at).Is(200))
	}
	check.Contains(t, got.TFTP.Why, "Something else on this server already uses port")
	check.Equal(t, "where TFTP is", got.TFTP.Addresses, []string{})
	check.Equal(t, "at how many ports DHCP is", len(got.DHCP.Addresses), 2)
	check.True(t, "it says since when", time.Since(*got.DHCP.Since) < time.Minute)

	check.OK(t, other.Close())
	got = apptest.Read[networkBoot](admin.Post(at, nil).Is(200))
	check.Equal(t, "where TFTP is once it was tried again", got.TFTP.Addresses, []string{other.LocalAddr().String()})
	check.Equal(t, "why it is not", got.TFTP.Why, "")
	_, err = os.Stat(filepath.Join(folder, "media"))
	check.OK(t, err)
}
