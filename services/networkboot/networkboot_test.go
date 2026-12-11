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

package networkboot_test

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/leases"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin/secret"
	"github.com/gonetboot/netboot/services/strangers"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type texts = map[string]string

const (
	web01    models.MAC = "52:54:00:4a:10:0b"
	stranger models.MAC = "52:54:00:4a:10:0c"
)

// here is a server at 10.20.0.5, whose default route leaves from there.
type here struct {
	*networkboot.Service

	t        *testing.T
	db       *gorm.DB
	settings *settings.Service
	log      *logbook.Book
	dir      string
}

func start(t *testing.T, saved texts, change ...func(*networkboot.Options)) *here {
	t.Helper()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	seed.Settings(t, gdb, saved)
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))
	own := func() []netip.Addr {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("10.20.0.5"), netip.MustParseAddr("192.168.7.1"), netip.MustParseAddr("fe80::5")}
	}
	h := &here{
		t: t, db: gdb, log: book, dir: filepath.Join(t.TempDir(), "data", "media"),
		settings: check.Must[*settings.Service](t)(settings.New(t.Context(), gdb, log)),
	}
	o := networkboot.Options{
		DB: gdb, Log: log, Settings: h.settings, Addresses: leases.New(gdb, log, own),
		Installs: installs.New(gdb, log), Strangers: strangers.New(gdb, log), Dir: h.dir, Addr: "0.0.0.0:8080", Own: own,
	}
	// What is served there is for others to test. This says where machines are sent from there.
	o.HTTP = func() *http.Server {
		return &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, h.Base(r.Context(), "http://"+r.Host))
		})}
	}
	o.HTTPS, o.Box = o.HTTP, check.Must[*secret.Box](t)(secret.New("", t.TempDir(), log))
	for _, change := range change {
		change(&o)
	}
	h.Service = networkboot.New(o)
	h.Leaves(func() netip.Addr { return netip.MustParseAddr("10.20.0.5") })
	return h
}

// loopback is where all of them listen in a test, with these settings besides. What the network
// that this computer is on would hear of a test is not ours to say anything to.
func loopback(t *testing.T, others texts) texts {
	t.Helper()
	at := texts{"tftp_addr": free(t), "dhcp_addr": free(t), "dhcp_proxy_addr": free(t)}
	maps.Copy(at, others)
	return at
}

// free is a port that nobody listens on, where only this computer can ask. It is none of those
// that the system hands out, or it could give the same one to another test in between.
func free(t *testing.T) string {
	t.Helper()
	for {
		addr := fmt.Sprintf("127.0.0.1:%d", 20_000+(os.Getpid()*64+int(ports.Add(1)))%10_000)
		var config net.ListenConfig
		if conn, err := config.ListenPacket(t.Context(), "udp4", addr); err == nil {
			_ = conn.Close()
			return addr
		}
	}
}

var ports atomic.Int32 // that were looked at

