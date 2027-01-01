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

package listeners_test

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/tftp"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// These are what this is for.
var (
	_ listeners.Service = (*tftp.Server)(nil)
	_ listeners.Service = (*dhcp.Server)(nil)
)

// service is one that has something under way until it finishes, or is cut short.
type service struct {
	closed, cut atomic.Bool
	waits       atomic.Int32 // how often it was waited for

	finish func()
	done   <-chan struct{}
}

func (s *service) Addrs() []netip.AddrPort {
	return []netip.AddrPort{netip.MustParseAddrPort("127.0.0.1:69")}
}

func (s *service) Close() { s.closed.Store(true) }

func (s *service) Wait(ctx context.Context) {
	s.Close()
	s.waits.Add(1)
	select {
	case <-s.done:
	case <-ctx.Done():
		s.cut.Store(true)
		s.finish()
	}
}

func busy() *service {
	done := make(chan struct{})
	return &service{finish: sync.OnceFunc(func() { close(done) }), done: done}
}

func idle() *service {
	s := busy()
	s.finish()
	return s
}

// open is how a service is made that listens right away.
func open(s listeners.Service) func(context.Context) (listeners.Service, error) {
	return func(context.Context) (listeners.Service, error) { return s, nil }
}

func fails(err error) func(context.Context) (listeners.Service, error) {
	return func(context.Context) (listeners.Service, error) { return nil, err }
}

func TestAServiceListensFromWhenItIsStartedUntilItIsStopped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := listeners.New(testsupport.Logger())
		check.Equal(t, "one that nobody has started", l.State("tftp"), listeners.State{Status: listeners.Off})
		l.Stop("tftp")
		check.Equal(t, "one that was stopped and never ran", l.State("tftp"), listeners.State{Status: listeners.Off})

		s := idle()
		want := listeners.State{Status: listeners.Listening, Since: time.Now(), Addrs: s.Addrs()}
		check.Equal(t, "one that was started", l.Start(t.Context(), "tftp", open(s)), want)
		time.Sleep(time.Hour)
		check.Equal(t, "the same, an hour later", l.State("tftp"), want)
		check.Equal(t, "another", l.State("dhcp").Status, listeners.Off)

		l.Stop("tftp")
		check.True(t, "its port is let go of", s.closed.Load())
		check.Equal(t, "one that was stopped", l.State("tftp"), listeners.State{Status: listeners.Off, Since: time.Now()})
	})
}

func TestAServiceThatFailsSaysWhatToDoAboutIt(t *testing.T) {
	t.Parallel()
	bind := func(addr string, err error) error {
		return &net.OpError{Op: "listen", Net: "udp", Addr: net.UDPAddrFromAddrPort(netip.MustParseAddrPort(addr)), Err: os.NewSyscallError("bind", err)}
	}
	l := listeners.New(testsupport.Logger())
	for name, c := range map[string]struct {
		err error
		why string
	}{
		"taken": {
			bind("0.0.0.0:69", syscall.EADDRINUSE),
			"Something else on this server already uses port 69. Stop the other program, or choose another port.",
		},
		"taken, on Windows": {
			bind("[::]:67", syscall.Errno(10048)),
			"Something else on this server already uses port 67. Stop the other program, or choose another port.",
		},
		"not allowed": {
			bind("0.0.0.0:67", syscall.EACCES),
			"Netboot is not allowed to listen on port 67. Give it the capability CAP_NET_BIND_SERVICE, or run it as root.",
		},
		"another server’s address": {
			bind("10.20.0.9:69", syscall.EADDRNOTAVAIL),
			"This server does not have the address 10.20.0.9. Choose one that it has, or none to listen on all of them.",
		},
		"a wrong setting": {
			apierr.Invalid("DHCP needs an address.").Because(errors.New("there is none")),
			"DHCP needs an address.",
		},
		"a folder that it is not allowed to read": {
			&fs.PathError{Op: "open", Path: "/srv/tftp", Err: syscall.EACCES},
			"It could not start: open /srv/tftp: permission denied.",
		},
		"something else that is not allowed": {
			&net.OpError{Op: "dial", Net: "udp", Addr: &net.UDPAddr{IP: net.IPv4(10, 20, 0, 9), Port: 53}, Err: syscall.EACCES},
			"It could not start: dial udp 10.20.0.9:53: permission denied.",
		},
		"an address that is none": {
			&net.OpError{Op: "listen", Net: "udp", Err: errors.New("lookup nowhere: no such host")},
			"It could not start: listen udp: lookup nowhere: no such host.",
		},
	} {
		state := l.Start(t.Context(), "tftp", fails(errors.Join(c.err)))
		check.Equal(t, name, state.Why, c.why)
		check.Equal(t, name+": how it is", state.Status, listeners.Failed)
		check.Equal(t, name+": what is said later", l.State("tftp"), state)
	}
	l.Stop("tftp")
	check.Equal(t, "what is wrong with one that is turned off", l.State("tftp").Why, "")
}

