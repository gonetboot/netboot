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
	"context"
	"log/slog"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/gonetboot/netboot/testsupport/check"
)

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
	warned, asked := make(signal), make(chan string, 1)
	s := check.Must[*Server](t)(Listen(t.Context(), Options{
		Addr: "127.0.0.1:0", ServerIP: netip.MustParseAddr("10.20.0.5"), ScriptURL: "http://10.20.0.5:8080/boot.ipxe",
		Asked: func(_ context.Context, mac net.HardwareAddr, _ string) { asked <- mac.String() },
	}, slog.New(slog.NewTextHandler(warned, nil))))
	defer s.Wait(t.Context())

	check.OK(t, s.sockets[0].SetReadDeadline(time.Now()))
	<-warned
	check.OK(t, s.sockets[0].SetReadDeadline(time.Time{}))

	var dialer net.Dialer
	machine := check.Must[*net.UDPConn](t)(dialer.DialUDP(t.Context(), "udp4", netip.AddrPort{}, s.Addrs()[0]))
	defer func() { _ = machine.Close() }()
	check.Must[int](t)(machine.Write([]byte("this is not DHCP")))
	direct := with(sent("\x35\x01\x01\x3c\x09PXEClient\xff"), func(b []byte) { clear(b[12:28]) }) // through no relay
	check.Must[int](t)(machine.Write(direct))
	check.Equal(t, "who asked next", <-asked, "52:54:00:4a:10:0b")
}
