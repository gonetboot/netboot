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
	"strings"

	"github.com/gonetboot/netboot/services/settings"
)

// address is where machines are told to find this server: where somebody has said, or else
// where it finds itself to be.
func (s *Service) address(ctx context.Context, now settings.Values) netip.Addr {
	if now.ServerIP.IsValid() {
		return now.ServerIP
	}
	return s.found(ctx, now)
}

// found is the only address that machines have HTTP at, if it was told one. Otherwise it is the
// one that its default route leaves from, or the only one that it has. While there is neither,
// such as when somebody pulls its cable, it is still the last that was found.
func (s *Service) found(ctx context.Context, now settings.Values) netip.Addr {
	if at, err := netip.ParseAddrPort(s.httpAt(now)); err == nil && reachable(at.Addr()) {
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
	return s.base(now, at) + "/boot.ipxe?mac=${netX/mac}"
}

// base is what the address of anything begins with that machines fetch over HTTP, when they find
// this server at an address. It is where somebody has said, and nothing if nobody knows.
func (s *Service) base(now settings.Values, at netip.Addr) string {
	if now.PublicURL != "" || !at.IsValid() {
		return now.PublicURL
	}
	_, port, _ := net.SplitHostPort(s.httpAt(now))
	return "http://" + strings.TrimSuffix(net.JoinHostPort(at.String(), port), ":80")
}

// Base is the same for a machine that has reached this server already, at the address that is
// given. It can go on there, unless that is where the web interface is and machines have a port
// for themselves: whoever set that up can have HTTPS in front of the other one. The HTTPS of this
// server itself is for browsers, and what an installer goes on with may have none.
func (s *Service) Base(ctx context.Context, reached string) string {
	now := s.o.Settings.Now()
	came, _ := ctx.Value(cameTo{}).(string)
	if came == httpName || came == "" && now.HTTPAddr == "" {
		return cmp.Or(now.PublicURL, reached)
	}
	return cmp.Or(s.base(now, s.address(ctx, now)), reached)
}