// taken is a port that another program has.
func taken(t *testing.T, addr string) net.PacketConn {
	t.Helper()
	var config net.ListenConfig
	conn := check.Must[net.PacketConn](t)(config.ListenPacket(t.Context(), "udp4", addr))
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// save changes the settings, and nothing that others than this computer could hear of.
func (h *here) save(changes texts) {
	h.t.Helper()
	for name, text := range changes {
		// Without a place of its own there is no HTTP. The others listen where machines ask then.
		nowhere := name == "http_addr" && text == ""
		if strings.HasSuffix(name, "_addr") && !nowhere && !strings.HasPrefix(text, "127.0.0.1:") {
			h.t.Fatalf("a test must not listen at %s, which %s says", text, name)
		}
	}
	check.OK(h.t, h.Save(h.t.Context(), changes))
}

// run has it run with these settings until the test ends, or whoever is given this stops it.
func (h *here) run(changes texts) (stop func()) {
	h.t.Helper()
	h.save(loopback(h.t, changes))
	ctx, cancel := context.WithCancel(h.t.Context())
	done := make(chan struct{})
	go func() { h.Run(ctx, 10*time.Second); close(done) }()
	stop = func() { cancel(); <-done }
	h.t.Cleanup(stop)
	now := h.settings.Now()
	h.waitFor("it runs", func() bool {
		state := h.state()
		return now.TFTP != notYet(state.TFTP) && (now.DHCP != settings.DHCPOff) != notYet(state.DHCP) && (now.HTTPAddr != "") != notYet(state.HTTP)
	})
	return stop
}

func notYet(state listeners.State) bool {
	return state.Status == listeners.Off || state.Status == listeners.Starting
}

func (h *here) state() *networkboot.State {
	h.t.Helper()
	return check.Must[*networkboot.State](h.t)(h.State(h.t.Context()))
}

func (h *here) waitFor(what string, so func() bool) {
	h.t.Helper()
	for began := time.Now(); !so(); time.Sleep(time.Millisecond) {
		if time.Since(began) > 10*time.Second {
			h.t.Fatalf("this did not come to be: %s", what)
		}
	}
}

// logged is how many lines have this in them.
func (h *here) logged(text string) int {
	lines, _ := h.log.Lines(logbook.Look{Search: text, Limit: 100})
	return len(lines)
}

// strangers is who asked to boot of those that nobody has added.
func (h *here) strangers() []models.Stranger {
	h.t.Helper()
	return check.Must[[]models.Stranger](h.t)(strangers.New(h.db, testsupport.Logger()).All(h.t.Context()))
}

// ask sends a packet from this computer to a service on it, and is what comes back.
func (h *here) ask(state listeners.State, packet []byte) string {
	h.t.Helper()
	conn := h.send(state, packet)
	check.OK(h.t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	answer := make([]byte, 2000)
	n, _, err := conn.ReadFrom(answer)
	check.OK(h.t, err)
	return string(answer[:n])
}

func (h *here) send(state listeners.State, packet []byte) net.PacketConn {
	h.t.Helper()
	conn := taken(h.t, "127.0.0.1:0")
	if len(state.Addrs) == 0 {
		h.t.Fatalf("it does not listen: %+v", state)
	}
	check.Must[int](h.t)(conn.WriteTo(packet, net.UDPAddrFromAddrPort(state.Addrs[0])))
	return conn
}

// looksForABoot is what the firmware of a machine sends to everybody, or iPXE once that runs.
func looksForABoot(mac models.MAC, iPXE bool) []byte {
	card, err := net.ParseMAC(string(mac))
	if err != nil {
		panic(err)
	}
	b := make([]byte, 240, 400)
	b[0], b[1], b[2] = 1, 1, byte(len(card))
	binary.BigEndian.PutUint32(b[4:], 7)
	copy(b[28:], card)
	copy(b[236:], []byte{99, 130, 83, 99})
	option := func(code byte, value string) { b = append(append(b, code, byte(len(value))), value...) }
	option(53, "\x01")
	option(60, "PXEClient:Arch:00007:UNDI:003016")
	if iPXE {
		option(77, "iPXE")
	}
	return append(b, 255)
}

func TestMachinesAreAnsweredTheWayTheSettingsSay(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.run(texts{"dhcp_mode": "proxy"})
	state := h.state()
	check.Equal(t, "how both are", []listeners.Status{state.TFTP.Status, state.DHCP.Status}, []listeners.Status{listeners.Listening, listeners.Listening})
	check.Equal(t, "at how many ports DHCP is", len(state.DHCP.Addrs), 2)

	// The folder is there from the start, and whatever is put in it is sent.
	check.OK(t, os.WriteFile(filepath.Join(h.dir, "snponly.efi"), []byte("a program"), 0o600))
	check.Contains(t, h.ask(state.TFTP, []byte("\x00\x01snponly.efi\x00octet\x00")), "a program")

	first := h.ask(state.DHCP, looksForABoot(web01, false))
	check.Contains(t, first, "ipxe/snponly-shim.efi")
	check.Contains(t, first, "10.20.0.5")
	check.Contains(t, h.ask(state.DHCP, looksForABoot(web01, true)), "http://10.20.0.5:8080/boot.ipxe?mac=${netX/mac}")
	h.save(texts{"dhcp_mode": "off", "tftp_enabled": "false"})
	state = h.state()
	check.Equal(t, "how both are then", []listeners.Status{state.TFTP.Status, state.DHCP.Status}, []listeners.Status{listeners.Off, listeners.Off})
}

// The pages can be at an address with HTTPS then, which not every machine could go to.
func TestMachinesCanHaveAPortForThemselves(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.run(texts{"dhcp_mode": "proxy"})
	const pages = "https://netboot.example.net"
	check.Equal(t, "how it is at first", h.state().HTTP.Status, listeners.Off)
	check.Equal(t, "where machines are sent", h.state().URL, "http://10.20.0.5:8080")
	check.Equal(t, "where one goes on that has come to the pages", h.Base(t.Context(), pages), pages)

	at := free(t)
	_, port, _ := net.SplitHostPort(at)
	h.save(texts{"http_addr": at})
	was := h.state()
	check.Equal(t, "where it listens", fmt.Sprint(was.HTTP.Addrs), "["+at+"]")
	check.Equal(t, "where machines are sent then", was.URL, "http://10.20.0.5:"+port)
	check.Contains(t, h.ask(was.DHCP, looksForABoot(web01, true)), "http://10.20.0.5:"+port+"/boot.ipxe?mac=${netX/mac}")
	check.Equal(t, "where one goes on that has come to the pages", h.Base(t.Context(), pages), "http://10.20.0.5:"+port)
	fetch := func() (string, error) {
		request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+at, http.NoBody))
		request.Close = true
		answer, err := http.DefaultClient.Do(request)
		if err != nil {
			return "", err
		}
		defer func() { _ = answer.Body.Close() }()
		return string(check.Must[[]byte](t)(io.ReadAll(answer.Body))), nil
	}
	check.Equal(t, "where one goes on that has come here", check.Must[string](t)(fetch()), "http://"+at)

	// What somebody has said counts more, and is for those that come here too.
	check.OK(t, h.settings.Save(t.Context(), settings.General, texts{"public_url": "http://boot.example.net"}))
	check.Equal(t, "where machines are sent", h.state().URL, "http://boot.example.net")
	check.Equal(t, "where one goes on that has come here", check.Must[string](t)(fetch()), "http://boot.example.net")
	check.Equal(t, "since when it listens", h.state().HTTP.Since, was.HTTP.Since)

	h.save(texts{"http_addr": ""})
	check.Equal(t, "how it is without one", h.state().HTTP.Status, listeners.Off)
	_, err := fetch()
	check.True(t, "nobody answers there any more", err != nil)
}

