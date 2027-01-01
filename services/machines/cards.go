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

package machines

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/networks"
)

// Card is a network card as somebody writes it down.
type Card struct {
	Name string
	MAC  string // written in any way there is, and nothing for one that is not there yet

	// Address is its own, and nothing for whatever it is given. Fixed says that the installed
	// system is told to use it, and does not ask for it.
	Address string
	Fixed   bool
	// NextFreeOn is a network that it is given an address of, the next one that nobody has. That
	// is looked for after those of its group, or after the one that NextFreeAfter says.
	NextFreeOn    uint64
	NextFreeAfter string

	Gateway string
	MTU     int
	DNSName string
	VLAN    int

	IPv6Address string
	IPv6Prefix  int
	IPv6Gateway string

	Primary bool
}

const (
	// usualCard is what the only card of a machine is called while nobody has said.
	usualCard       = "eth0"
	longestCardName = 64
	largestVLAN     = 4094
	usualIPv6Prefix = 64
)

// readCards has a machine have the cards that somebody wants, but for the addresses that it is
// still to be given.
func (o *others) readCards(d *draft, all []Card) {
	if len(all) == 0 {
		d.wrong.Add("interfaces", "A machine has one at least.")
		return
	}
	d.Interfaces = nil
	alone := len(all) == 1
	primary := alone
	for i, want := range all {
		wrong := apierr.Fields{}
		if want.Name = strings.TrimSpace(want.Name); want.Name == "" && d.ID == 0 && alone {
			want.Name = usualCard
		}
		card := o.readCard(d.Interfaces, want, wrong)
		switch {
		case alone:
			card.Primary = true
		case want.Primary && primary:
			wrong.Add("primary", "Only one of them can be the primary one.")
		case want.Primary:
			card.Primary, primary = true, true
		}
		d.Interfaces = append(d.Interfaces, card)
		under(d.wrong, fmt.Sprintf("interfaces.%d.", i), wrong)
	}
	if !primary {
		d.wrong.Add("interfaces", "Say which of them is the primary one, that it boots over.")
	}
}

// readCard makes one of what somebody wrote, beside the others that the machine has.
func (o *others) readCard(beside []models.Interface, want Card, wrong apierr.Fields) models.Interface {
	card := models.Interface{Name: want.Name, Fixed: want.Fixed, MTU: want.MTU, VLAN: want.VLAN, DNSName: strings.TrimSpace(want.DNSName)}
	has := func(is func(models.Interface) bool) bool { return slices.ContainsFunc(beside, is) }
	switch {
	case card.Name == "":
		wrong.Add("name", "It needs a name, which is what the installed system calls it, such as eno1.")
	case utf8.RuneCountInString(card.Name) > longestCardName:
		wrong.Add("name", "The name of an interface may have %d characters at most.", longestCardName)
	case !utf8.ValidString(card.Name) || strings.ContainsFunc(card.Name, unicode.IsControl):
		wrong.Add("name", "This has a character in it that cannot be seen.")
	case has(func(other models.Interface) bool { return other.Name == card.Name }):
		wrong.Add("name", "Another interface of this machine is called %s.", card.Name)
	}

	card.MAC = readMAC(wrong, want.MAC)
	if whose := o.macs[card.MAC]; whose != "" {
		wrong.Add("mac", "%s has this one.", whose)
	}
	if card.MAC != "" && has(func(other models.Interface) bool { return other.MAC == card.MAC }) {
		wrong.Add("mac", "Another interface of this machine has this one.")
	}

	on := o.readAddress(&card, want, wrong)
	if card.Address.IsValid() && has(func(other models.Interface) bool { return other.Address == card.Address }) {
		wrong.Add("address", "Another interface of this machine has this one.")
	}
	if card.Gateway = readIPv4(wrong, "gateway", want.Gateway); card.Gateway.IsValid() && on != nil {
		if why := networks.Misplaced(on.Subnet, card.Gateway.Addr); why != "" {
			wrong.Add("gateway", "%s", why)
		}
	}
	if card.MTU != 0 && (card.MTU < networks.SmallestMTU || card.MTU > networks.LargestMTU) {
		wrong.Add("mtu", "An MTU is from %d to %d. Without one it has that of its network.", networks.SmallestMTU, networks.LargestMTU)
	}
	if card.VLAN < 0 || card.VLAN > largestVLAN {
		wrong.Add("vlan", "A VLAN is from 1 to %d. Without one it is on none.", largestVLAN)
	}
	if card.DNSName != "" && !names.IsHostname(card.DNSName) {
		wrong.Add("dns_name", "This can’t be a name in DNS, such as web01-storage.example.net.")
	}
	o.readIPv6(&card, want, wrong)
	if card.IPv6Address.IsValid() && has(func(other models.Interface) bool { return other.IPv6Address == card.IPv6Address }) {
		wrong.Add("ipv6_address", "Another interface of this machine has this one.")
	}
	return card
}

// counted is how many parts a MAC can well have been given that has too few or too many.
var counted = []string{"", "one", "two", "three", "four", "five", "six", "seven", "eight"}

func readMAC(wrong apierr.Fields, text string) models.MAC {
	if text = strings.TrimSpace(text); text == "" {
		return ""
	}
	mac, err := models.ParseMAC(text)
	if err == nil {
		return mac
	}
	parts := len(strings.FieldsFunc(text, func(r rune) bool { return r == ':' || r == '-' }))
	if parts > 1 && parts != 6 && parts < len(counted) {
		wrong.Add("mac", "A MAC has six parts, and this has %s.", counted[parts])
	}
	wrong.Add("mac", "A MAC is six pairs of digits and letters from a to f, such as 52:54:00:4a:10:0b.")
	return ""
}

