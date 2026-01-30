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
	"bytes"
	"context"
	"encoding/binary"
	"log/slog"
	"maps"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

const (
	serverIP = "10.20.0.5"
	script   = "http://10.20.0.5:8080/boot.ipxe?mac=${netX/mac}"
	web01    = "52:54:00:4a:10:0b"
	// last is a machine that is always answered: see rig.silent.
	last = "52:54:00:4a:10:ff"

	pxe  = "PXEClient:Arch:00007:UNDI:003016"
	guid = "\x000123456789abcdef"
)

// The kinds of message, as they are sent.
const (
	discover = 1
	offer    = 2
	request  = 3
	decline  = 4
	ack      = 5
	nak      = 6
	release  = 7
	inform   = 8
)

// message is what a machine sends.
type message struct {
	kind    byte
	mac     string // web01, unless a test says another
	htype   byte   // Ethernet, unless a test says something else
	secs    uint16
	flags   uint16
	has     string
	relay   string
	options map[byte]string
}

func (m message) bytes(xid uint32) []byte {
	b := make([]byte, 236, 600)
	mac, err := net.ParseMAC(m.mac)
	if err != nil {
		panic(err)
	}
	b[0], b[1], b[2] = 1, max(m.htype, 1), byte(len(mac))
	binary.BigEndian.PutUint32(b[4:], xid)
	binary.BigEndian.PutUint16(b[8:], m.secs)
	binary.BigEndian.PutUint16(b[10:], m.flags)
	copy(b[12:], ip(m.has))
	copy(b[24:], ip(m.relay))
	copy(b[28:], mac)
	b = append(b, 99, 130, 83, 99, 53, 1, m.kind)
	for _, code := range slices.Sorted(maps.Keys(m.options)) {
		value := m.options[code]
		for ; len(value) > 255; value = value[255:] {
			b = append(append(b, code, 255), value[:255]...)
		}
		b = append(append(b, code, byte(len(value))), value...)
	}
	return append(b, 255)
}

// ip is an address as it is sent.
func ip(addr string) string {
	if addr == "" {
		return ""
	}
	return string(netip.MustParseAddr(addr).AsSlice())
}

// answer is what comes back.
type answer struct {
	xid, secs, flags        int
	has, given, tftp, relay string
	mac                     string
	file                    string
	options                 map[byte]string
	order                   []byte // of the options
}

// read reads an answer, and takes nothing in it that is not as it has to be.
func read(t *testing.T, b []byte) answer {
	t.Helper()
	check.True(t, "it is long enough for old firmware", len(b) >= 300)
	check.Equal(t, "that it is an answer to a machine on Ethernet", b[:4], []byte{2, b[1], 6, 0})
	check.Equal(t, "what options begin with", b[236:240], []byte{99, 130, 83, 99})
	a := answer{
		xid:     int(binary.BigEndian.Uint32(b[4:])),
		secs:    int(binary.BigEndian.Uint16(b[8:])),
		flags:   int(binary.BigEndian.Uint16(b[10:])),
		has:     netip.AddrFrom4([4]byte(b[12:])).String(),
		given:   netip.AddrFrom4([4]byte(b[16:])).String(),
		tftp:    netip.AddrFrom4([4]byte(b[20:])).String(),
		relay:   netip.AddrFrom4([4]byte(b[24:])).String(),
		mac:     net.HardwareAddr(b[28:34]).String(),
		file:    string(bytes.TrimRight(b[108:236], "\x00")),
		options: map[byte]string{},
	}
	rest := b[240:]
	for rest[0] != 255 {
		code, end := rest[0], 2+int(rest[1])
		a.options[code] += string(rest[2:end])
		a.order = append(a.order, code)
		rest = rest[end:]
	}
	check.Equal(t, "what follows the end", len(bytes.Trim(rest[1:], "\x00")), 0)
	return a
}

