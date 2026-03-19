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
	"context"
	"net"
	"net/netip"

	"github.com/gonetboot/netboot/services/settings"
)

// address is where machines are told to find this server: where somebody has said, or else
// where it finds itself to be.
func (s *Service) address(ctx context.Context, now settings.Values) netip.Addr {
	if now.ServerIP.IsValid() {
		return now.ServerIP
	}
	return s.found(ctx)
}

// found is the only address that this server serves HTTP at, if it was told one. Otherwise it is
// the one that its default route leaves from, or the only one that it has. While there is
// neither, such as when somebody pulls its cable, it is still the last that was found.
func (s *Service) found(ctx context.Context) netip.Addr {
	if at, err := netip.ParseAddrPort(s.o.Addr); err == nil && reachable(at.Addr()) {
		return at.Addr()
	}
	addr := s.wayOut(ctx)
	if !reachable(addr) {
		addr = only(s.o.Own())
	}
	if !addr.IsValid() {
		last, _ := s.lastFound.Load().(netip.Addr)
		return last
	}
	s.lastFound.Store(addr)
	return addr
}

// reachable reports whether an address can be one that machines reach a server at.
func reachable(addr netip.Addr) bool { return addr.Is4() && addr.IsGlobalUnicast() }

// only is the one address among these that can be reached, and none where there are more.
func only(all []netip.Addr) netip.Addr {
	var one netip.Addr
	for _, addr := range all {
		if reachable(addr) && one.IsValid() {
			return netip.Addr{}
		}
		if reachable(addr) {
			one = addr
		}
	}
	return one
}

// wayOut is the address that what goes to the rest of the world leaves this computer from. All
// that is done is to look up the way there: a UDP socket that is connected has sent nothing.
func wayOut(ctx context.Context) netip.Addr {
	conn, err := new(net.Dialer).DialContext(ctx, "udp4", "192.0.2.1:9") // which nobody has
	if err != nil {
		return netip.Addr{}
	}
	defer func() { _ = conn.Close() }()
	return conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap() //nolint:forcetypeassert // it was asked for one
}

// script is where iPXE is sent, which fills in the MAC of the card that it came over.
func (s *Service) script(now settings.Values, at netip.Addr) string {
	base := now.PublicURL
	if base == "" {
		_, port, _ := net.SplitHostPort(s.o.Addr)
		base = "http://" + net.JoinHostPort(at.String(), port)
	}
	return base + "/boot.ipxe?mac=${netX/mac}"
}
