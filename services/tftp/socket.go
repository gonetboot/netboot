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

package tftp

import (
	"context"
	"net"
	"net/netip"
	"strconv"

	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// socket is the port that requests come in on. It knows which address of this computer each
// was sent to.
type socket struct {
	conn net.PacketConn
	at   netip.AddrPort

	// One of the two reads from conn, by the kind of address that is.
	v4 *ipv4.PacketConn
	v6 *ipv6.PacketConn

	// tells is whether the system says where a packet was sent to. Windows does not.
	tells bool
}

func listen(ctx context.Context, addr string) (*socket, error) {
	var config net.ListenConfig
	conn, err := config.ListenPacket(ctx, "udp", addr)
	if err != nil {
		return nil, err
	}
	s := &socket{conn: conn, at: unmapped(conn.LocalAddr())}
	if s.at.Addr().Is4() {
		s.v4 = ipv4.NewPacketConn(conn)
		s.tells = s.v4.SetControlMessage(ipv4.FlagDst, true) == nil
	} else {
		s.v6 = ipv6.NewPacketConn(conn)
		s.tells = s.v6.SetControlMessage(ipv6.FlagDst|ipv6.FlagInterface, true) == nil
	}
	return s, nil
}

// unmapped is the address of a UDP socket. A socket for both kinds of address shows those of
// IPv4 as if they were IPv6.
func unmapped(addr net.Addr) netip.AddrPort {
	at := addr.(*net.UDPAddr).AddrPort()
	return netip.AddrPortFrom(at.Addr().Unmap(), at.Port())
}

// read waits for a packet, and says who sent it and which address they sent it to.
func (s *socket) read(packet []byte) (n int, client netip.AddrPort, asked netip.Addr, err error) {
	var from net.Addr
	asked = s.at.Addr()
	if s.v4 != nil {
		var about *ipv4.ControlMessage
		if n, about, from, err = s.v4.ReadFrom(packet); about != nil {
			asked, _ = netip.AddrFromSlice(about.Dst)
		}
	} else {
		var about *ipv6.ControlMessage
		if n, about, from, err = s.v6.ReadFrom(packet); about != nil {
			asked, _ = netip.AddrFromSlice(about.Dst)
			if asked.IsLinkLocalUnicast() {
				// Every interface can have the same address of this kind.
				asked = asked.WithZone(strconv.Itoa(about.IfIndex))
			}
		}
	}
	if err != nil {
		return 0, netip.AddrPort{}, netip.Addr{}, err
	}
	return n, unmapped(from), asked.Unmap(), nil
}

// single reports whether an address is that of one computer, and not a broadcast.
func single(addr netip.Addr) bool {
	return addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast() || addr.IsLoopback()
}

// dial opens the port that one request is answered from. It is on the address that was
// asked, because a client takes no notice of what comes from another. The system picks one
// only when that cannot be.
func dial(ctx context.Context, asked netip.Addr, client netip.AddrPort) (net.Conn, error) {
	var dialer net.Dialer
	if single(asked) {
		if conn, err := dialer.DialUDP(ctx, "udp", netip.AddrPortFrom(asked, 0), client); err == nil {
			return conn, nil
		}
	}
	return dialer.DialUDP(ctx, "udp", netip.AddrPort{}, client)
}