// Firmware and iPXE leave that port out, and so does what they are told.
func TestThePortThatGoesWithoutSayingIsLeftOut(t *testing.T) {
	t.Parallel()
	h := start(t, texts{"http_addr": "80"})
	check.Equal(t, "where machines are sent", h.state().URL, "http://10.20.0.5")
	h = start(t, texts{"http_addr": "192.168.7.1:8081"})
	check.Equal(t, "where they are, if that is at one address only", h.state().URL, "http://192.168.7.1:8081")
	check.Equal(t, "which one that is", h.state().Address.String(), "192.168.7.1")

	h = start(t, texts{"http_addr": "80"}, func(o *networkboot.Options) { o.Own = func() []netip.Addr { return nil } })
	h.Leaves(func() netip.Addr { return netip.Addr{} })
	check.Equal(t, "where they are sent while nobody knows", h.state().URL, "")
	check.Equal(t, "where one goes on", h.Base(t.Context(), "http://10.20.0.5:8080"), "http://10.20.0.5:8080")
}

func TestAMachineGetsTheRestOfAFileWhenItsPortIsAnother(t *testing.T) {
	t.Parallel()
	began, goOn := make(chan struct{}), make(chan struct{})
	var leaves atomic.Bool
	h := start(t, nil, func(o *networkboot.Options) {
		o.HTTP = func() *http.Server {
			server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "the first half, ")
				_ = http.NewResponseController(w).Flush()
				close(began)
				<-goOn
				_, _ = io.WriteString(w, "and the other")
			})}
			server.RegisterOnShutdown(func() { leaves.Store(true) })
			return server
		}
	})
	at := free(t)
	stop := h.run(texts{"http_addr": at})
	got := make(chan string, 1)
	go func() {
		answer, err := http.Get("http://" + at) //nolint:noctx // it is this test that ends it
		if err != nil {
			got <- err.Error()
			return
		}
		defer func() { _ = answer.Body.Close() }()
		all, _ := io.ReadAll(answer.Body)
		got <- string(all)
	}()
	<-began
	h.save(texts{"http_addr": free(t)})
	time.Sleep(20 * time.Millisecond)
	check.True(t, "nobody is told that the server leaves while they are being answered", !leaves.Load())
	close(goOn)
	check.Equal(t, "what it gets", <-got, "the first half, and the other")
	stop()
}

