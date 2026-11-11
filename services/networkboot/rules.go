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

package networkboot

import (
	"cmp"
	"context"
	"net"
	"net/netip"
	"slices"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/settings"
)

// Where each of them listens: where somebody has said, or else where machines ask. For HTTP that
// is where the web interface is.
func (s *Service) httpAt(now settings.Values) string { return cmp.Or(now.HTTPAddr, s.o.Addr) }
func (s *Service) httpsAt(now settings.Values) string {
	return cmp.Or(now.HTTPS.Addr, s.o.HTTPSAddr)
}
func (s *Service) tftpAt(now settings.Values) string { return cmp.Or(now.TFTPAddr, s.o.TFTPAddr) }
func (s *Service) dhcpAt(now settings.Values) string { return cmp.Or(now.DHCPAddr, s.o.DHCPAddr) }
func (s *Service) proxyAt(now settings.Values) string {
	return cmp.Or(now.DHCPProxyAddr, s.o.ProxyAddr)
}

// Save changes the settings, if they can work that way. TFTP and DHCP go by them when it
// returns.
func (s *Service) Save(ctx context.Context, changes map[string]string) error {
	return s.o.Settings.Save(ctx, settings.NetworkBoot, changes, func(now settings.Values) apierr.Fields { return s.wrong(ctx, now) })
}

// place is where one of them listens.
type place struct {
	setting string // that says so
	who     string
	host    netip.Addr // which there is none of for all that this computer has
	port    string
	tcp     bool // whose ports are others than those of UDP
}

func placeOf(setting, who, addr string) place {
	host, port, _ := net.SplitHostPort(addr)
	at, _ := netip.ParseAddr(host)
	if at.IsUnspecified() {
		at = netip.Addr{}
	}
	return place{setting: setting, who: who, host: at, port: port, tcp: setting == "http_addr" || setting == "https_addr"}
}

func (p place) meets(other place) bool {
	return p.tcp == other.tcp && p.port == other.port && (p.host == other.host || !p.host.IsValid() || !other.host.IsValid())
}

// wrong is what cannot work of the settings, by the setting that says it. A port that another
// program has is not among that: it can be gone the next time.
func (s *Service) wrong(ctx context.Context, now settings.Values) apierr.Fields {
	var places []place
	listens := func(on bool, setting, who, said, usual string) {
		at := placeOf(setting, who, cmp.Or(said, usual))
		// Port 0 is any that is free. No machine would find it, so nobody may say it on a page.
		// Where a program for tests listens anyway, it is nobody else's.
		if on && at.port != "" && (said != "" || at.port != "0") {
			places = append(places, at)
		}
	}
	listens(now.HTTPAddr != "", "http_addr", "HTTP", now.HTTPAddr, "")
	listens(now.HTTPS.On, "https_addr", "HTTPS", now.HTTPS.Addr, s.o.HTTPSAddr)
	listens(now.TFTP, "tftp_addr", "TFTP", now.TFTPAddr, s.o.TFTPAddr)
	listens(now.DHCP != settings.DHCPOff, "dhcp_addr", "DHCP", now.DHCPAddr, s.o.DHCPAddr)
	listens(now.DHCP == settings.DHCPProxy, "dhcp_proxy_addr", "boot server requests", now.DHCPProxyAddr, s.o.ProxyAddr)

	wrong := apierr.Fields{}
	if own := placeOf("http_addr", "", now.HTTPAddr); own.port != "" && own.meets(placeOf("http_addr", "", s.o.Addr)) {
		wrong.Add("http_addr", "This is the port of the web interface, where machines are served without it.")
	}
	if own := placeOf("https_addr", "", s.httpsAt(now)); now.HTTPS.On && own.port != "0" && own.meets(placeOf("https_addr", "", s.o.Addr)) {
		wrong.Add("https_addr", "Netboot has plain HTTP at this port, which machines go on with. Choose another one.")
	}
	own := s.o.Own()
	for i, one := range places {
		if one.port == "0" {
			wrong.Add(one.setting, settings.NoPort)
		}
		if one.host.IsValid() && !one.host.IsLoopback() && len(own) > 0 && !slices.Contains(own, one.host.WithZone("")) {
			wrong.Add(one.setting, "This server does not have the address %s.", one.host)
		}
		for j, other := range places {
			if i != j && one.meets(other) {
				wrong.Add(one.setting, "This is the port of %s too. Each of them needs its own.", other.who)
			}
		}
	}
	if now.DHCP != settings.DHCPOff && !s.address(ctx, now).IsValid() {
		wrong.Add("dhcp_server_ip", "This server cannot tell which of its addresses machines can reach. Write it here.")
	}
	return wrong
}
