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
	"cmp"
	"encoding/binary"
	"math"
	"net"
	"net/netip"
	"time"
)

// reply is what a machine is answered.
type reply struct {
	to      *packet
	kind    kind
	server  netip.Addr // This server, as that machine can reach it.
	address netip.Addr // What the machine is given, if it is given one.
	file    string     // What it is told to boot, if it is.
	options []byte     // What else it is told.
}

const (
	// shortestReply is what BOOTP packets had at least. Some firmware drops shorter ones.
	shortestReply = 300
	// fileField is how long the name of a file can be in the part that is always there, with a
	// zero byte behind it.
	fileField = 128
)

// bytes is the reply as it is sent. RFC 2131 has a table of what goes into each kind, which
// is table 3.
func (r *reply) bytes() []byte {
	p := r.to
	b := make([]byte, headerLength, 2*headerLength)
	b[0], b[1], b[2] = fromServer, p.htype, byte(len(p.mac)) //nolint:gosec // it was one when it was read
	binary.BigEndian.PutUint32(b[4:], p.xid)
	flags := p.flags
	if r.kind == nak {
		// The address the machine has is wrong, so a relay has to send this to everybody.
		flags |= broadcastFlag
	}
	binary.BigEndian.PutUint16(b[10:], flags)
	if r.kind == ack {
		copy(b[12:], p.has.AsSlice())
	}
	copy(b[16:], r.address.AsSlice())
	copy(b[24:], p.relay.AsSlice())
	copy(b[28:], p.mac)
	copy(b[headerLength-len(cookie):], cookie)

	b = appendOption(b, optKind, []byte{byte(r.kind)})
	b = appendOption(b, optServer, r.server.AsSlice())
	// A machine that says who it is expects to find that in every answer.
	b = appendOption(b, optGUID, p.options[optGUID])
	b = append(b, r.options...)
	if r.file != "" {
		// Old firmware reads this from the part that is always there, and the rest from options.
		// iPXE drops the answer of a proxy that names no server, even when the file is an address
		// of its own.
		copy(b[20:], r.server.AsSlice())
		b = appendOption(b, optTFTPServer, []byte(r.server.String()))
		if len(r.file) < fileField {
			copy(b[108:], r.file)
		}
		b = appendOption(b, optBootFile, []byte(r.file))
	}
	// A relay finds the machine by this, and RFC 3046 wants it last.
	b = appendOption(b, optRelay, p.options[optRelay])
	b = append(b, optEnd)
	return append(b, make([]byte, max(0, shortestReply-len(b)))...)
}

// appendOption writes an option, unless there is nothing in it. One that is too long for its
// length to be written is written in several parts, as RFC 3396 has it.
func appendOption(b []byte, code byte, value []byte) []byte {
	for len(value) > 0 {
		n := min(len(value), math.MaxUint8)
		b = append(append(b, code, byte(n)), value[:n]...)
		value = value[n:]
	}
	return b
}

// appendAddresses writes an option that is a list of addresses.
func appendAddresses(b []byte, code byte, addrs ...netip.Addr) []byte {
	var value []byte
	for _, addr := range addrs {
		if addr.Is4() {
			value = append(value, addr.AsSlice()...)
		}
	}
	return appendOption(b, code, value)
}

// options is what a grant says, as a machine is told.
func (g *Grant) options() []byte {
	mask := net.CIDRMask(cmp.Or(g.Mask, g.Subnet).Bits(), 32)
	b := appendOption(nil, optSubnetMask, mask)
	b = appendAddresses(b, optRouter, g.Router)
	b = appendAddresses(b, optNameServers, g.NameServers...)
	b = appendAddresses(b, optTimeServers, g.TimeServers...)
	b = appendOption(b, optHostname, []byte(g.Hostname))
	b = appendOption(b, optDomain, []byte(g.Domain))
	if g.MTU > 0 && g.MTU <= math.MaxUint16 {
		b = appendOption(b, optMTU, binary.BigEndian.AppendUint16(nil, uint16(g.MTU)))
	}
	if g.Address.Is4() && mask != nil {
		last := g.Address.As4()
		for i := range mask {
			last[i] |= ^mask[i]
		}
		b = appendOption(b, optBroadcast, last[:])
	}
	if g.Lease > 0 {
		// When to ask this server for more time, and when to ask any. These are the times that
		// RFC 2131 has for a machine that is not told, and not every machine knows them.
		b = appendTime(b, optLease, g.Lease)
		b = appendTime(b, optRenew, g.Lease/2)
		b = appendTime(b, optRebind, g.Lease/8*7)
	}
	return b
}

func appendTime(b []byte, code byte, d time.Duration) []byte {
	seconds := uint32(min(d/time.Second, math.MaxUint32)) //nolint:gosec // it is no more than fits
	return appendOption(b, code, binary.BigEndian.AppendUint32(nil, seconds))
}
