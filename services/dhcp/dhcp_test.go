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
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestItDoesNotStartWithoutWhatItNeeds(t *testing.T) {
	t.Parallel()
	taken, free := start(t, nil), start(t, nil)
	free.Wait(t.Context())
	right := dhcp.Options{Addr: free.Addrs()[0].String(), ServerIP: netip.MustParseAddr(serverIP), ScriptURL: script}
	for name, c := range map[string]struct {
		change func(*dhcp.Options)
		code   apierr.Code
		why    string
	}{
		"no address":         {func(o *dhcp.Options) { o.ServerIP = netip.Addr{} }, apierr.CodeInvalid, "DHCP needs an IPv4 address"},
		"an address of zero": {func(o *dhcp.Options) { o.ServerIP = netip.IPv4Unspecified() }, apierr.CodeInvalid, "DHCP needs an IPv4 address"},
		"an IPv6 address":    {func(o *dhcp.Options) { o.ServerIP = netip.IPv6LinkLocalAllNodes() }, apierr.CodeInvalid, "DHCP needs an IPv4 address"},
		"no script":          {func(o *dhcp.Options) { o.ScriptURL = "" }, "", "there is no script"},
		"a port in use":      {func(o *dhcp.Options) { o.Addr = taken.Addrs()[0].String() }, "", "listen for DHCP"},
		"its other in use":   {func(o *dhcp.Options) { o.ProxyAddr = taken.Addrs()[1].String() }, "", "listen for DHCP"},
	} {
		options := right
		c.change(&options)
		_, err := dhcp.Listen(t.Context(), options, testsupport.Logger())
		check.True(t, "this is refused: "+name, err != nil)
		check.Fails(t, err, c.why)
		check.Code(t, err, c.code)
	}
	// None of them kept the port that was free.
	s := check.Must[*dhcp.Server](t)(dhcp.Listen(t.Context(), right, testsupport.Logger()))
	s.Wait(t.Context())
}

func TestAMachineThatDoesNotSayWhatItIsIsWorthALine(t *testing.T) {
	t.Parallel()
	said := make(lines, 100)
	r := startWith(t, said.log(), nil)
	check.Equal(t, "what a new one is sent", r.ask(message{kind: discover, options: map[byte]string{60: pxe, 93: "\x00\xff"}}).file, "ipxe/undionly.kpxe")
	line := <-said
	check.Contains(t, line, "it is not known what a machine can run")
	check.Contains(t, line, "mac="+web01+" architecture=255 sent=ipxe/undionly.kpxe")
	line = <-said
	check.Contains(t, line, "msg=offered")
	check.Contains(t, line, "mac="+web01+" sent=ipxe/undionly.kpxe")

	r.ask(message{kind: discover, options: map[byte]string{60: "PXEClient"}})
	check.Contains(t, <-said, "mac="+web01+" sent=ipxe/undionly.kpxe")
}

// Everything on a network can ask for an address, and again every few hours.
func TestAMachineThatBootsIsAlwaysInTheLog(t *testing.T) {
	t.Parallel()
	said := make(lines, 100)
	r := startWith(t, slog.New(slog.NewTextHandler(said, &slog.HandlerOptions{Level: slog.LevelError})), with(here))
	r.ask(message{kind: discover, mac: "52:54:00:00:00:01"})
	r.ask(message{kind: discover, options: map[byte]string{60: pxe}})
	check.Contains(t, <-said, "msg=offered part=dhcp mac="+web01+" address=127.0.0.21")
	check.Equal(t, "how many more lines there are", len(said), 0)
}

func TestSoManyAreAnsweredAtOnceAndNoMore(t *testing.T) {
	t.Parallel()
	const most = 256
	said, held := make(lines, 1000), make(chan struct{})
	b := with(func(r dhcp.Request) (*dhcp.Grant, error) {
		<-held
		return nil, nil
	})
	r := startWith(t, said.log(), b)
	for range most {
		r.send(message{kind: discover})
		<-b.asked
	}
	r.send(message{kind: discover})
	check.Contains(t, <-said, "too many machines at once")
	close(held)
	r.Wait(t.Context())
	check.Equal(t, "how many more were looked up", len(b.asked), 0)
}

// slow is a book that never finds anything, and looks until it is told to stop.
type slow struct {
	*book

	looks chan struct{}
}

func (s slow) Offer(ctx context.Context, _ dhcp.Request) (*dhcp.Grant, error) {
	s.looks <- struct{}{}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAnAnswerThatTakesTooLongIsCutShort(t *testing.T) {
	t.Parallel()
	s := slow{with(none), make(chan struct{})}
	r := start(t, s)
	r.send(message{kind: discover})
	<-s.looks

	began := time.Now()
	r.Wait(done(t))
	check.True(t, "it was not waited for", time.Since(began) < 4*time.Second)
}

func TestAPortIsLetGoOfWhileSomethingIsUnderWay(t *testing.T) {
	t.Parallel()
	s := slow{with(none), make(chan struct{})}
	r := start(t, s)
	r.send(message{kind: discover})
	<-s.looks

	r.Close()
	next := start(t, nil, func(o *dhcp.Options) { o.Addr = r.Addrs()[0].String() })
	check.Equal(t, "what the next one says", next.ask(message{kind: discover, options: map[byte]string{60: pxe}}).file, "ipxe/snponly-shim.efi")
}
