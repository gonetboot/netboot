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

package dhcp_test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/testsupport/check"
)

// book is where the server in a test gets its addresses. It writes down what it is asked,
// and gives whatever the test says.
type book struct {
	give  func(r dhcp.Request) (*dhcp.Grant, error)
	asked chan asked
}

type asked struct {
	what string
	dhcp.Request
}

// here is what a machine is told when a test is not about that. The network is that of these
// tests, so it is one that this machine is on.
func here(dhcp.Request) (*dhcp.Grant, error) {
	return &dhcp.Grant{
		Address: netip.MustParseAddr("127.0.0.21"),
		Subnet:  netip.MustParsePrefix("127.0.0.0/24"),
		Lease:   12 * time.Hour,
	}, nil
}

func none(dhcp.Request) (*dhcp.Grant, error)    { return nil, nil }
func refused(dhcp.Request) (*dhcp.Grant, error) { return nil, dhcp.ErrRefused }
func broken(dhcp.Request) (*dhcp.Grant, error)  { return nil, errors.New("the database went away") }

func with(give func(dhcp.Request) (*dhcp.Grant, error)) *book {
	return &book{give: give, asked: make(chan asked, 100)}
}

func (b *book) look(what string, r dhcp.Request) (*dhcp.Grant, error) {
	if r.MAC.String() == last {
		return here(r)
	}
	// Some systems have more addresses on the interface that these tests use.
	if home := addrs("127.0.0.1"); slices.Contains(r.On, home[0]) {
		r.On = home
	}
	b.asked <- asked{what, r}
	return b.give(r)
}

func (b *book) Offer(_ context.Context, r dhcp.Request) (*dhcp.Grant, error) {
	return b.look("offer", r)
}

func (b *book) Confirm(_ context.Context, r dhcp.Request) (*dhcp.Grant, error) {
	return b.look("confirm", r)
}

func (b *book) Describe(_ context.Context, r dhcp.Request) (*dhcp.Grant, error) {
	return b.look("describe", r)
}

func (b *book) Forget(_ context.Context, mac net.HardwareAddr) error {
	_, err := b.look("forget", dhcp.Request{MAC: mac})
	return err
}

func (b *book) Release(_ context.Context, mac net.HardwareAddr, address netip.Addr) error {
	_, err := b.look("release", dhcp.Request{MAC: mac, Wants: address})
	return err
}

func (b *book) Decline(_ context.Context, mac net.HardwareAddr, address netip.Addr) error {
	_, err := b.look("decline", dhcp.Request{MAC: mac, Wants: address})
	return err
}

func addrs(list ...string) []netip.Addr {
	var out []netip.Addr
	for _, addr := range list {
		out = append(out, netip.MustParseAddr(addr))
	}
	return out
}

func TestAMachineIsGivenAnAddressAndAllThatGoesWithIt(t *testing.T) {
	t.Parallel()
	r := start(t, with(func(dhcp.Request) (*dhcp.Grant, error) {
		return &dhcp.Grant{
			Address:     netip.MustParseAddr("10.20.1.21"),
			Subnet:      netip.MustParsePrefix("10.20.0.0/22"),
			Router:      netip.MustParseAddr("10.20.0.1"),
			NameServers: addrs("10.20.0.2", "2001:db8::2", "10.20.0.3"),
			TimeServers: addrs("10.20.0.4"),
			Hostname:    "web01",
			Domain:      "example.net",
			MTU:         9000,
			Lease:       12 * time.Hour,
		}, nil
	}))
	want := answer{
		xid: 1, has: "0.0.0.0", given: "10.20.1.21", tftp: "0.0.0.0", relay: "0.0.0.0", mac: web01,
		options: map[byte]string{
			53: "\x02", 54: ip(serverIP), 97: guid,
			1: "\xff\xff\xfc\x00", 3: ip("10.20.0.1"), 6: ip("10.20.0.2") + ip("10.20.0.3"), 42: ip("10.20.0.4"),
			12: "web01", 15: "example.net", 26: "\x23\x28", 28: ip("10.20.3.255"),
			51: "\x00\x00\xa8\xc0", 58: "\x00\x00\x54\x60", 59: "\x00\x00\x93\xa8",
		},
		order: []byte{53, 54, 97, 1, 3, 6, 42, 12, 15, 26, 28, 51, 58, 59},
	}
	check.Equal(t, "what it is offered", r.ask(message{kind: discover, secs: 9, options: map[byte]string{97: guid}}), want)

	want.xid, want.options[53] = 2, "\x05"
	check.Equal(t, "what it has", r.ask(message{kind: request, secs: 9, options: map[byte]string{97: guid, 50: ip("10.20.1.21"), 54: ip(serverIP)}}), want)

	// It asks for more time from the address it has, and hears that in the answer.
	want.xid, want.has = 3, "10.20.1.21"
	check.Equal(t, "what it keeps", r.ask(message{kind: request, has: "10.20.1.21", options: map[byte]string{97: guid}}), want)
	r.Wait(t.Context())
	check.Equal(t, "how many began to boot", len(r.asked), 0)
}

