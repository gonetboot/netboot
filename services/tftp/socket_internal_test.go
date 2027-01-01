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

package tftp

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/gonetboot/netboot/testsupport/check"
)

func ask(t *testing.T, server netip.AddrPort, packet string) *net.UDPConn {
	t.Helper()
	var dialer net.Dialer
	conn := check.Must[*net.UDPConn](t)(dialer.DialUDP(t.Context(), "udp", netip.AddrPort{}, server))
	t.Cleanup(func() { _ = conn.Close() })
	check.Must[int](t)(conn.Write([]byte(packet)))
	return conn
}

// A server mostly listens on all of its addresses at once, and what it listens on does not
// say then which of them was asked.
func TestTheSystemSaysWhichAddressWasAsked(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{"127.0.0.1", "::1"} {
		s, err := listen(t.Context(), net.JoinHostPort(addr, "0"))
		if err != nil {
			t.Logf("this system does not have %s: %v", addr, err)
			continue
		}
		defer func() { _ = s.conn.Close() }()
		if !s.tells {
			t.Skip("this system does not say")
		}
		port := s.at
		s.at = netip.AddrPortFrom(netip.IPv6Unspecified(), port.Port())
		client := ask(t, port, "netboot")
		n, from, asked, err := s.read(make([]byte, 100))
		check.OK(t, err)
		check.Equal(t, "how much came", n, 7)
		check.Equal(t, "who asked", from, client.LocalAddr().(*net.UDPAddr).AddrPort())
		check.Equal(t, "whom they asked", asked, netip.MustParseAddr(addr))
	}
}

func TestOnlyAnAddressOfOneMachineIsAnsweredFrom(t *testing.T) {
	t.Parallel()
	for addr, want := range map[string]bool{
		"10.20.0.2": true, "127.0.0.1": true, "169.254.1.1": true, "2001:db8::1": true, "fe80::1%en0": true, "::1": true,
		"255.255.255.255": false, "224.0.0.1": false, "0.0.0.0": false, "ff02::1": false, "::": false,
	} {
		check.Equal(t, addr, single(netip.MustParseAddr(addr)), want)
	}
	check.Equal(t, "none at all", single(netip.Addr{}), false)
}

// This is the documentation's own address, which no machine has.
func TestAnAddressThatCannotBeAnsweredFromIsLeftToTheSystem(t *testing.T) {
	t.Parallel()
	client := ask(t, netip.MustParseAddrPort("127.0.0.1:9"), "")
	conn := check.Must[net.Conn](t)(dial(t.Context(), netip.MustParseAddr("192.0.2.1"), client.LocalAddr().(*net.UDPAddr).AddrPort()))
	defer func() { _ = conn.Close() }()
	check.Equal(t, "what the system picked", conn.LocalAddr().(*net.UDPAddr).IP.String(), "127.0.0.1")
}

// signal is a log of which a test wants to know only that something was written.
type signal chan struct{}

func (s signal) Write(line []byte) (int, error) {
	select {
	case s <- struct{}{}:
	default:
	}
	return len(line), nil
}

func TestAPortThatCannotBeReadForAWhileIsNotGivenUp(t *testing.T) {
	t.Parallel()
	warned, ended := make(signal), make(chan Transfer, 1)
	s := check.Must[*Server](t)(Listen(t.Context(), Options{
		Addr: "127.0.0.1:0", Dir: t.TempDir(), Ended: func(_ context.Context, transfer Transfer) { ended <- transfer },
	}, slog.New(slog.NewTextHandler(warned, nil))))
	defer s.Wait(t.Context())

	check.OK(t, s.socket.conn.SetReadDeadline(time.Now()))
	<-warned
	check.OK(t, s.socket.conn.SetReadDeadline(time.Time{}))
	ask(t, s.Addrs()[0], "\x00\x01a.efi\x00octet\x00")
	check.Equal(t, "what it was asked for next", (<-ended).File, "a.efi")
}
