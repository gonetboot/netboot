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
	"net/netip"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

func TestARelayGetsBackWhatItNeeds(t *testing.T) {
	t.Parallel()
	p := check.Must[*packet](t)(readPacket(sent("\x35\x01\x01\x52\x06\x01\x04port\xff")))
	r := reply{to: p, kind: offer, server: netip.MustParseAddr("10.20.0.5"), file: "ipxe/snponly-shim.efi"}
	b := r.bytes()
	check.Equal(t, "the relay, and the machine", string(b[24:34]), "\x0a\x1e\x00\x01\x52\x54\x00\x4a\x10\x0b")
	check.True(t, "what the relay added is last", bytes.HasSuffix(bytes.TrimRight(b, "\x00"), []byte("\x52\x06\x01\x04port\xff")))
}

func TestWhatIsTooLongForAnOptionTakesSeveral(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 600)
	b := appendOption(nil, optBootFile, []byte(long))
	check.Equal(t, "how long it is", len(b), 600+3*2)
	options := check.Must[map[byte][]byte](t)(readOptions(b))
	check.Equal(t, "what is read again", string(options[optBootFile]), long)
}

func TestWhatIsNotSetOrCannotBeSaidIsLeftOut(t *testing.T) {
	t.Parallel()
	for name, g := range map[string]Grant{
		"nothing":            {},
		"no network":         {Address: netip.MustParseAddr("10.20.0.21")},
		"only IPv6":          {NameServers: []netip.Addr{netip.MustParseAddr("2001:db8::2")}},
		"too large a packet": {MTU: 1 << 16},
	} {
		check.Equal(t, name, len(g.options()), 0)
	}
}
