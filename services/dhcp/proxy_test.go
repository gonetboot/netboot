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
	"net/netip"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestAProxyTellsFirmwareWhatToBoot(t *testing.T) {
	t.Parallel()
	r := start(t, nil)
	asks := message{kind: discover, secs: 4, flags: 0x8000, options: map[byte]string{60: pxe, 93: "\x00\x07", 97: guid}}
	want := answer{
		xid: 1, flags: 0x8000, has: "0.0.0.0", given: "0.0.0.0", tftp: serverIP, relay: "0.0.0.0",
		mac: web01, file: "ipxe/snponly-shim.efi",
		options: map[byte]string{53: "\x02", 54: ip(serverIP), 97: guid, 60: "PXEClient", 66: serverIP, 67: "ipxe/snponly-shim.efi"},
		order:   []byte{53, 54, 97, 60, 66, 67},
	}
	check.Equal(t, "what it is offered", r.ask(asks), want)

	// With another server's address, it asks once more on a port that only a proxy has.
	asks.kind, asks.has = request, "10.20.0.21"
	asks.options[54] = ip(serverIP)
	want.xid, want.has = 2, "10.20.0.21"
	want.options[53] = "\x05"
	r.sendTo(r.Addrs()[1], asks)
	check.Equal(t, "what it is told then", r.hear(), want)
}

func TestIPXEIsSentTheScriptAndNotItself(t *testing.T) {
	t.Parallel()
	// The field for it has 128 bytes, of which the last is a zero.
	fits := script + strings.Repeat("x", 127-len(script))
	for _, script := range []string{script, fits, fits + "x", strings.Repeat(script, 20)} {
		r := start(t, nil, func(o *dhcp.Options) { o.ScriptURL = script })
		got := r.ask(message{kind: discover, options: map[byte]string{60: pxe, 77: "iPXE", 82: "\x01\x04port"}})
		check.Equal(t, "the script", got.options[67], script)
		check.Equal(t, "the server, without which iPXE takes no notice", got.tftp, serverIP)
		check.Equal(t, "what a relay added, and is to have back at the end", got.order[len(got.order)-1], byte(82))
		check.Equal(t, "what that is", got.options[82], "\x01\x04port")
		if len(script) > len(fits) {
			script = ""
		}
		check.Equal(t, "the field for it", got.file, script)
	}
}

// Whatever a proxy has no say in is between the machine and the network's own server.
func TestAProxyLeavesEverythingElseAlone(t *testing.T) {
	t.Parallel()
	boots := map[byte]string{60: pxe}
	r := start(t, nil)
	r.silent(map[string]message{
		"a laptop":                 {kind: discover, options: map[byte]string{60: "MSFT 5.0"}},
		"something without a name": {kind: discover},
		"the end of a lease":       {kind: release, has: "10.20.0.21", options: boots},
		"an address in use":        {kind: decline, options: boots},
		"a question":               {kind: inform, has: "10.20.0.21", options: boots},
		"no kind at all":           {options: boots},
		"what another server gave": {kind: request, options: map[byte]string{60: pxe, 54: ip("10.20.0.1")}},
	})
	check.Equal(t, "who was told of", <-r.asked, last+" ipxe/snponly-shim.efi")
	check.Equal(t, "how many more were", len(r.asked), 0)
}

func TestAMachineIsToldOfWhenItBeginsToBoot(t *testing.T) {
	t.Parallel()
	r := start(t, nil)
	r.ask(message{kind: discover, options: map[byte]string{60: pxe}})
	check.Equal(t, "who began, and what it was sent", <-r.asked, web01+" ipxe/snponly-shim.efi")
	r.ask(message{kind: request, options: map[byte]string{60: pxe}})
	r.ask(message{kind: discover, options: map[byte]string{60: pxe, 77: "iPXE"}})
	r.Wait(t.Context())
	check.Equal(t, "how often it was told of again", len(r.asked), 0)
}

func TestAProxyListensTwiceAndAServerOnce(t *testing.T) {
	t.Parallel()
	check.Equal(t, "a proxy", len(start(t, nil).Addrs()), 2)
	check.Equal(t, "a proxy that is told not to", len(start(t, nil, func(o *dhcp.Options) { o.ProxyAddr = "" }).Addrs()), 1)
	check.Equal(t, "a server", len(start(t, &book{}).Addrs()), 1)
	for _, addr := range start(t, nil).Addrs() {
		check.Equal(t, "the address", addr.Addr(), netip.MustParseAddr("127.0.0.1"))
	}
}
