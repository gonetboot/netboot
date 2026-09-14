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
	"bytes"
	"net/netip"
	"testing"
	"time"

	"github.com/gonetboot/netboot/testsupport/check"
)

// sent is a packet from a machine at the other end of a relay, with these options.
func sent(options string) []byte {
	b := make([]byte, headerLength-len(cookie), 600)
	copy(b, "\x01\x01\x06\x01\x12\x34\x56\x78\x00\x04\x80\x00")
	copy(b[12:], "\x0a\x1e\x00\x15")
	copy(b[24:], "\x0a\x1e\x00\x01")
	copy(b[28:], "\x52\x54\x00\x4a\x10\x0b")
	return append(append(b, cookie...), options...)
}

func with(packet []byte, change func([]byte)) []byte {
	change(packet)
	return packet
}

func TestAPacketIsReadOrPassedOver(t *testing.T) {
	t.Parallel()
	p := check.Must[*packet](t)(readPacket(sent("\x35\x01\x03\x0c\x03web\x00\x00\x0c\x0201\x36\x00\xff\x0c\x04more")))
	check.Equal(t, "a packet", *p, packet{
		kind: request, xid: 0x12345678, flags: broadcastFlag, htype: 1,
		has: netip.MustParseAddr("10.30.0.21"), relay: netip.MustParseAddr("10.30.0.1"),
		mac: []byte{0x52, 0x54, 0x00, 0x4a, 0x10, 0x0b},
		// A server that nobody named, and a name in two parts.
		options: map[byte][]byte{optKind: {3}, optHostname: []byte("web01"), optServer: nil},
	})
	check.Equal(t, "whom it names", p.address(optServer).IsValid(), false)
	check.Must[*packet](t)(readPacket(sent("\x35\x01\x01"))) // Many end like this.

	for name, b := range map[string][]byte{
		"nothing":                  {},
		"too little":               sent("")[:headerLength-1],
		"BOOTP":                    with(sent("\xff"), func(b []byte) { b[headerLength-1] = 0 }),
		"an answer":                with(sent("\xff"), func(b []byte) { b[0] = fromServer }),
		"too long an address":      with(sent("\xff"), func(b []byte) { b[2] = 17 }),
		"an option without a size": sent("\x35"),
		"an option cut short":      sent("\x35\x01\x01\x0c\x05web"),
	} {
		_, err := readPacket(b)
		check.True(t, "this is passed over: "+name, err != nil)
	}
}

func TestAMachineBeginsToBootOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		options      string
		wants, first bool
	}{
		"firmware looks for a server": {"\x35\x01\x01\x3c\x09PXEClient", true, true},
		"it takes what it is offered": {"\x35\x01\x03\x3c\x09PXEClient", true, false},
		"iPXE looks for a server":     {"\x35\x01\x01\x3c\x09PXEClient\x4d\x04iPXE", true, false},
		"one that is of no use does":  {"\x35\x01\x01\x3c\x09PXEClient\x4d\x04iPXE\xaf\x03\x10\x01\x02", true, true},
		"a laptop looks for one":      {"\x35\x01\x01\x3c\x08MSFT 5.0", false, false},
		"something says nothing":      {"\x35\x01\x01", false, false},
	} {
		p := check.Must[*packet](t)(readPacket(sent(c.options)))
		check.Equal(t, name+": whether it wants to boot", p.wantsToBoot(), c.wants)
		check.Equal(t, name+": whether it begins", p.isFirst(), c.first)
	}
}

// Anybody on the network can send anything. What is read of it is no more than was sent, and
// what a machine sent for itself comes back to it in every answer.
func FuzzReadPacket(f *testing.F) {
	for _, options := range []string{
		"",
		"\xff",
		"\x35\x01\x01\xff",
		"\x35\x01\x01\x3c\x20PXEClient:Arch:00007:UNDI:003016\x5d\x02\x00\x07\x61\x11\x000123456789abcdef\xff",
		"\x35\x01\x03\x3c\x20PXEClient:Arch:00000:UNDI:002001\x4d\x04iPXE\xaf\x06\xb1\x04\x80\x86\x10\x0e\x32\x04\x0a\x14\x00\x15\x36\x04\x0a\x14\x00\x05\xff",
		"\x35\x01\x08\x0c\x05web01\x00\x00\x0c\x05.home\x52\x06\x01\x04port",
		"\x35\x02\x01\x01\x5d\x01\x07\x36\x03\x0a\x14\x00\x3c\x0ePXEClient:Arch\xff",
		"\x35\xff\x01",
	} {
		f.Add(sent(options))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := readPacket(b)
		if err != nil {
			return
		}
		kept := len(p.mac)
		for _, value := range p.options {
			kept += len(value)
		}
		if kept > len(b) || len(p.mac) > longestHardwareAddress || len(p.hostname()) > longestHostname {
			t.Errorf("%x was read as %+v", b, p)
		}
		file, _ := bootFile(p, "http://10.20.0.5:8080/boot.ipxe")
		grant := Grant{Address: netip.MustParseAddr("10.20.0.21"), Subnet: netip.MustParsePrefix("10.20.0.0/22"), Lease: time.Hour}
		for _, answer := range []kind{offer, ack, nak} {
			if !destination(p, netip.MustParseAddrPort("0.0.0.0:68"), answer).IsValid() {
				t.Errorf("%x leads nowhere", b)
			}
			r := reply{to: p, kind: answer, server: netip.MustParseAddr("10.20.0.5"), address: grant.Address, file: file, options: grant.options()}
			said, err := readOptions(r.bytes()[headerLength:])
			if err != nil || said[optKind][0] != byte(answer) || string(said[optBootFile]) != file ||
				!bytes.Equal(said[optGUID], p.options[optGUID]) || !bytes.Equal(said[optRelay], p.options[optRelay]) {
				t.Errorf("%x was answered with %+v: %v", b, said, err)
			}
		}
	})
}
