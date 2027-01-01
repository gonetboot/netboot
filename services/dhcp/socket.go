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

package dhcp

import (
	"context"
	"net"
	"net/netip"
	"slices"

	"golang.org/x/net/ipv4"
)

const (
	serverPort  = 67
	machinePort = 68
)

// everybody is where a machine that has no address yet hears an answer.
var everybody = netip.AddrPortFrom(netip.AddrFrom4([4]byte{255, 255, 255, 255}), machinePort)

// socket is a port that machines are heard on.
type socket struct {
	*ipv4.PacketConn

	at netip.AddrPort

	// knowsWay is whether the system says on which network a packet came in, and sends the answer
	// out on the same. Windows does neither, and FreeBSD not the second.
	knowsWay bool
}

// arrival is how a packet came in.
type arrival struct {
	from netip.AddrPort // the machine, or a relay
	to   netip.Addr     // an address of this server, or everybody's; none if the system does not say
	on   int            // the number of the interface; 0 if the system does not say
}

func listen(ctx context.Context, addr string) (*socket, error) {
	var config net.ListenConfig
	conn, err := config.ListenPacket(ctx, "udp4", addr)
	if err != nil {
		return nil, err
	}
	s := &socket{PacketConn: ipv4.NewPacketConn(conn), at: conn.LocalAddr().(*net.UDPAddr).AddrPort()}
	out := ipv4.ControlMessage{IfIndex: 1}
	s.knowsWay = s.SetControlMessage(ipv4.FlagDst|ipv4.FlagInterface, true) == nil && out.Marshal() != nil
	return s, nil
}

func (s *socket) read(b []byte) (int, arrival, error) {
	n, about, from, err := s.ReadFrom(b)
	if err != nil {
		return 0, arrival{}, err
	}
	at := arrival{from: from.(*net.UDPAddr).AddrPort()}
	if about != nil {
		at.to, _ = netip.AddrFromSlice(about.Dst.To4())
		at.on = about.IfIndex
	}
	return n, at, nil
}

func (s *socket) send(answer []byte, to netip.AddrPort, how *ipv4.ControlMessage) error {
	_, err := s.WriteTo(answer, how, net.UDPAddrFromAddrPort(to))
	return err
}

// destination is where the answer to a packet goes.
func destination(p *packet, from netip.AddrPort, answer kind) netip.AddrPort {
	switch {
	case p.relay.IsValid():
		// The machine is on a network where only the relay can send something to everybody.
		return netip.AddrPortFrom(p.relay, serverPort)
	case from.Port() != machinePort && !from.Addr().IsUnspecified():
		// Firmware that has an address already can ask from a port of its own, and listens there.
		return from
	case answer != nak && p.flags&broadcastFlag == 0 && p.has.IsValid():
		return netip.AddrPortFrom(p.has, machinePort)
	default:
		// A machine without an address cannot be found by the one that it is to have.
		return everybody
	}
}

// way is how an answer leaves this computer. server is this server, as the machine knows it.
func (at arrival) way(to netip.AddrPort, server netip.Addr) *ipv4.ControlMessage {
	// It comes from the address that was asked, because some firmware listens to no other.
	from, on := at.to, 0
	if to == everybody {
		// Everybody is on every network. The machine is on the one it was heard on, and the system
		// would take the one that leads to the rest of the world.
		from, on = server, at.on
	}
	how := &ipv4.ControlMessage{IfIndex: on}
	// This computer cannot send from an address that it does not have, such as everybody's, or
	// that of a host which passes on to it what machines send there.
	if slices.Contains(addressesOn(on), from) {
		how.Src = from.AsSlice()
	}
	return how
}

// addressesOn is the addresses that this computer has on an interface, or on any for 0. There
// are none if the system does not say.
func addressesOn(number int) []netip.Addr {
	found, err := net.InterfaceAddrs()
	if number != 0 {
		on, failed := net.InterfaceByIndex(number)
		if failed != nil {
			return nil
		}
		found, err = on.Addrs()
	}
	if err != nil {
		return nil
	}
	var addrs []netip.Addr
	for _, f := range found {
		if network, ok := f.(*net.IPNet); ok {
			if addr, ok := netip.AddrFromSlice(network.IP.To4()); ok {
				addrs = append(addrs, addr)
			}
		}
	}
	return addrs
}