func TestOnlyWhoMayBootIsSentFiles(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.run(texts{"media_allowed_cidrs": "10.20.0.0/16"})
	check.OK(t, os.WriteFile(filepath.Join(h.dir, "snponly.efi"), []byte("a program"), 0o600))
	state := h.state()
	check.Contains(t, h.ask(state.TFTP, []byte("\x00\x01snponly.efi\x00octet\x00")), "sends nothing to this address")
	h.save(texts{"media_allowed_cidrs": "127.0.0.0/8"})
	check.Contains(t, h.ask(state.TFTP, []byte("\x00\x01snponly.efi\x00octet\x00")), "a program")
	check.Equal(t, "since when it listens", h.state().TFTP.Since, state.TFTP.Since)
}

func TestOnlyWhatAChangeConcernsStartsAnew(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.run(texts{"dhcp_mode": "proxy"})
	for _, c := range []struct {
		change     texts
		tftp, dhcp bool
	}{
		{texts{"media_allowed_cidrs": "127.0.0.0/8"}, false, false},
		{texts{"tftp_addr": free(t)}, true, false},
		{texts{"dhcp_proxy_addr": free(t)}, false, true},
		{texts{"dhcp_server_ip": "10.20.0.6"}, false, true},
		{texts{"http_addr": free(t)}, false, true}, // which tells machines where that is
		{texts{"dhcp_mode": "server"}, false, true},
		{texts{"dhcp_proxy_addr": free(t)}, false, false}, // which nobody asks a server at
		{texts{"tftp_addr": free(t), "dhcp_addr": free(t)}, true, true},
	} {
		was := h.state()
		h.save(c.change)
		now := h.state()
		check.Equal(t, fmt.Sprintf("what starts anew after %v", c.change),
			[]bool{!now.TFTP.Since.Equal(was.TFTP.Since), !now.DHCP.Since.Equal(was.DHCP.Since)}, []bool{c.tftp, c.dhcp})
	}
	was := h.state()
	check.OK(t, h.settings.Save(t.Context(), settings.General, texts{"public_url": "http://boot.example.net"}))
	now := h.state()
	check.Equal(t, "whether TFTP does because of the public address", !now.TFTP.Since.Equal(was.TFTP.Since), false)
	check.Equal(t, "whether DHCP does, which tells it", !now.DHCP.Since.Equal(was.DHCP.Since), true)
}

func TestAPortThatIsTakenStopsNothingElseAndCanBeTriedAgain(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	other := taken(t, "127.0.0.1:0")
	port := other.LocalAddr().(*net.UDPAddr).Port
	h.run(texts{"dhcp_mode": "proxy", "tftp_addr": other.LocalAddr().String()})
	state := h.state()
	check.Equal(t, "how both are", []listeners.Status{state.TFTP.Status, state.DHCP.Status}, []listeners.Status{listeners.Failed, listeners.Listening})
	check.Contains(t, state.TFTP.Why, fmt.Sprintf("already uses port %d", port))

	h.Again(t.Context())
	check.Equal(t, "how it is while the other has it", h.state().TFTP.Status, listeners.Failed)
	check.OK(t, other.Close())
	h.Again(t.Context())
	check.Equal(t, "how it is after that", h.state().TFTP.Status, listeners.Listening)
	check.Equal(t, "since when the other listens", h.state().DHCP.Since, state.DHCP.Since)
	check.Equal(t, "how often TFTP was turned off", h.logged("turned off"), 0)
}

func TestAFolderThatCannotBeMadeIsToldOf(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "media")
	check.OK(t, os.WriteFile(file, nil, 0o600))
	h := start(t, nil, func(o *networkboot.Options) { o.Dir = file })
	h.run(nil)
	state := h.state()
	check.Equal(t, "how TFTP is", state.TFTP.Status, listeners.Failed)
	check.Contains(t, state.TFTP.Why, file)
}

func TestOneCanHaveThePortThatAnotherHad(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.run(texts{"dhcp_mode": "server"})
	was := h.state()
	h.save(texts{"tftp_addr": was.DHCP.Addrs[0].String(), "dhcp_addr": was.TFTP.Addrs[0].String()})
	now := h.state()
	check.Equal(t, "where they are", [][]netip.AddrPort{now.TFTP.Addrs, now.DHCP.Addrs}, [][]netip.AddrPort{was.DHCP.Addrs, was.TFTP.Addrs})
}