func TestAMachineThatBootsIsToldWhatWithItsAddress(t *testing.T) {
	t.Parallel()
	r := start(t, with(here))
	for what, m := range map[string]message{
		"to begin with":             {kind: discover, options: map[byte]string{60: pxe}},
		"when it takes the address": {kind: request, options: map[byte]string{60: pxe, 50: ip("127.0.0.21"), 54: ip("127.0.0.1")}},
	} {
		got := r.ask(m)
		check.Equal(t, what+": its address", got.given, "127.0.0.21")
		check.Equal(t, what+": its bootloader", []string{got.file, got.options[67]}, []string{"ipxe/snponly-shim.efi", "ipxe/snponly-shim.efi"})
		// This server is on the same network here, with an address that machines there can reach.
		check.Equal(t, what+": where from", []string{got.tftp, got.options[66], got.options[54]}, []string{"127.0.0.1", "127.0.0.1", ip("127.0.0.1")})
		_, marked := got.options[60]
		check.True(t, what+": it is an ordinary answer, or the firmware asks again elsewhere", !marked)
	}
	check.Equal(t, "who began to boot", <-r.asked, web01+" ipxe/snponly-shim.efi")

	got := r.ask(message{kind: discover, options: map[byte]string{60: pxe, 175: "\x01"}})
	check.Equal(t, "what iPXE is sent", got.options[67], script)
	got = r.ask(message{kind: inform, has: "127.0.0.40", options: map[byte]string{60: pxe}})
	check.Equal(t, "what one is sent that only has a question", got.options[67], "")
	r.Wait(t.Context())
	check.Equal(t, "how many more began", len(r.asked), 0)
}

func TestAMachineOnAnotherNetworkIsToldTheAddressThisServerWasGiven(t *testing.T) {
	t.Parallel()
	r := start(t, with(func(dhcp.Request) (*dhcp.Grant, error) {
		return &dhcp.Grant{Address: netip.MustParseAddr("10.9.0.21"), Subnet: netip.MustParsePrefix("10.9.0.0/24")}, nil
	}))
	got := r.ask(message{kind: discover, options: map[byte]string{60: pxe}})
	check.Equal(t, "the server", []string{got.options[54], got.tftp}, []string{ip(serverIP), serverIP})
}

func TestAMachineCanBeToldOfLessThanItsNetwork(t *testing.T) {
	t.Parallel()
	r := start(t, with(func(dhcp.Request) (*dhcp.Grant, error) {
		return &dhcp.Grant{
			Address: netip.MustParseAddr("10.20.1.21"),
			Subnet:  netip.MustParsePrefix("10.20.0.0/22"), Mask: netip.MustParsePrefix("10.20.1.0/25"),
		}, nil
	}))
	got := r.ask(message{kind: discover})
	check.Equal(t, "the mask", got.options[1], "\xff\xff\xff\x80")
	check.Equal(t, "everybody's address", got.options[28], ip("10.20.1.127"))
}