func TestAPortThatWasTakenCanBeTriedAgain(t *testing.T) {
	t.Parallel()
	var config net.ListenConfig
	other := check.Must[net.PacketConn](t)(config.ListenPacket(t.Context(), "udp", "127.0.0.1:0"))
	addr := other.LocalAddr().String()
	start := func(ctx context.Context) (listeners.Service, error) {
		return tftp.Listen(ctx, tftp.Options{Addr: addr, Dir: t.TempDir()}, testsupport.Logger())
	}
	l := listeners.New(testsupport.Logger())
	defer l.Close(t.Context())
	state := l.Start(t.Context(), "tftp", start)
	check.Equal(t, "how it is", state.Status, listeners.Failed)
	check.Contains(t, state.Why, "Something else on this server already uses port "+addr[strings.LastIndex(addr, ":")+1:])

	check.OK(t, other.Close())
	state = l.Start(t.Context(), "tftp", start)
	check.Equal(t, "how it is after another try", state.Status, listeners.Listening)
	check.Equal(t, "what is wrong with it then", state.Why, "")
	check.Equal(t, "where it listens", state.Addrs, []netip.AddrPort{netip.MustParseAddrPort(addr)})
}

// A machine that is in the middle of a file must not notice that a setting was changed.
func TestTheNextOneTakesOverThePortAndTheLastOneFinishes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	check.OK(t, os.WriteFile(filepath.Join(dir, "file"), []byte(strings.Repeat("x", 600)), 0o600))
	where := "127.0.0.1:0"
	ended := make(chan tftp.Transfer, 10)
	start := func(ctx context.Context) (listeners.Service, error) {
		o := tftp.Options{Addr: where, Dir: dir, Ended: func(_ context.Context, sent tftp.Transfer) { ended <- sent }}
		return tftp.Listen(ctx, o, testsupport.Logger())
	}
	l := listeners.New(testsupport.Logger())
	where = l.Start(t.Context(), "tftp", start).Addrs[0].String()

	var config net.ListenConfig
	machine := check.Must[net.PacketConn](t)(config.ListenPacket(t.Context(), "udp", "127.0.0.1:0"))
	defer func() { _ = machine.Close() }()
	check.OK(t, machine.SetDeadline(time.Now().Add(10*time.Second)))
	ask := func() {
		to := net.UDPAddrFromAddrPort(netip.MustParseAddrPort(where))
		check.Must[int](t)(machine.WriteTo([]byte("\x00\x01file\x00octet\x00"), to))
	}
	block := func() (size int, from net.Addr) {
		b := make([]byte, 600)
		n, from, err := machine.ReadFrom(b)
		check.OK(t, err)
		check.Equal(t, "what came", b[1], byte(3))
		return n - 4, from
	}
	ask()
	size, last := block()
	check.Equal(t, "the first block", size, 512)

	check.Equal(t, "the next one", l.Start(t.Context(), "tftp", start).Addrs[0].String(), where)
	check.Must[int](t)(machine.WriteTo([]byte{0, 4, 0, 1}, last))
	size, _ = block()
	check.Equal(t, "the second block, from the last one", size, 88)
	check.Must[int](t)(machine.WriteTo([]byte{0, 4, 0, 2}, last))
	check.Equal(t, "what became of the file", (<-ended).Outcome, tftp.Complete)

	ask()
	_, next := block()
	check.Must[int](t)(machine.WriteTo([]byte{0, 5, 0, 0, 0}, next))
	check.Equal(t, "what the next one was asked and told", (<-ended).Outcome, tftp.Cancelled)
	l.Close(t.Context())
}

func TestAStartHoldsUpNobodyElse(t *testing.T) {
	t.Parallel()
	l := listeners.New(testsupport.Logger())
	old := idle()
	l.Start(t.Context(), "tftp", open(old))
	l.Start(t.Context(), "tftp", func(context.Context) (listeners.Service, error) {
		check.True(t, "the old one has let go of its port", old.closed.Load())
		check.Equal(t, "how it is meanwhile", l.State("tftp").Status, listeners.Starting)
		check.Equal(t, "how another starts", l.Start(t.Context(), "dhcp", open(idle())).Status, listeners.Listening)
		return idle(), nil
	})
	check.Equal(t, "how it is then", l.State("tftp").Status, listeners.Listening)
}