func TestNothingRunsBeforeItIsToldTo(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.save(loopback(t, texts{"dhcp_mode": "proxy"}))
	h.Again(t.Context())
	state := h.state()
	check.Equal(t, "how both are", []listeners.Status{state.TFTP.Status, state.DHCP.Status}, []listeners.Status{listeners.Off, listeners.Off})
}

func TestWhatHasNowhereToListenDoesNotRun(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.save(texts{"tftp_addr": free(t), "dhcp_mode": "proxy"})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { h.Run(ctx, time.Second); close(done) }()
	defer func() { stop(); <-done }()
	h.waitFor("TFTP runs", func() bool { return h.state().TFTP.Status == listeners.Listening })
	h.save(texts{"tftp_addr": free(t)}) // Once this is done, DHCP would have been started too.
	check.Equal(t, "how DHCP is", h.state().DHCP.Status, listeners.Off)
}

func TestNothingIsUnderWayAnyMoreWhenItEnds(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	stop := h.run(texts{"dhcp_mode": "proxy"})
	state := h.state()
	h.ask(state.DHCP, looksForABoot(stranger, false))
	stop()
	// What was written down of the machine is there, and could not be any more later.
	check.Equal(t, "who asked to boot", len(h.strangers()), 1)
	for _, addr := range slices.Concat(state.TFTP.Addrs, state.DHCP.Addrs) {
		taken(t, addr.String())
	}
	h.save(texts{"tftp_addr": free(t)})
	check.Equal(t, "how TFTP is after a change that comes too late", h.state().TFTP.Status, listeners.Off)
}

func TestItGivesOutAddresses(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	h.run(texts{"dhcp_mode": "server"})
	h.send(h.state().DHCP, looksForABoot(stranger, false))
	h.waitFor("the log says what to do", func() bool { return h.logged("a machine cannot boot without an address") == 1 })
	h.waitFor("it can be added, with an address", func() bool { return len(h.strangers()) == 1 })

	// One of ours has not been sent anything.
	machine := seed.Machine(t, h.db, "web01", seed.On("eno1", web01, ""))
	h.send(h.state().DHCP, looksForABoot(web01, false))
	h.waitFor("the log says so of ours as well", func() bool { return h.logged("a machine cannot boot without an address") == 2 })
	check.OK(t, h.db.Take(machine).Error)
	check.True(t, "it has no bootloader on its page", machine.BootloaderAt == nil)
	check.Equal(t, "who else asked", len(h.strangers()), 1)

	// This computer hears itself on a network of its own.
	seed.Network(t, h.db, "Loopback", "127.0.0.0/8", func(n *models.Network) { n.RangeFrom, n.RangeTo = seed.IP("127.0.0.77"), seed.IP("127.0.0.78") })
	check.True(t, "a network gives some out", h.state().GivesOut)
	answer := h.ask(h.state().DHCP, looksForABoot(stranger, false))
	check.Equal(t, "the address that a machine is offered", netip.AddrFrom4([4]byte([]byte(answer[16:20]))).String(), "127.0.0.77")
	check.Contains(t, answer, "ipxe/snponly-shim.efi")
}

func TestItIsWrittenDownWhoAskedToBoot(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	machine := seed.Machine(t, h.db, "web01", seed.On("eno1", web01, "10.20.0.21"))
	h.run(texts{"dhcp_mode": "proxy"})
	h.ask(h.state().DHCP, looksForABoot(web01, false))
	h.waitFor("the machine has it on its page", func() bool {
		var now models.Machine
		check.OK(t, h.db.Take(&now, machine.ID).Error)
		return now.BootloaderAt != nil
	})
	check.Equal(t, "who else asked", len(h.strangers()), 0)
	h.ask(h.state().DHCP, looksForABoot("52:54:00:4a:10:0c:00:01", false)) // which is no Ethernet
	h.ask(h.state().DHCP, looksForABoot(stranger, false))
	h.waitFor("the other is among those that asked", func() bool { return len(h.strangers()) > 0 })
	check.Equal(t, "who that is", h.strangers()[0].MAC, stranger)

	// It is answered as well while nobody can write that down.
	pool := check.Must[interface{ Close() error }](t)(h.db.DB())
	state := h.state()
	check.OK(t, pool.Close())
	check.Contains(t, h.ask(state.DHCP, looksForABoot(web01, false)), "ipxe/snponly-shim.efi")
	h.waitFor("the log says so", func() bool { return h.logged("could not write down that a machine asked to boot") == 1 })
}

