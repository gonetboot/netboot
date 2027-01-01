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
	"net/netip"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/testsupport/check"
)

// whereMachinesAsk is only for services that are not run, which none of these is. Otherwise the
// machines on the network of this computer would hear of it, and they are not ours.
func whereMachinesAsk(o *networkboot.Options) {
	o.TFTPAddr, o.DHCPAddr, o.ProxyAddr = ":69", ":67", ":4011"
}

func TestSettingsThatCannotWorkAreRefused(t *testing.T) {
	t.Parallel()
	const (
		noPort  = "A port is a number from 1 to 65535."
		noPlace = "This server cannot tell which of its addresses machines can reach. Write it here."
	)
	for name, c := range map[string]struct {
		change, wrong texts
	}{
		"port 0": {texts{"tftp_addr": "0", "http_addr": "0"}, texts{"tftp_addr": noPort, "http_addr": noPort}},
		"the port of the web interface": {
			texts{"http_addr": "10.20.0.5:8080"}, texts{"http_addr": "This is the port of the web interface, where machines are served without it."},
		},
		"an address of somebody else": {
			texts{"tftp_addr": "10.20.0.6:69", "dhcp_mode": "server", "dhcp_addr": "10.20.0.7:67", "http_addr": "10.20.0.8:80"},
			texts{
				"tftp_addr": "This server does not have the address 10.20.0.6.",
				"dhcp_addr": "This server does not have the address 10.20.0.7.",
				"http_addr": "This server does not have the address 10.20.0.8.",
			},
		},
		"the port that DHCP has already": {
			texts{"tftp_addr": "67", "dhcp_mode": "server"},
			texts{"tftp_addr": "This is the port of DHCP too. Each of them needs its own.", "dhcp_addr": "This is the port of TFTP too. Each of them needs its own."},
		},
		"one port at one address and at all": {
			texts{"dhcp_mode": "proxy", "dhcp_proxy_addr": "10.20.0.5:69"},
			texts{
				"tftp_addr":       "This is the port of boot server requests too. Each of them needs its own.",
				"dhcp_proxy_addr": "This is the port of TFTP too. Each of them needs its own.",
			},
		},
		"both of a proxy": {
			texts{"dhcp_mode": "proxy", "dhcp_proxy_addr": "0.0.0.0:67"},
			texts{
				"dhcp_addr":       "This is the port of boot server requests too. Each of them needs its own.",
				"dhcp_proxy_addr": "This is the port of DHCP too. Each of them needs its own.",
			},
		},
	} {
		h := start(t, nil, whereMachinesAsk)
		check.Equal(t, name, apierr.FieldsOf(h.Save(t.Context(), c.change)), c.wrong)
	}

	h := start(t, nil)
	h.Leaves(func() netip.Addr { return netip.Addr{} })
	check.Equal(t, "DHCP on a server that does not know where it is", apierr.FieldsOf(h.Save(t.Context(), texts{"dhcp_mode": "proxy"})), texts{"dhcp_server_ip": noPlace})
	check.OK(t, h.Save(t.Context(), texts{"dhcp_mode": "proxy", "dhcp_server_ip": "10.20.0.5"}))
}

func TestSettingsThatCanWorkAreNot(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]texts{
		"an address of its own":                 {"tftp_addr": "10.20.0.5:69", "dhcp_mode": "proxy", "dhcp_addr": "10.20.0.5:67"},
		"one of IPv6":                           {"tftp_addr": "[fe80::5%eth0]:69"},
		"one port at two addresses":             {"tftp_addr": "10.20.0.5:1067", "dhcp_mode": "server", "dhcp_addr": "192.168.7.1:1067"},
		"the port of what is off":               {"tftp_addr": "67"},
		"one port of TCP and of UDP":            {"tftp_addr": "1069", "http_addr": "1069"},
		"the port of what nobody asks a server": {"tftp_addr": "4011", "dhcp_mode": "server"},
		"whatever, while it is off":             {"tftp_enabled": "false", "tftp_addr": "10.20.0.6:0"},
	} {
		h := start(t, nil, whereMachinesAsk)
		if err := h.Save(t.Context(), change); err != nil {
			t.Errorf("%s should have been saved: %v", name, err)
		}
	}
}

// That is how the server for tests listens where no machine asks.
func TestAnyPortThatIsFreeIsForAProgramToSayAndNotForAPage(t *testing.T) {
	t.Parallel()
	h := start(t, nil, func(o *networkboot.Options) {
		o.TFTPAddr, o.DHCPAddr, o.ProxyAddr = "127.0.0.1:0", "127.0.0.1:0", "127.0.0.1:0"
	})
	check.OK(t, h.Save(t.Context(), texts{"dhcp_mode": "proxy"}))
	check.Equal(t, "said on a page", apierr.FieldsOf(h.Save(t.Context(), texts{"dhcp_addr": "127.0.0.1:0"})),
		texts{"dhcp_addr": "A port is a number from 1 to 65535."})
}

// The server may have had another address when somebody set it up.
func TestWhatDidNotWorkBeforeIsNotHeldAgainstAChange(t *testing.T) {
	t.Parallel()
	h := start(t, texts{"dhcp_mode": "server", "dhcp_addr": "10.20.0.9:69"}, whereMachinesAsk)
	h.Leaves(func() netip.Addr { return netip.Addr{} })
	check.OK(t, h.Save(t.Context(), texts{"media_allowed_cidrs": "10.20.0.0/16"}))
	check.Equal(t, "what is new is", apierr.FieldsOf(h.Save(t.Context(), texts{"tftp_addr": "10.20.0.9:69"})),
		texts{"tftp_addr": "This server does not have the address 10.20.0.9."})
	check.Equal(t, "what TFTP goes by", h.settings.Now().TFTPAddr, "")
	check.Equal(t, "what DHCP goes by", h.settings.Now().DHCP, settings.DHCPServer)
}
