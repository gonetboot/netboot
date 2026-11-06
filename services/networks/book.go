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

package networks

import (
	"net/netip"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// Book is every network with all that is in use on them, as it was at one moment. It is read as
// a whole, so that a hundred networks take no more queries than one. Whoever gives a machine an
// address reads it in the transaction that does so.
type Book struct {
	Cards []Card

	networks []models.Network
	used     map[netip.Addr]Address
}

// Card is a network card of a machine, and what is to be known of that to say whose it is.
type Card struct {
	MachineID   uint64
	Machine     string
	GroupID     *uint64
	MAC         models.MAC
	Address     models.IP
	IPv6Address models.IP
}

// Read opens the book.
func (s *Service) Read(tx *gorm.DB) (*Book, error) {
	b := &Book{used: map[netip.Addr]Address{}}
	if err := tx.Find(&b.networks).Error; err != nil {
		return nil, err
	}
	slices.SortFunc(b.networks, func(a, b models.Network) int { return a.Subnet.Compare(b.Subnet.Prefix) })
	var err error
	if b.Cards, err = cards(tx); err != nil {
		return nil, err
	}
	var leases []models.Lease
	if err := tx.Where("expires_at > ?", db.Now()).Find(&leases).Error; err != nil {
		return nil, err
	}
	b.write(leases, s.own())
	return b, nil
}

func cards(tx *gorm.DB) ([]Card, error) {
	var all []Card
	err := tx.Model(&models.Interface{}).
		Select("interfaces.machine_id, machines.name AS machine, machines.group_id, interfaces.mac, interfaces.address, interfaces.ipv6_address").
		Joins("JOIN machines ON machines.id = interfaces.machine_id").Scan(&all).Error
	return all, err
}

// write puts together what each address is in use for. One can be so for more than one thing,
// and then goes by what says most of it: a gateway that is a machine of ours is that machine.
func (b *Book) write(leases []models.Lease, own []netip.Addr) {
	whose := make(map[models.MAC]uint64, len(b.Cards))
	for _, card := range b.Cards {
		whose[card.MAC] = card.MachineID
	}
	for _, network := range b.networks {
		for _, server := range network.NameServers {
			if addr, err := netip.ParseAddr(server); err == nil {
				b.used[addr] = Address{Address: addr, Kind: NameServer}
			}
		}
	}
	for _, network := range b.networks {
		first, last := ends(network.Subnet)
		b.used[first] = Address{Address: first, Kind: Itself}
		b.used[last] = Address{Address: last, Kind: Broadcast}
	}
	for _, lease := range leases {
		address := Address{Address: lease.Address.Addr, Kind: Aside, LeaseID: lease.ID, Until: &lease.ExpiresAt}
		if lease.State != models.LeaseAside {
			address.Kind, address.MachineID = Lease, whose[lease.MAC]
			address.MAC, address.Hostname = lease.MAC, lease.Hostname
		}
		b.used[address.Address] = address
	}
	for _, addr := range own {
		b.used[addr] = Address{Address: addr, Kind: Server}
	}
	for _, network := range b.networks {
		if network.Gateway.IsValid() {
			b.used[network.Gateway.Addr] = Address{Address: network.Gateway.Addr, Kind: Gateway}
		}
	}
	for _, card := range b.Cards {
		if card.Address.IsValid() {
			b.used[card.Address.Addr] = Address{Address: card.Address.Addr, Kind: Machine, MachineID: card.MachineID, MAC: card.MAC}
		}
	}
}

// on is the addresses of a network that are in use, the lowest first.
func (b *Book) on(row *models.Network) []Address {
	var all []Address
	for addr, address := range b.used {
		if row.Subnet.Contains(addr) {
			all = append(all, address)
		}
	}
	slices.SortFunc(all, func(a, b Address) int { return a.Address.Compare(b.Address) })
	return all
}

// Network is one of them.
func (b *Book) Network(id uint64) (*models.Network, error) {
	for i := range b.networks {
		if b.networks[i].ID == id {
			return &b.networks[i], nil
		}
	}
	return nil, apierr.NotFound("This network is not here.")
}

// Holding is the network that an address is on, and nil where it is on none.
func (b *Book) Holding(addr netip.Addr) *models.Network {
	for i := range b.networks {
		if b.networks[i].Subnet.Contains(addr) {
			return &b.networks[i]
		}
	}
	return nil
}

// At is what an address is in use for, if it is.
func (b *Book) At(addr netip.Addr) (Address, bool) {
	address, used := b.used[addr]
	return address, used
}

// Take has an address be in use from here on.
func (b *Book) Take(addr netip.Addr) { b.used[addr] = Address{Address: addr, Kind: Machine} }

// Near says where a free address is looked for first: after those that the machines of a group
// have, or after another one.
type Near struct {
	GroupID uint64
	After   netip.Addr
}

// Free is the next addresses of a network that nobody has, as many as n where there are so
// many: those that come after what they are to be near to, and then the lowest. Those that are
// given out come last, because a machine that keeps one of them leaves one less for others.
func (b *Book) Free(on *models.Network, near Near, n int) []netip.Addr {
	first, last := hosts(on.Subnet)
	parts := [][2]netip.Addr{{first, last}}
	if on.GivesOut() {
		parts = [][2]netip.Addr{{first, on.RangeFrom.Prev()}, {on.RangeTo.Next(), last}}
	}
	if after := b.last(on, near); after.IsValid() {
		var beyond [][2]netip.Addr
		for _, part := range parts {
			beyond = append(beyond, [2]netip.Addr{later(part[0], after.Next()), part[1]})
		}
		parts = append(beyond, parts...)
	}
	if on.GivesOut() {
		parts = append(parts, [2]netip.Addr{on.RangeFrom.Addr, on.RangeTo.Addr})
	}

	var free []netip.Addr
	for _, part := range parts {
		for addr := part[0]; len(free) < n && !part[1].Less(addr); addr = addr.Next() {
			if _, used := b.used[addr]; !used && !slices.Contains(free, addr) {
				free = append(free, addr)
			}
		}
	}
	return free
}

// last is the address of a network that a free one is to come after, if any.
func (b *Book) last(on *models.Network, near Near) netip.Addr {
	last := near.After
	for _, card := range b.Cards {
		if near.GroupID > 0 && card.GroupID != nil && *card.GroupID == near.GroupID && on.Subnet.Contains(card.Address.Addr) {
			last = later(last, card.Address.Addr)
		}
	}
	return last
}

// later is the one of two addresses that comes after the other. None comes before all.
func later(a, b netip.Addr) netip.Addr {
	if a.Less(b) {
		return b
	}
	return a
}
