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

package tftp_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/tftp"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// server is one that listens where only this machine can ask.
type server struct {
	*tftp.Server

	t     *testing.T
	dir   string
	ended chan tftp.Transfer
}

func start(t *testing.T, change ...func(*tftp.Options)) *server {
	t.Helper()
	return startWith(t, testsupport.Logger(), change...)
}

func startWith(t *testing.T, log *slog.Logger, change ...func(*tftp.Options)) *server {
	t.Helper()
	s := &server{t: t, dir: t.TempDir(), ended: make(chan tftp.Transfer, 100)}
	options := tftp.Options{
		Addr:  "127.0.0.1:0",
		Dir:   s.dir,
		Ended: func(_ context.Context, ended tftp.Transfer) { s.ended <- ended },
	}
	for _, change := range change {
		change(&options)
	}
	s.Server = check.Must[*tftp.Server](t)(tftp.Listen(t.Context(), options, log))
	t.Cleanup(func() { s.Wait(done(t)) })
	return s
}

// done is a context that nothing gets any more time from.
func done(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func (s *server) write(name string, content []byte) {
	s.t.Helper()
	path := filepath.Join(s.dir, filepath.FromSlash(name))
	check.OK(s.t, os.MkdirAll(filepath.Dir(path), 0o755))
	check.OK(s.t, os.WriteFile(path, content, 0o644))
}

// outcome waits for a transfer to end.
func (s *server) outcome() tftp.Transfer {
	s.t.Helper()
	select {
	case ended := <-s.ended:
		return ended
	case <-time.After(time.Minute):
		s.t.Fatal("no transfer ended")
		return tftp.Transfer{}
	}
}

// client is a machine that asks for a file. It asks from a port of its own, and whoever
// answers first is who it talks to from then on.
type client struct {
	net.PacketConn

	t      *testing.T
	server net.Addr
}

func (s *server) ask(packet []byte) *client { return s.askFrom("127.0.0.1:0", packet) }

func (s *server) askFrom(addr string, packet []byte) *client {
	s.t.Helper()
	var config net.ListenConfig
	c := &client{t: s.t, PacketConn: check.Must[net.PacketConn](s.t)(config.ListenPacket(s.t.Context(), "udp", addr))}
	s.t.Cleanup(func() { _ = c.Close() })
	check.Must[int](s.t)(c.WriteTo(packet, net.UDPAddrFromAddrPort(s.Addrs()[0])))
	return c
}

// hear is the next packet of the server's.
func (c *client) hear() []byte {
	c.t.Helper()
	check.OK(c.t, c.SetReadDeadline(time.Now().Add(5*time.Second)))
	packet := make([]byte, 1<<16)
	n, from, err := c.ReadFrom(packet)
	check.OK(c.t, err)
	if c.server == nil {
		c.server = from
	}
	check.Equal(c.t, "who answers", from.String(), c.server.String())
	return packet[:n]
}

func (c *client) say(packet []byte) {
	c.t.Helper()
	check.Must[int](c.t)(c.WriteTo(packet, c.server))
}

// load has the rest of a file sent, in blocks of this size.
func (c *client) load(block int) []byte {
	c.t.Helper()
	var content []byte
	for number := uint16(1); ; number++ {
		packet := c.hear()
		check.Equal(c.t, "the kind and the number of a block", packet[:4], []byte{0, 3, byte(number >> 8), byte(number)})
		content = append(content, packet[4:]...)
		c.say(ack(number))
		check.True(c.t, "no block is too large", len(packet)-4 <= block)
		if len(packet)-4 < block {
			return content
		}
	}
}

// texts is a packet of a kind, with texts in it.
func texts(kind uint16, texts ...string) []byte {
	packet := binary.BigEndian.AppendUint16(nil, kind)
	for _, text := range texts {
		packet = append(append(packet, text...), 0)
	}
	return packet
}

// read asks for a file, with options.
func read(name string, options ...string) []byte {
	return texts(1, append([]string{name, "octet"}, options...)...)
}

func ack(number uint16) []byte { return []byte{0, 4, byte(number >> 8), byte(number)} }

var enough = []byte{0, 5, 0, 8, 0} // what a client says that does not want the rest

func random(size int) []byte {
	content := make([]byte, size)
	rand.NewChaCha8([32]byte{1}).Read(content)
	return content
}

func TestAFileArrivesWhole(t *testing.T) {
	t.Parallel()
	s := start(t)
	for name, c := range map[string]struct {
		size    int
		options []string
		block   int
	}{
		"in the usual blocks":                       {size: 7000, block: 512},
		"when it fills its last block":              {size: 3 * 512, block: 512},
		"when there is nothing in it":               {size: 0, block: 512},
		"in larger blocks":                          {size: 40_000, options: []string{"blksize", "1468"}, block: 1468},
		"in the blocks it asked for":                {size: 40_000, options: []string{"blksize", "1024"}, block: 1024},
		"in no larger blocks than a frame can hold": {size: 40_000, options: []string{"blksize", "65464"}, block: 1468},
	} {
		content := random(c.size)
		s.write("a.efi", content)
		machine := s.ask(read("a.efi", c.options...))
		if c.options != nil {
			check.Equal(t, name+": what is confirmed", machine.hear(), texts(6, "blksize", fmt.Sprint(c.block)))
			machine.say(ack(0))
		}
		check.True(t, name, bytes.Equal(machine.load(c.block), content))

		ended := s.outcome()
		check.True(t, "it took a while", ended.Took > 0)
		ended.Took = 0
		check.Equal(t, name+": what became of it", ended, tftp.Transfer{
			File: "a.efi", Client: at(machine), Outcome: tftp.Complete, Size: int64(c.size), Sent: int64(c.size),
		})
	}
}

func at(c *client) netip.AddrPort { return c.LocalAddr().(*net.UDPAddr).AddrPort() }

// Firmware is of several minds about how a path is written, even within one boot.
func TestANameCanBeWrittenInSeveralWays(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.write("ipxe/snponly.efi", []byte("boot"))
	for _, name := range []string{"ipxe/snponly.efi", "/ipxe/snponly.efi", `ipxe\snponly.efi`, `\ipxe\snponly.efi`, "./ipxe//x/../snponly.efi"} {
		check.Equal(t, name, string(s.ask(read(name)).load(512)), "boot")
		check.Equal(t, "what it is called", s.outcome().File, "ipxe/snponly.efi")
	}
}

func TestOptionsAreConfirmedOrLeftOut(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.write("a.efi", random(1234))
	for name, c := range map[string]struct{ asked, confirmed []string }{
		"in an order of its own":   {[]string{"tsize", "0", "timeout", "3", "blksize", "1024"}, []string{"blksize", "1024", "timeout", "3", "tsize", "1234"}},
		"in capital letters":       {[]string{"BLKSIZE", "1432", "TSize", "0"}, []string{"blksize", "1432", "tsize", "1234"}},
		"but not what it lacks":    {[]string{"windowsize", "8", "tsize", "0", "multicast", ""}, []string{"tsize", "1234"}},
		"but not out of bounds":    {[]string{"blksize", "511", "timeout", "11", "tsize", "0"}, []string{"tsize", "1234"}},
		"nor far out of them":      {[]string{"blksize", "65465", "timeout", "0", "tsize", "0"}, []string{"tsize", "1234"}},
		"nor what is not a number": {[]string{"blksize", "many", "timeout", "", "tsize", "0"}, []string{"tsize", "1234"}},
	} {
		machine := s.ask(read("a.efi", c.asked...))
		check.Equal(t, name, machine.hear(), texts(6, c.confirmed...))
		machine.say(enough)
		check.Equal(t, "what became of it", s.outcome().Outcome, tftp.Cancelled)
	}

	// With none left there is nothing to confirm, and the file comes at once.
	check.Equal(t, "the file", len(s.ask(read("a.efi", "blksize", "8")).load(512)), 1234)
}

func TestWhatIsRefusedIsToldWhy(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.write("ipxe/snponly.efi", []byte("boot"))
	check.OK(t, os.WriteFile(filepath.Join(filepath.Dir(s.dir), "outside"), []byte("secret"), 0o644))
	for name, c := range map[string]struct {
		packet []byte
		code   byte
		why    string
	}{
		"a write":                    {texts(2, "a.efi", "octet"), 2, "this server does not accept writes"},
		"something else":             {ack(1), 4, "expected a read request"},
		"a name without an end":      {[]byte("\x00\x01a.efi"), 4, "the packet ended in the middle of a field"},
		"a name without a mode":      {texts(1, "a.efi"), 4, "the packet ended in the middle of a field"},
		"an option with no value":    {read("a.efi", "tsize"), 4, "the packet ended in the middle of a field"},
		"a request that is too long": {read(strings.Repeat("a", 3000)), 4, "the packet ended in the middle of a field"},
		"text":                       {texts(1, "a.efi", "netascii"), 4, "only octet mode is supported"},
		"a file that is not there":   {read("ipxe/undionly.kpxe"), 1, "no such file"},
		"a directory":                {read("ipxe"), 2, "that path is not allowed"},
		"no name":                    {read(""), 2, "that path is not allowed"},
		"the way out":                {read("../outside"), 1, "no such file"},
		"the way out, absolute":      {read("/../outside"), 1, "no such file"},
		"the way out, backwards":     {read(`..\outside`), 1, "no such file"},
		"the way out, by a detour":   {read("ipxe/../../outside"), 1, "no such file"},
	} {
		check.Equal(t, name, s.ask(c.packet).hear(), append([]byte{0, 5, 0, c.code}, c.why+"\x00"...))
	}
}

func TestOnlyWhoMayAskIsSentAnything(t *testing.T) {
	t.Parallel()
	here := netip.MustParseAddr("127.0.0.1")
	refuses := start(t, func(o *tftp.Options) { o.MayAsk = func(client netip.Addr) bool { return client != here } })
	sends := start(t, func(o *tftp.Options) { o.MayAsk = func(client netip.Addr) bool { return client == here } })
	refuses.write("a.efi", []byte("boot"))
	sends.write("a.efi", []byte("boot"))
	check.Equal(t, "what the others are told", refuses.ask(read("a.efi")).hear(), append([]byte{0, 5, 0, 2}, "this server sends nothing to this address\x00"...))
	check.Equal(t, "what whoever may ask is sent", string(sends.ask(read("a.efi")).load(512)), "boot")
}

func TestALinkOutOfTheDirectoryLeadsNowhere(t *testing.T) {
	t.Parallel()
	s := start(t)
	outside := filepath.Join(t.TempDir(), "outside")
	check.OK(t, os.WriteFile(outside, []byte("secret"), 0o644))
	s.write("a.efi", []byte("boot"))
	if err := os.Symlink(outside, filepath.Join(s.dir, "out")); err != nil {
		t.Skipf("this system makes no links: %v", err)
	}
	check.OK(t, os.Symlink("a.efi", filepath.Join(s.dir, "in")))

	check.Contains(t, string(s.ask(read("out")).hear()), "no such file")
	check.Equal(t, "a link to a file beside it", string(s.ask(read("in")).load(512)), "boot")
}

func TestAFileThatIsMissingIsToldOf(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.ask(read("/ipxe/undionly.kpxe\xff")).hear()
	ended := s.outcome()
	check.Equal(t, "what became of it", ended.Outcome, tftp.Missing)
	check.Equal(t, "its name, as text", ended.File, "ipxe/undionly.kpxe\uFFFD")
	check.Fails(t, ended.Err, "no such file")
}

func TestWhatAMachineDoesWithoutLooksLikeNoFault(t *testing.T) {
	t.Parallel()
	said := make(lines, 100)
	s := startWith(t, slog.New(slog.NewTextHandler(said, nil)))
	for _, name := range []string{
		"ipxe/revocations_sku.efi", "ipxe/revocations_sbat.efi", "ipxe/shim_certificate_0.efi", "ipxe/autoexec.ipxe", "autoexec.ipxe",
	} {
		check.Contains(t, string(s.ask(read(name)).hear()), "no such file")
		check.Equal(t, "what became of "+name, s.outcome().Outcome, tftp.Missing)
	}

	s.ask(read("ipxe/snponly.efi")).hear()
	s.outcome()
	check.Contains(t, <-said, `msg="not served" part=tftp file=ipxe/snponly.efi`)
	check.Equal(t, "lines about anything else", len(said), 0)
}

func TestAClientThatGoesAwayIsGivenUpOn(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.write("a.efi", random(4000))
	machine := s.ask(read("a.efi"))
	machine.hear()
	machine.say(ack(1))
	check.OK(t, machine.Close())

	ended := s.outcome()
	check.Equal(t, "what became of it", ended.Outcome, tftp.Failed)
	check.Equal(t, "how much of it arrived", ended.Sent, int64(512))
	check.Fails(t, ended.Err, "the client is gone")
}

// Other packets have two bytes in the place of the number of a block, too.
func TestOnlyWhoAskedCanAcknowledgeAndOnlyWithAnAcknowledgement(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.write("a.efi", random(4000))
	machine := s.ask(read("a.efi"))
	machine.hear()

	stranger := s.ask(nil)
	stranger.server = machine.server
	stranger.say(ack(1))
	for _, packet := range [][]byte{ack(0), ack(2), {0, 3, 0, 1, 'x'}, {0, 1, 0, 1}, {0, 4, 0}, {4}, {}} {
		machine.say(packet)
	}
	machine.say(ack(1))
	check.Equal(t, "the next block", machine.hear()[:4], []byte{0, 3, 0, 2})
	machine.say(enough)
	check.Equal(t, "how much was acknowledged", s.outcome().Sent, int64(512))
}

// A machine that boots takes no notice of an answer from another address than the one it
// asked. The system would answer each of these from the address the question came from.
func TestTheAnswerComesFromTheAddressThatWasAsked(t *testing.T) {
	t.Parallel()
	for _, on := range []struct{ asked, client string }{{"127.0.0.2:0", "127.0.0.1:0"}, {"[::1]:0", "[fe80::1%lo0]:0"}} {
		var config net.ListenConfig
		if probe, err := config.ListenPacket(t.Context(), "udp", on.client); err != nil || probe.Close() != nil {
			continue
		}
		if probe, err := config.ListenPacket(t.Context(), "udp", on.asked); err != nil || probe.Close() != nil {
			continue
		}
		s := start(t, func(o *tftp.Options) { o.Addr = on.asked })
		s.write("a.efi", []byte("boot"))
		machine := s.askFrom(on.client, read("a.efi"))
		check.Equal(t, "the file", string(machine.load(512)), "boot")
		check.Equal(t, "who sent it", machine.server.(*net.UDPAddr).AddrPort().Addr(), s.Addrs()[0].Addr())
		return
	}
	t.Skip("this system has only one address for itself")
}

// lines is a log that a test can wait for.
type lines chan string

func (l lines) Write(line []byte) (int, error) {
	l <- string(line)
	return len(line), nil
}

func TestOneClientCannotHaveEverything(t *testing.T) {
	t.Parallel()
	said := make(lines, 1000)
	s := startWith(t, slog.New(slog.NewTextHandler(said, &slog.HandlerOptions{Level: slog.LevelDebug})))
	s.write("a.efi", random(4000))

	const most = 32
	var machines []*client
	for range most {
		machines = append(machines, s.ask(read("a.efi")))
	}
	for _, machine := range machines {
		machine.hear()
	}
	s.ask(read("a.efi"))
	check.Contains(t, <-said, "too many transfers at once")

	machines[0].say(enough)
	check.Contains(t, <-said, "the client cancelled a transfer")
	// That one is counted out a moment after it is written to the log.
	for range 50 {
		machine := s.ask(read("a.efi"))
		check.OK(t, machine.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
		if _, _, err := machine.ReadFrom(make([]byte, 1500)); err == nil {
			return
		}
	}
	t.Error("one that ended made no room for another")
}

func TestWhatIsUnderWayIsFinishedAfterThePortIsLetGoOf(t *testing.T) {
	t.Parallel()
	s := start(t)
	content := random(4000)
	s.write("a.efi", content)
	machine := s.ask(read("a.efi", "tsize", "0"))
	machine.hear()

	s.Close()
	next := start(t, func(o *tftp.Options) { o.Addr = s.Addrs()[0].String() })
	check.Equal(t, "the port of the next one", next.Addrs(), s.Addrs())

	waited := make(chan struct{})
	go func() {
		defer close(waited)
		s.Wait(t.Context())
	}()
	machine.say(ack(0))
	check.True(t, "the whole file", bytes.Equal(machine.load(512), content))
	<-waited
	check.Equal(t, "what became of it", s.outcome().Outcome, tftp.Complete)
}

func TestWhatTakesTooLongToFinishIsCutShort(t *testing.T) {
	t.Parallel()
	told := make(chan error, 1)
	var ended tftp.Transfer
	s := start(t, func(o *tftp.Options) {
		o.Ended = func(ctx context.Context, transfer tftp.Transfer) {
			ended = transfer
			told <- ctx.Err()
		}
	})
	s.write("a.efi", random(4000))
	s.ask(read("a.efi")).hear()

	s.Wait(done(t))
	check.Equal(t, "whether there was time to write it down", <-told, nil)
	check.Equal(t, "what became of it", ended.Outcome, tftp.Failed)
	check.Fails(t, ended.Err, "the server stopped")
}

func TestItDoesNotStartWithoutItsPortOrItsDirectory(t *testing.T) {
	t.Parallel()
	s := start(t)
	for name, c := range map[string]struct {
		options tftp.Options
		why     string
	}{
		"no directory":    {tftp.Options{Addr: "127.0.0.1:0", Dir: filepath.Join(s.dir, "none")}, "open the directory that TFTP sends"},
		"a port in use":   {tftp.Options{Addr: s.Addrs()[0].String(), Dir: s.dir}, "listen for TFTP"},
		"no such address": {tftp.Options{Addr: "127.0.0.1", Dir: s.dir}, "missing port"},
	} {
		_, err := tftp.Listen(t.Context(), c.options, testsupport.Logger())
		check.True(t, name, err != nil)
		check.Fails(t, err, c.why)
	}
}