func TestMachinesComeBackToWhereTheyAreTold(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		saved       texts
		addr        string
		change      texts
		server, url string
	}{
		"where the default route leaves from": {nil, "0.0.0.0:8080", nil, "10.20.0.5", "http://10.20.0.5:8080/boot.ipxe"},
		"where somebody says":                 {nil, ":80", texts{"dhcp_server_ip": "10.20.0.7"}, "10.20.0.7", "http://10.20.0.7/boot.ipxe"},
		"the public address": {
			texts{"public_url": "https://boot.example.net"}, ":8080", nil, "10.20.0.5", "https://boot.example.net/boot.ipxe",
		},
		"the only address that serves HTTP": {nil, "192.168.7.1:8080", nil, "192.168.7.1", "http://192.168.7.1:8080/boot.ipxe"},
		"not where nobody else gets to":     {nil, "127.0.0.1:8080", nil, "10.20.0.5", "http://10.20.0.5:8080/boot.ipxe"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := start(t, c.saved, func(o *networkboot.Options) { o.Addr = c.addr })
			change := texts{"dhcp_mode": "proxy", "tftp_enabled": "false"}
			maps.Copy(change, c.change)
			h.run(change)
			answer := h.ask(h.state().DHCP, looksForABoot(web01, true))
			check.Contains(t, answer, c.url)
			check.Equal(t, "the server that it names", netip.AddrFrom4([4]byte([]byte(answer[20:24]))).String(), c.server)
		})
	}
}

func TestAServerThatIsAtAnotherAddressByNowTellsMachinesThat(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	var at atomic.Value
	at.Store(netip.MustParseAddr("10.20.0.5"))
	h.Leaves(func() netip.Addr { return at.Load().(netip.Addr) })
	h.Hurry()
	h.run(texts{"dhcp_mode": "proxy"})
	was := h.state()
	at.Store(netip.Addr{}) // The cable is out, which changes nothing about where it is.
	check.Equal(t, "where it takes itself to be", h.state().Address.String(), "10.20.0.5")
	at.Store(netip.MustParseAddr("10.20.0.9"))
	h.waitFor("DHCP starts anew", func() bool {
		now := h.state().DHCP
		return now.Status == listeners.Listening && !now.Since.Equal(was.DHCP.Since)
	})
	check.Contains(t, h.ask(h.state().DHCP, looksForABoot(web01, true)), "http://10.20.0.9:8080/")
	check.Equal(t, "since when TFTP listens", h.state().TFTP.Since, was.TFTP.Since)
}

func TestAServerWithoutAWayOutIsAtTheOnlyAddressItHas(t *testing.T) {
	t.Parallel()
	for want, own := range map[string][]string{
		"10.20.0.5":  {"127.0.0.1", "::1", "169.254.7.7", "fe80::5", "2001:db8::5", "10.20.0.5"},
		"invalid IP": {"127.0.0.1", "10.20.0.5", "10.30.0.5"},
	} {
		h := start(t, nil, func(o *networkboot.Options) {
			o.Own = func() (all []netip.Addr) {
				for _, addr := range own {
					all = append(all, netip.MustParseAddr(addr))
				}
				return all
			}
		})
		h.Leaves(func() netip.Addr { return netip.Addr{} })
		check.Equal(t, "where it is", h.state().Address.String(), want)
	}
}

func TestTheWayOutIsFromAnAddressOfThisComputer(t *testing.T) {
	t.Parallel()
	cards := check.Must[[]net.Addr](t)(net.InterfaceAddrs())
	ctx, cancel := context.WithCancel(t.Context())
	if from := networkboot.WayOut(ctx); from.IsValid() {
		check.True(t, from.String()+" is one of its own", slices.ContainsFunc(cards, func(card net.Addr) bool { return strings.HasPrefix(card.String(), from.String()+"/") }))
	}
	cancel()
	check.True(t, "there is none when nobody waits for it", !networkboot.WayOut(ctx).IsValid())
}

func TestItSurvivesTheDatabase(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	faults := testsupport.FaultsIn(t, h.db)
	faults.Each(t, func() error { _, err := h.State(t.Context()); return err })
	faults.Each(t, func() error { return h.Save(t.Context(), texts{"dhcp_mode": "server"}) })
	check.True(t, "no network gives any addresses out", !h.state().GivesOut)
}
