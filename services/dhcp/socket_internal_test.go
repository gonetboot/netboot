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
	"net"
	"net/netip"
	"slices"
	"testing"

	"golang.org/x/net/ipv4"

	"github.com/gonetboot/netboot/testsupport/check"
)

func TestAnAnswerGoesWhereItIsHeard(t *testing.T) {
	t.Parallel()
	addr := netip.MustParseAddr
	const all = "255.255.255.255:68"
	for name, c := range map[string]struct {
		packet packet
		from   string
		answer kind
		want   string
	}{
		"no address yet":                       {packet{}, "0.0.0.0:68", offer, all},
		"no address yet, and it says so":       {packet{flags: broadcastFlag}, "0.0.0.0:68", ack, all},
		"more time for its address":            {packet{has: addr("10.20.1.21")}, "10.20.1.21:68", ack, "10.20.1.21:68"},
		"the same, but it hears only all":      {packet{has: addr("10.20.1.21"), flags: broadcastFlag}, "10.20.1.21:68", ack, all},
		"refused the address it has":           {packet{has: addr("10.20.1.21")}, "10.20.1.21:68", nak, all},
		"from a port of its own":               {packet{has: addr("10.20.1.21")}, "10.20.1.21:4011", ack, "10.20.1.21:4011"},
		"from a port of its own, refused":      {packet{}, "10.20.1.21:4011", nak, "10.20.1.21:4011"},
		"from a port of its own, no address":   {packet{}, "0.0.0.0:4011", offer, all},
		"through a relay":                      {packet{relay: addr("10.30.0.1")}, "10.30.0.1:67", offer, "10.30.0.1:67"},
		"through a relay with other addresses": {packet{relay: addr("10.30.0.1"), has: addr("10.30.0.21")}, "10.40.0.1:51000", ack, "10.30.0.1:67"},
		"through a relay, refused":             {packet{relay: addr("10.30.0.1"), has: addr("10.30.0.21")}, "10.30.0.1:67", nak, "10.30.0.1:67"},
	} {
		check.Equal(t, name, destination(&c.packet, netip.MustParseAddrPort(c.from), c.answer).String(), c.want)
	}
}

// loopback is the number of the interface that this machine talks to itself on.
func loopback(t *testing.T) int {
	t.Helper()
	interfaces := check.Must[[]net.Interface](t)(net.Interfaces())
	i := slices.IndexFunc(interfaces, func(i net.Interface) bool { return i.Flags&net.FlagLoopback != 0 })
	if i < 0 {
		t.Skip("this machine does not talk to itself")
	}
	return interfaces[i].Index
}

// This is as much as can be said of an answer to everybody without giving it.
func TestAnAnswerLeavesWhereTheMachineWasHeard(t *testing.T) {
	t.Parallel()
	home, nobody, loopback := netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("192.0.2.1"), loopback(t)
	straight := netip.MustParseAddrPort("127.0.0.1:4011")
	for name, c := range map[string]struct {
		at     arrival
		to     netip.AddrPort
		server netip.Addr
		want   ipv4.ControlMessage
	}{
		"to everybody":                            {arrival{to: everybody.Addr(), on: loopback}, everybody, home, ipv4.ControlMessage{IfIndex: loopback, Src: home.AsSlice()}},
		"to everybody, for a server elsewhere":    {arrival{to: everybody.Addr(), on: loopback}, everybody, nobody, ipv4.ControlMessage{IfIndex: loopback}},
		"to everybody, on a network that is gone": {arrival{on: 1 << 30}, everybody, home, ipv4.ControlMessage{IfIndex: 1 << 30}},
		"to one":                        {arrival{to: home, on: loopback}, straight, nobody, ipv4.ControlMessage{Src: home.AsSlice()}},
		"to one that asked everybody":   {arrival{to: everybody.Addr(), on: loopback}, straight, nobody, ipv4.ControlMessage{}},
		"to one, when nothing is known": {arrival{}, straight, home, ipv4.ControlMessage{}},
	} {
		check.Equal(t, name, *c.at.way(c.to, c.server), c.want)
	}
}

func TestTheSystemSaysHowAPacketCameIn(t *testing.T) {
	t.Parallel()
	s := check.Must[*socket](t)(listen(t.Context(), "127.0.0.1:0"))
	defer func() { _ = s.Close() }()
	if !s.knowsWay {
		t.Skip("this system does not say")
	}
	var dialer net.Dialer
	machine := check.Must[*net.UDPConn](t)(dialer.DialUDP(t.Context(), "udp4", netip.AddrPort{}, s.at))
	defer func() { _ = machine.Close() }()
	check.Must[int](t)(machine.Write([]byte("netboot")))

	n, at, err := s.read(make([]byte, 100))
	check.OK(t, err)
	check.Equal(t, "how much came", n, 7)
	check.Equal(t, "who sent it", at.from, machine.LocalAddr().(*net.UDPAddr).AddrPort())
	check.Equal(t, "to which address", at.to.String(), "127.0.0.1")
	check.Equal(t, "the addresses where it was heard", addressesOn(at.on)[0].String(), "127.0.0.1")
}

func TestAMachineIsToldTheAddressItCanReachThisServerAt(t *testing.T) {
	t.Parallel()
	addr, network := netip.MustParseAddr, netip.MustParsePrefix
	s := Server{o: Options{ServerIP: addr("10.20.0.5")}}
	heard := arrival{on: loopback(t)}
	for name, c := range map[string]struct {
		packet  packet
		network netip.Prefix
		want    string
	}{
		"on the network of that address":          {packet{}, network("10.20.0.0/22"), "10.20.0.5"},
		"on another that this machine is on":      {packet{}, network("127.0.0.0/8"), "127.0.0.1"},
		"on one that it is not on":                {packet{}, network("10.30.0.0/24"), "10.20.0.5"},
		"through a relay, whatever network it is": {packet{relay: addr("127.0.0.9")}, network("127.0.0.0/8"), "10.20.0.5"},
	} {
		check.Equal(t, name, s.reachable(&c.packet, c.network, heard).String(), c.want)
	}
}