// rig is a server, and the port of every machine that asks it something. Machines have 68,
// where everybody is answered. Whoever asks from another port is answered there, which is as
// well, because a test must not say anything to everybody.
type rig struct {
	*dhcp.Server

	t       *testing.T
	conn    net.PacketConn
	xid     uint32
	asked   chan string // what the hooks were told
	nothing chan string
}

func start(t *testing.T, addresses dhcp.Addresses, change ...func(*dhcp.Options)) *rig {
	t.Helper()
	return startWith(t, testsupport.Logger(), addresses, change...)
}

func startWith(t *testing.T, log *slog.Logger, addresses dhcp.Addresses, change ...func(*dhcp.Options)) *rig {
	t.Helper()
	r := &rig{t: t, asked: make(chan string, 100), nothing: make(chan string, 100)}
	options := dhcp.Options{
		Addr:      "127.0.0.1:0",
		ProxyAddr: "127.0.0.1:0",
		ServerIP:  netip.MustParseAddr(serverIP),
		ScriptURL: script,
		Addresses: addresses,
		Asked: func(_ context.Context, mac net.HardwareAddr, bootloader string) {
			r.asked <- mac.String() + " " + bootloader
		},
		NoAddress: func(_ context.Context, mac net.HardwareAddr) { r.nothing <- mac.String() },
	}
	for _, change := range change {
		change(&options)
	}
	r.Server = check.Must[*dhcp.Server](t)(dhcp.Listen(t.Context(), options, log))
	var config net.ListenConfig
	r.conn = check.Must[net.PacketConn](t)(config.ListenPacket(t.Context(), "udp4", "127.0.0.1:0"))
	t.Cleanup(func() {
		_ = r.conn.Close()
		r.Wait(done(t))
	})
	return r
}

// lines is a log that a test can wait for.
type lines chan string

func (l lines) Write(line []byte) (int, error) {
	l <- string(line)
	return len(line), nil
}

func (l lines) log() *slog.Logger {
	return slog.New(slog.NewTextHandler(l, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// done is a context that nothing gets any more time from.
func done(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func (r *rig) send(m message) (xid int) { return r.sendTo(r.Addrs()[0], m) }

func (r *rig) sendTo(addr netip.AddrPort, m message) (xid int) {
	r.t.Helper()
	if m.mac == "" {
		m.mac = web01
	}
	r.xid++
	check.Must[int](r.t)(r.conn.WriteTo(m.bytes(r.xid), net.UDPAddrFromAddrPort(addr)))
	return int(r.xid)
}

func (r *rig) hear() answer {
	r.t.Helper()
	check.OK(r.t, r.conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	b := make([]byte, 2000)
	n, _, err := r.conn.ReadFrom(b)
	check.OK(r.t, err)
	return read(r.t, b[:n])
}

// ask sends a message and hears the answer to it.
func (r *rig) ask(m message) answer {
	r.t.Helper()
	xid := r.send(m)
	a := r.hear()
	check.Equal(r.t, "which message this is the answer to", a.xid, xid)
	return a
}

// silent checks that none of these is answered. Another machine asks after them, and when
// that one has its answer, all of them have been heard. The server is stopped then, which
// waits for the answers that it is still giving.
func (r *rig) silent(messages map[string]message) {
	r.t.Helper()
	sent := map[int]string{}
	for name, m := range messages {
		sent[r.send(m)] = name
	}
	xid := r.send(message{kind: discover, mac: last, options: map[byte]string{60: pxe}})
	for a := r.hear(); a.xid != xid; a = r.hear() {
		r.t.Errorf("this was answered: %s", sent[a.xid])
	}
	r.Wait(r.t.Context())
	check.OK(r.t, r.conn.SetReadDeadline(time.Now().Add(10*time.Millisecond)))
	b := make([]byte, 2000)
	if n, _, err := r.conn.ReadFrom(b); err == nil {
		r.t.Errorf("this was answered: %s", sent[read(r.t, b[:n]).xid])
	}
}