func TestAMachineThatHasAnAddressIsToldTheRest(t *testing.T) {
	t.Parallel()
	r := start(t, with(func(dhcp.Request) (*dhcp.Grant, error) {
		return &dhcp.Grant{Subnet: netip.MustParsePrefix("10.20.0.0/22"), Router: netip.MustParseAddr("10.20.0.1")}, nil
	}))
	got := r.ask(message{kind: inform, has: "10.20.1.40"})
	check.Equal(t, "the answer", got, answer{
		xid: 1, has: "10.20.1.40", given: "0.0.0.0", tftp: "0.0.0.0", relay: "0.0.0.0", mac: web01,
		options: map[byte]string{53: "\x05", 54: ip(serverIP), 1: "\xff\xff\xfc\x00", 3: ip("10.20.0.1")},
		order:   []byte{53, 54, 1, 3},
	})
}

func TestAMachineIsRefusedAnAddressThatIsNotItsOwn(t *testing.T) {
	t.Parallel()
	r := start(t, with(refused))
	want := answer{
		xid: 1, flags: 0x8000, has: "0.0.0.0", given: "0.0.0.0", tftp: "0.0.0.0", relay: "0.0.0.0", mac: web01,
		options: map[byte]string{53: "\x06", 54: ip(serverIP), 97: guid},
		order:   []byte{53, 54, 97},
	}
	wants := message{kind: request, secs: 9, has: "10.20.1.21", options: map[byte]string{60: pxe, 97: guid}}
	check.Equal(t, "the refusal", r.ask(wants), want)

	// It knows this server by the address it asks for, which can be another one.
	wants.options[54] = ip("127.0.0.1")
	want.xid, want.options[54] = 2, ip("127.0.0.1")
	check.Equal(t, "the refusal by that name", r.ask(wants), want)
}

func TestOnlyAMachineThatAsksForAnAddressIsRefusedIt(t *testing.T) {
	t.Parallel()
	start(t, with(refused)).silent(map[string]message{
		"one that looks for a server": {kind: discover, options: map[byte]string{60: pxe}},
		"one with a question":         {kind: inform, has: "10.20.1.40"},
	})
}

