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
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// kind is what a message is about, as RFC 2131 numbers it.
type kind byte

const (
	discover kind = 1 // a machine looks for a server
	offer    kind = 2 // a server has something for it
	request  kind = 3 // it takes that, or wants to keep what it has
	decline  kind = 4 // somebody else has the address it was given
	ack      kind = 5 // it can have what it asked for
	nak      kind = 6 // it cannot
	release  kind = 7 // it needs its address no more
	inform   kind = 8 // it has an address, and wants to know the rest
)

// The options that are read or written here. Those from 93 on are for booting: RFC 4578 has
// the first two, and the last is iPXE's own.
const (
	optPad              = 0
	optSubnetMask       = 1
	optRouter           = 3
	optNameServers      = 6
	optHostname         = 12
	optDomain           = 15
	optMTU              = 26
	optBroadcast        = 28
	optTimeServers      = 42
	optRequestedAddress = 50
	optLease            = 51
	optKind             = 53
	optServer           = 54
	optRenew            = 58
	optRebind           = 59
	optVendorClass      = 60
	optTFTPServer       = 66
	optBootFile         = 67
	optUserClass        = 77
	optRelay            = 82
	optArchitecture     = 93
	optGUID             = 97
	optIPXE             = 175
	optEnd              = 255

	// These are in that one, where iPXE lists what it was built with.
	optIPXEHasHTTP  = 19
	optIPXEHasHTTPS = 20
)

const (
	fromMachine = 1
	fromServer  = 2

	// headerLength is the part of a packet that is always there. It ends with four bytes that
	// say that options follow, which BOOTP did not have.
	headerLength = 240
	cookie       = "\x63\x82\x53\x63"

	longestHardwareAddress = 16
	longestHostname        = 255

	// broadcastFlag is a machine that cannot be sent anything but what goes to everybody.
	broadcastFlag = 0x8000
)

// packet is what a machine has sent, itself or through a relay.
type packet struct {
	kind    kind
	xid     uint32 // What the machine knows the answer by.
	flags   uint16
	has     netip.Addr // The address the machine has, if it has one.
	relay   netip.Addr // The relay it came through, if it did.
	htype   byte
	mac     net.HardwareAddr
	options map[byte][]byte
}

var errNotDHCP = errors.New("it is not DHCP")

// readPacket reads what a machine has sent. All that it keeps is a copy.
func readPacket(b []byte) (*packet, error) {
	if len(b) < headerLength || string(b[headerLength-len(cookie):headerLength]) != cookie || b[0] != fromMachine {
		return nil, errNotDHCP
	}
	// Cut short, a longer one would be the address of another machine.
	hlen := int(b[2])
	if hlen > longestHardwareAddress {
		return nil, errNotDHCP
	}
	options, err := readOptions(b[headerLength:])
	if err != nil {
		return nil, err
	}
	p := &packet{
		xid:     binary.BigEndian.Uint32(b[4:]),
		flags:   binary.BigEndian.Uint16(b[10:]),
		has:     readAddress(b[12:16]),
		relay:   readAddress(b[24:28]),
		htype:   b[1],
		mac:     bytes.Clone(b[28 : 28+hlen]),
		options: options,
	}
	if v := options[optKind]; len(v) == 1 {
		p.kind = kind(v[0])
	}
	return p, nil
}

// readOptions reads the options: a number, a length and that many bytes each. One that is
// there again goes on where the last one ended, which is how a long one is sent. Many
// clients leave out the mark at the end, and nothing is lost with it.
func readOptions(b []byte) (map[byte][]byte, error) {
	options := map[byte][]byte{}
	for len(b) > 0 && b[0] != optEnd {
		if b[0] == optPad {
			b = b[1:]
			continue
		}
		if len(b) < 2 || len(b) < 2+int(b[1]) {
			return nil, errNotDHCP
		}
		end := 2 + int(b[1])
		options[b[0]] = append(options[b[0]], b[2:end]...)
		b = b[end:]
	}
	return options, nil
}

// readAddress reads an address, of which four zeros are none.
func readAddress(b []byte) netip.Addr {
	if addr, ok := netip.AddrFromSlice(b); ok && addr.Is4() && !addr.IsUnspecified() {
		return addr
	}
	return netip.Addr{}
}

// address is an option that is an address, or none.
func (p *packet) address(code byte) netip.Addr { return readAddress(p.options[code]) }

// wantsToBoot reports whether it is firmware that looks for something to boot, or what that
// has started. An ordinary machine that wants an address is not, and is never told.
func (p *packet) wantsToBoot() bool {
	return bytes.HasPrefix(p.options[optVendorClass], []byte("PXEClient"))
}

// runsScript reports whether it is iPXE that asks, and one that can fetch a script. It says who it
// is in its user class, and what it was built with in options of its own. To fit on a network card
// it can have been built without HTTP and HTTPS, and has no use for a script then.
func (p *packet) runsScript() bool {
	own, lists := p.options[optIPXE]
	if !lists {
		return bytes.Contains(bytes.ToLower(p.options[optUserClass]), []byte("ipxe"))
	}
	has, err := readOptions(own)
	_, http := has[optIPXEHasHTTP]
	_, https := has[optIPXEHasHTTPS]
	return http || https || err != nil
}

// isFirst reports whether this is the first that is heard of a machine that boots. The same
// machine is heard again when it takes what it was offered, and when it runs iPXE.
func (p *packet) isFirst() bool {
	return p.kind == discover && p.wantsToBoot() && !p.runsScript()
}

// architecture is what programs its firmware can run, as RFC 4578 numbers them, if it says
// so. Some firmware only has it in its class, such as PXEClient:Arch:00007:UNDI:003016.
func (p *packet) architecture() (number uint16, said bool) {
	if v := p.options[optArchitecture]; len(v) >= 2 {
		return binary.BigEndian.Uint16(v), true
	}
	_, class, _ := strings.Cut(string(p.options[optVendorClass]), "Arch:")
	class, _, _ = strings.Cut(class, ":")
	n, err := strconv.ParseUint(class, 10, 16)
	return uint16(n), err == nil
}

// hostname is what the machine calls itself, without what cannot be in a name. Anybody can
// send anything here, and people get to see it.
func (p *packet) hostname() string {
	name := strings.Map(func(r rune) rune {
		if r > ' ' && r < 0x7f {
			return r
		}
		return -1
	}, string(p.options[optHostname]))
	return name[:min(len(name), longestHostname)]
}