func TestWhoeverStartsAServiceCanGoAway(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		l := listeners.New(testsupport.Logger())
		began := time.Now()
		state := l.Start(gone, "dhcp", func(ctx context.Context) (listeners.Service, error) {
			check.OK(t, ctx.Err())
			<-ctx.Done() // Something that never answers, such as a name server.
			return nil, ctx.Err()
		})
		check.Equal(t, "why it was given up on", state.Why, "It could not start: context deadline exceeded.")
		check.Equal(t, "after how long", time.Since(began), 5*time.Second)
	})
}

func TestAServiceThatIsStoppedHasAMinuteToFinish(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := listeners.New(testsupport.Logger())
		replaced, stopped := busy(), busy()
		l.Start(t.Context(), "tftp", open(replaced))
		began := time.Now()
		l.Start(t.Context(), "tftp", open(stopped))
		l.Stop("tftp")
		check.Equal(t, "how long that took", time.Since(began), time.Duration(0))

		time.Sleep(time.Minute - time.Nanosecond)
		synctest.Wait()
		check.Equal(t, "whether they were cut short", []bool{replaced.cut.Load(), stopped.cut.Load()}, []bool{false, false})
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		check.Equal(t, "whether they were, a minute later", []bool{replaced.cut.Load(), stopped.cut.Load()}, []bool{true, true})
	})
}

func TestClosingWaitsAndIsForGood(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := listeners.New(testsupport.Logger())
		finished := idle()
		l.Start(t.Context(), "tftp", open(finished))
		l.Stop("tftp")
		synctest.Wait()

		all := []*service{busy(), busy(), busy()}
		l.Start(t.Context(), "tftp", open(all[0]))
		l.Start(t.Context(), "tftp", open(all[1]))
		l.Start(t.Context(), "dhcp", open(all[2]))
		for i, s := range all {
			time.AfterFunc(time.Duration(i+1)*time.Second, s.finish)
		}
		began := time.Now()
		l.Close(t.Context())
		check.Equal(t, "how long that took", time.Since(began), 3*time.Second)
		for _, s := range all {
			check.Equal(t, "closed, and cut short", []bool{s.closed.Load(), s.cut.Load()}, []bool{true, false})
		}
		check.Equal(t, "how often one was waited for that had finished before", finished.waits.Load(), int32(1))

		check.Equal(t, "how the last one is", l.State("dhcp").Status, listeners.Off)
		state := l.Start(t.Context(), "dhcp", func(context.Context) (listeners.Service, error) {
			t.Error("something was started after everything was closed")
			return idle(), nil
		})
		check.Equal(t, "how the next one is", state.Status, listeners.Off)
	})
}

func TestClosingDoesNotWaitForEver(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := listeners.New(testsupport.Logger())
		replaced, running := busy(), busy()
		l.Start(t.Context(), "tftp", open(replaced))
		l.Start(t.Context(), "tftp", open(running))
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		began := time.Now()
		l.Close(ctx)
		check.Equal(t, "how long that took", time.Since(began), 20*time.Second)
		check.Equal(t, "whether they were cut short", []bool{replaced.cut.Load(), running.cut.Load()}, []bool{true, true})
	})
}

func TestAServiceThatStartsWhileAllIsClosedIsClosedToo(t *testing.T) {
	t.Parallel()
	l := listeners.New(testsupport.Logger())
	late := idle()
	state := l.Start(t.Context(), "tftp", func(context.Context) (listeners.Service, error) {
		l.Close(t.Context()) // This does not wait for the service that is starting.
		return late, nil
	})
	check.Equal(t, "how it is", state.Status, listeners.Off)
	check.True(t, "its port is let go of", late.closed.Load())
}

// port is something that only one service can have.
type port struct {
	*service

	taken *atomic.Bool
}

func (p port) Close() {
	if !p.closed.Swap(true) {
		p.taken.Store(false)
	}
}

func (p port) Wait(context.Context) { p.Close() }

func TestOnlyOneAtATimeHasThePort(t *testing.T) {
	t.Parallel()
	l := listeners.New(testsupport.Logger())
	var taken atomic.Bool
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			for i := range 200 {
				if i%5 == 4 {
					l.Stop("tftp")
					continue
				}
				state := l.Start(t.Context(), "tftp", func(context.Context) (listeners.Service, error) {
					if taken.Swap(true) {
						return nil, errors.New("the last one still has it")
					}
					return port{busy(), &taken}, nil
				})
				check.Equal(t, "why it failed", state.Why, "")
				l.State("tftp")
			}
		})
	}
	all.Wait()
	l.Close(t.Context())
	check.True(t, "the port is free in the end", !taken.Load())
}