func TestWhatAMachineSaysIsPassedOn(t *testing.T) {
	t.Parallel()
	mac := check.Must[net.HardwareAddr](t)(net.ParseMAC(web01))
	for name, c := range map[string]struct {
		says message
		want asked
	}{
		"it looks for a server": {
			message{kind: discover, options: map[byte]string{12: "web01"}},
			asked{"offer", dhcp.Request{MAC: mac, On: addrs("127.0.0.1"), Hostname: "web01"}},
		},
		"it looks for a server, and names one before it has an offer": {
			message{kind: discover, options: map[byte]string{54: ip(serverIP)}},
			asked{"offer", dhcp.Request{MAC: mac, On: addrs("127.0.0.1")}},
		},
		"it would like the address it had": {
			message{kind: discover, options: map[byte]string{50: ip("10.20.1.21")}},
			asked{"offer", dhcp.Request{MAC: mac, On: addrs("127.0.0.1"), Wants: netip.MustParseAddr("10.20.1.21")}},
		},
		"it comes through a relay": {
			message{kind: discover, relay: "10.30.0.1", has: "10.30.0.21"},
			asked{"offer", dhcp.Request{MAC: mac, On: addrs("10.30.0.1"), Wants: netip.MustParseAddr("10.30.0.21")}},
		},
		"it takes what this server offered": {
			message{kind: request, options: map[byte]string{50: ip("10.20.1.21"), 54: ip(serverIP)}},
			asked{"confirm", dhcp.Request{MAC: mac, On: addrs("127.0.0.1"), Wants: netip.MustParseAddr("10.20.1.21"), Named: true}},
		},
		"it takes it, and knows this server by another address": {
			message{kind: request, options: map[byte]string{50: ip("10.20.1.21"), 54: ip("127.0.0.1")}},
			asked{"confirm", dhcp.Request{MAC: mac, On: addrs("127.0.0.1"), Wants: netip.MustParseAddr("10.20.1.21"), Named: true}},
		},
		"it takes what another offered": {
			message{kind: request, options: map[byte]string{50: ip("10.20.1.21"), 54: ip("10.20.0.1")}},
			asked{"forget", dhcp.Request{MAC: mac}},
		},
		"it wants more time": {
			message{kind: request, has: "10.40.0.21"},
			asked{"confirm", dhcp.Request{MAC: mac, On: addrs("10.40.0.21"), Wants: netip.MustParseAddr("10.40.0.21")}},
		},
		"it has a question": {
			message{kind: inform, has: "10.40.0.21"},
			asked{"describe", dhcp.Request{MAC: mac, On: addrs("10.40.0.21"), Wants: netip.MustParseAddr("10.40.0.21")}},
		},
		"it is done with its address": {
			message{kind: release, has: "10.20.1.21"},
			asked{"release", dhcp.Request{MAC: mac, Wants: netip.MustParseAddr("10.20.1.21")}},
		},
		"its address is taken": {
			message{kind: decline, options: map[byte]string{50: ip("10.20.1.21")}},
			asked{"decline", dhcp.Request{MAC: mac, Wants: netip.MustParseAddr("10.20.1.21")}},
		},
		"its name is none": {
			message{kind: discover, options: map[byte]string{12: "web\x1b[31m 01\x00é"}},
			asked{"offer", dhcp.Request{MAC: mac, On: addrs("127.0.0.1"), Hostname: "web[31m01"}},
		},
		"its name is too long": {
			message{kind: discover, options: map[byte]string{12: strings.Repeat("a", 600)}},
			asked{"offer", dhcp.Request{MAC: mac, On: addrs("127.0.0.1"), Hostname: strings.Repeat("a", 255)}},
		},
	} {
		b := with(none)
		start(t, b).silent(map[string]message{name: c.says})
		check.Equal(t, name, <-b.asked, c.want)
		check.Equal(t, name+": how often more", len(b.asked), 0)
	}
}

func TestAMachineThatThereIsNothingForIsNotAnswered(t *testing.T) {
	t.Parallel()
	for name, give := range map[string]func(dhcp.Request) (*dhcp.Grant, error){"nothing": none, "a failure": broken} {
		r := start(t, with(give))
		r.silent(map[string]message{
			"a laptop":             {kind: discover, mac: "52:54:00:00:00:01"},
			"a machine that boots": {kind: discover, options: map[byte]string{60: pxe}},
			"the same, again":      {kind: request, options: map[byte]string{60: pxe}},
			"the same, in iPXE":    {kind: discover, options: map[byte]string{60: pxe, 77: "iPXE"}},
			"a question":           {kind: inform, has: "10.20.1.40"},
			"another's offer":      {kind: request, options: map[byte]string{54: ip("10.20.0.1")}},
			"a release":            {kind: release, has: "10.20.1.40"},
			"a release of nothing": {kind: release},
			"a decline of nothing": {kind: decline},
			"no kind at all":       {},
		})
		if name == "nothing" {
			check.Equal(t, "who there was no address for", <-r.nothing, web01)
		}
		check.Equal(t, "how many more", len(r.nothing), 0)
	}
}

func TestOnlyMachinesOnEthernetAreGivenAddresses(t *testing.T) {
	t.Parallel()
	b := with(here)
	start(t, b).silent(map[string]message{
		"InfiniBand":       {kind: discover, htype: 32},
		"a longer address": {kind: discover, mac: "52:54:00:4a:10:0b:00:01"},
	})
	check.Equal(t, "how many were asked for", len(b.asked), 0)
}