// readAddress reads the address of a card, and says which network that is on, if any.
func (o *others) readAddress(card *models.Interface, want Card, wrong apierr.Fields) *models.Network {
	if want.NextFreeOn != 0 {
		if strings.TrimSpace(want.Address) != "" {
			wrong.Add("address", "It has either this one or the next free one.")
		}
		on, err := o.book.Network(want.NextFreeOn)
		if err != nil {
			wrong.Add("next_free_on", "%s", apierr.Message(err))
		}
		return on
	}

	card.Address = readIPv4(wrong, "address", want.Address)
	if !card.Address.IsValid() {
		if card.Fixed {
			wrong.Add("address", "A fixed address has to be said, such as 10.20.0.21.")
		}
		return nil
	}
	on := o.book.Holding(card.Address.Addr)
	if on == nil {
		if card.Fixed {
			wrong.Add("address", "No network here has this address, so nobody knows its netmask. Add the network first.")
		}
		if whose := o.whose(card.Address.Addr); whose != "" {
			wrong.Add("address", "%s", whose)
		}
		return nil
	}
	if whose := o.whose(card.Address.Addr); whose != "" {
		if next := o.book.Free(on, networks.Near{After: card.Address.Addr}, 1); len(next) > 0 {
			whose += fmt.Sprintf(" The next free one is %s.", next[0])
		}
		wrong.Add("address", "%s", whose)
	}
	if why := networks.Misplaced(on.Subnet, card.Address.Addr); why != "" {
		wrong.Add("address", "%s", why)
	}
	return on
}

// whose says who has an address already, and nothing of one that a machine can have. One that
// somebody was given for a while is not theirs to keep.
func (o *others) whose(addr netip.Addr) string {
	if name := o.addresses[addr]; name != "" {
		return name + " has this one."
	}
	switch at, _ := o.book.At(addr); at.Kind {
	case networks.Itself:
		return "This is the network address of " + o.book.Holding(addr).Name + "."
	case networks.Broadcast:
		return "This is the broadcast address of " + o.book.Holding(addr).Name + "."
	case networks.Gateway:
		return "This is the gateway of " + o.book.Holding(addr).Name + "."
	case networks.Server:
		return "Netboot itself has this one."
	default:
		return ""
	}
}

// readIPv4 reads an address that a machine can have.
func readIPv4(wrong apierr.Fields, field, text string) models.IP {
	if strings.TrimSpace(text) == "" {
		return models.IP{}
	}
	address, err := models.ParseIP(text)
	switch {
	case err != nil, !address.Is4():
		wrong.Add(field, "An address is four numbers up to 255, such as 10.20.0.21.")
	case !address.IsGlobalUnicast():
		wrong.Add(field, "No machine can have this address.")
	default:
		return address
	}
	return models.IP{}
}

func (o *others) readIPv6(card *models.Interface, want Card, wrong apierr.Fields) {
	read := func(field, text string, can func(netip.Addr) bool) models.IP {
		if strings.TrimSpace(text) == "" {
			return models.IP{}
		}
		address, err := models.ParseIP(text)
		if err != nil || !address.Is6() || !can(address.Addr) {
			wrong.Add(field, "This is no IPv6 address of a machine, such as 2001:db8::21.")
			return models.IP{}
		}
		return address
	}
	card.IPv6Address = read("ipv6_address", want.IPv6Address, netip.Addr.IsGlobalUnicast)
	card.IPv6Gateway = read("ipv6_gateway", want.IPv6Gateway, func(addr netip.Addr) bool {
		return addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast() // which is what most routers go by
	})
	if !card.IPv6Address.IsValid() {
		if card.IPv6Gateway.IsValid() {
			wrong.Add("ipv6_gateway", "It has no IPv6 address that this goes with.")
		}
		return
	}
	if whose := o.addresses[card.IPv6Address.Addr]; whose != "" {
		wrong.Add("ipv6_address", "%s has this one.", whose)
	}
	if card.IPv6Prefix = want.IPv6Prefix; card.IPv6Prefix == 0 {
		card.IPv6Prefix = usualIPv6Prefix
	}
	if card.IPv6Prefix < 0 || card.IPv6Prefix > 128 {
		wrong.Add("ipv6_prefix", "An IPv6 prefix is from 1 to 128, and mostly %d.", usualIPv6Prefix)
	}
}

// give has the cards of a machine have the next free address that want one.
func (o *others) give(d *draft) {
	if d.want == nil {
		return
	}
	for i, want := range *d.want {
		on, err := o.book.Network(want.NextFreeOn)
		if want.NextFreeOn == 0 || err != nil {
			continue
		}
		near := networks.Near{}
		if after := readIPv4(d.wrong, fmt.Sprintf("interfaces.%d.next_free_after", i), want.NextFreeAfter); after.IsValid() {
			near.After = after.Addr
		} else if d.GroupID != nil {
			near.GroupID = *d.GroupID
		}
		next := o.book.Free(on, near, 1)
		if len(next) == 0 {
			d.wrong.Add(fmt.Sprintf("interfaces.%d.address", i), "%s has no address left that is free.", on.Name)
			continue
		}
		d.Interfaces[i].Address = models.IP{Addr: next[0]}
		o.book.Take(next[0])
	}
}
