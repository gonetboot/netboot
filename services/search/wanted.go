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

package search

import (
	"net/netip"
	"regexp"
	"strings"

	"github.com/gonetboot/netboot/models"
)

// How well something fits what somebody looks for, the best first.
const (
	exactly   = iota // it is called that
	begins           // its name begins like that
	within           // it is somewhere in its name
	otherwise        // it is in what else there is to it, such as its address
	not
)

// wanted is what somebody looks for.
type wanted struct {
	text string // in lower case
	mac  string // the same as MACs are kept, if it can be a part of one
	addr netip.Addr
}

// These are a part of a MAC, or a whole one, as it can be written: in pairs with colons or
// hyphens between them, or in fours with dots or nothing. Those take a few digits, or a number
// would be in half of all MACs.
var (
	inPairs = regexp.MustCompile(`^[0-9a-f]{0,2}([:-][0-9a-f]{2})*[:-][0-9a-f]{0,2}$`)
	inFours = regexp.MustCompile(`^[0-9a-f]{4}(\.?[0-9a-f]{4})*\.?[0-9a-f]{0,3}$`)
	pair    = regexp.MustCompile(`[0-9a-f]{2}\B`)
)

func read(text string) wanted {
	want := wanted{text: strings.ToLower(strings.TrimSpace(text))}
	switch {
	case len(want.text) > 1 && inPairs.MatchString(want.text):
		want.mac = strings.ReplaceAll(want.text, "-", ":")
	case inFours.MatchString(want.text):
		want.mac = pair.ReplaceAllString(strings.ReplaceAll(want.text, ".", ""), "$0:")
	}
	want.addr, _ = netip.ParseAddr(want.text)
	return want
}

// fits is how well something does that is called name, and has these others to it.
func (w *wanted) fits(name string, others ...string) int {
	name = strings.ToLower(name)
	switch at := strings.Index(name, w.text); {
	case name == w.text:
		return exactly
	case at == 0:
		return begins
	case at > 0:
		return within
	}
	for _, other := range others {
		if strings.Contains(strings.ToLower(other), w.text) {
			return otherwise
		}
	}
	return not
}

// fitsNetwork finds the network that has an address in it as well.
func (w *wanted) fitsNetwork(n *models.Network) int {
	if w.addr.IsValid() && n.Subnet.Contains(w.addr) {
		return exactly
	}
	return w.fits(n.Name, n.Subnet.String())
}

// fitsCard is how well a card does, and what to say of it: its MAC if that is what was looked
// for, and the address that was, or else its first.
func (w *wanted) fitsCard(card *models.Interface) (fits int, mac models.MAC, address string) {
	fits = not
	for _, addr := range []models.IP{card.Address, card.IPv6Address} {
		if !addr.IsValid() {
			continue
		}
		if address == "" {
			address = addr.String()
		}
		if addr.Addr == w.addr {
			return exactly, "", addr.String()
		}
		if fits == not && len(w.text) > 1 && strings.Contains(addr.String(), w.text) {
			fits, address = otherwise, addr.String()
		}
	}
	if w.mac != "" && fits == not && strings.Contains(string(card.MAC), w.mac) {
		return otherwise, card.MAC, address
	}
	return fits, "", address
}
