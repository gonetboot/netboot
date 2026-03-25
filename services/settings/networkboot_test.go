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

package settings_test

import (
	"net/netip"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestMachinesFindTheServerWithoutAnythingSet(t *testing.T) {
	t.Parallel()
	said, fixed := start(t, testsupport.OpenDB(t), nil).Texts(settings.NetworkBoot)
	check.Equal(t, "what the page says", said, texts{
		"tftp_enabled": "true", "tftp_addr": "", "dhcp_mode": "off", "dhcp_addr": "", "dhcp_proxy_addr": "", "dhcp_server_ip": "", "media_allowed_cidrs": "",
	})
	check.Equal(t, "what the environment says", fixed, texts{})
}

func TestEachIsKeptTheOneWayItIsWritten(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	s := start(t, gdb, nil)
	for typed, kept := range map[string]string{
		"1069": ":1069", " :1069 ": ":1069", "0.0.0.0:0069": "0.0.0.0:69", " 10.20.0.5:69": "10.20.0.5:69", "[2001:db8::5]:69": "[2001:db8::5]:69", " ": "",
	} {
		check.OK(t, s.Save(t.Context(), settings.NetworkBoot, texts{"tftp_addr": typed}))
		check.Equal(t, "where TFTP listens when somebody writes "+typed, s.Now().TFTPAddr, kept)
	}
	for typed, mode := range map[string]settings.DHCPMode{
		"PROXY": settings.DHCPProxy, " server ": settings.DHCPServer, "Off": settings.DHCPOff, "": settings.DHCPOff,
	} {
		check.OK(t, s.Save(t.Context(), settings.NetworkBoot, texts{"dhcp_mode": typed}))
		check.Equal(t, "how DHCP is answered when somebody writes "+typed, s.Now().DHCP, mode)
	}
	for typed, on := range map[string]bool{"False": false, "TRUE": true, " 0": false, "": true} {
		check.OK(t, s.Save(t.Context(), settings.NetworkBoot, texts{"tftp_enabled": typed}))
		check.Equal(t, "whether TFTP is answered when somebody writes "+typed, s.Now().TFTP, on)
	}

	want := texts{
		"tftp_enabled": "false", "tftp_addr": ":1069", "dhcp_mode": "proxy", "dhcp_addr": "10.20.0.5:1067", "dhcp_proxy_addr": ":14011",
		"dhcp_server_ip": "10.20.0.5", "media_allowed_cidrs": "10.20.0.0/16, 10.30.0.7",
	}
	check.OK(t, s.Save(t.Context(), settings.NetworkBoot, texts{
		"tftp_enabled": "false", "tftp_addr": "1069", "dhcp_mode": "proxy", "dhcp_addr": "10.20.0.5:1067", "dhcp_proxy_addr": "14011",
		"dhcp_server_ip": " 10.20.0.5 ", "media_allowed_cidrs": "10.20.0.9/16 10.30.0.7",
	}))
	said, _ := start(t, gdb, nil).Texts(settings.NetworkBoot)
	check.Equal(t, "what is there after a restart", said, want)
}

func TestWhatNoMachineCouldAskAtIsRefused(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), nil)
	for name, wrong := range map[string]map[string]string{
		"tftp_enabled": {"of": "true or false"},
		"tftp_addr": {
			"10.20.0.5": "Write a port, or an address and a port", "10.20.0.5:": "Write a port", "tftp": "Write a port", "2001:db8::5": "Write a port",
			"boot.example.net:69": "Write a port", "65536": "from 1 to 65535", ":100000": "from 1 to 65535",
		},
		"dhcp_mode":       {"on": "off, proxy and server"},
		"dhcp_addr":       {"[::]:67": "IPv4 only", "10.20.0.5": "Write a port"},
		"dhcp_proxy_addr": {"[2001:db8::5]:4011": "IPv4 only"},
		"dhcp_server_ip": {
			"boot.example.net": "not an address", "2001:db8::5": "not an address", "0.0.0.0": "not an address",
			"127.0.0.1": "not an address", "255.255.255.255": "not an address", "224.0.0.1": "not an address",
		},
		"media_allowed_cidrs": {"10.20.0.0/33": "neither an address nor a network"},
	} {
		for text, says := range wrong {
			check.Field(t, s.Save(t.Context(), settings.NetworkBoot, texts{name: text}), name, says)
		}
	}
	check.Fails(t, settings.Check(texts{"TFTP_ENABLED": "of", "DHCP_MODE": "on"}), `TFTP_ENABLED is "of"`, `DHCP_MODE is "on"`)
}

func TestWhatDoesNotFitTogetherIsRefused(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), texts{"DHCP_ADDR": ":1067"})
	same := func(now settings.Values) apierr.Fields {
		wrong := apierr.Fields{}
		if now.TFTPAddr == now.DHCPAddr {
			wrong.Add("tftp_addr", "This is the port of DHCP.")
			wrong.Add("dhcp_addr", "This is the port of TFTP.")
		}
		return wrong
	}
	err := s.Save(t.Context(), settings.NetworkBoot, texts{"tftp_addr": "1067"}, same)
	check.Equal(t, "what is wrong, but for what the environment says", apierr.FieldsOf(err), texts{"tftp_addr": "This is the port of DHCP."})
	check.Equal(t, "what came of it", s.Now().TFTPAddr, "")
	check.OK(t, s.Save(t.Context(), settings.NetworkBoot, texts{"tftp_addr": "1067"}))
	check.OK(t, s.Save(t.Context(), settings.NetworkBoot, texts{"dhcp_mode": "proxy"}, same))
	check.Equal(t, "something else can be changed all the same", s.Now().DHCP, settings.DHCPProxy)
}

func TestWhoMayBoot(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), nil)
	check.True(t, "anybody, when nobody has said who", s.Now().MayBoot(netip.MustParseAddr("203.0.113.9")))
	check.OK(t, s.Save(t.Context(), settings.NetworkBoot, texts{"media_allowed_cidrs": "10.20.0.0/16, 10.30.0.7, fe80::/10"}))
	for addr, may := range map[string]bool{
		"10.20.4.1": true, "::ffff:10.20.4.1": true, "10.30.0.7": true, "fe80::1%eth0": true, "10.30.0.8": false, "2001:db8::1": false,
	} {
		check.Equal(t, addr, s.Now().MayBoot(netip.MustParseAddr(addr)), may)
	}
}
