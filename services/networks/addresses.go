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
	"context"
	"maps"
	"net/netip"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/states"
)

// Kind is what an address is in use for.
type Kind string

// The kinds.
const (
	Gateway Kind = "gateway"
	Server  Kind = "server" // this one
	Machine Kind = "machine"
	Lease   Kind = "lease" // given out, to whoever asked for one
	Aside   Kind = "aside" // given to nobody for a while, because something else answered to it
)

// Address is one that is in use.
type Address struct {
	Address netip.Addr
	Kind    Kind

	// MachineID is the machine that has it, if it is one of ours. One that took it from DHCP
	// is known by its MAC. Machine is how it is doing, where only one network is asked for.
	MachineID uint64
	Machine   *states.Machine
	MAC       models.MAC

	// What else is known of an address that was given out or set aside.
	LeaseID  uint64
	Hostname string
	Until    *time.Time
}

// Network is a network with the addresses of it that are in use, the lowest first.
type Network struct {
	models.Network

	Addresses []Address
}

// All is every network, by its addresses.
func (s *Service) All(ctx context.Context) ([]Network, error) {
	tx := s.db.WithContext(ctx)
	var rows []models.Network
	if err := tx.Find(&rows).Error; err != nil {
		return nil, err
	}
	taken, err := s.taken(tx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b models.Network) int { return a.Subnet.Compare(b.Subnet.Prefix) })
	all := make([]Network, len(rows))
	for i := range rows {
		all[i] = Network{rows[i], taken.on(&rows[i])}
	}
	return all, nil
}

// One is a network, with the machines that are on it.
func (s *Service) One(ctx context.Context, id uint64) (*Network, error) {
	tx := s.db.WithContext(ctx)
	row, err := find(tx, id)
	if err != nil {
		return nil, err
	}
	taken, err := s.taken(tx)
	if err != nil {
		return nil, err
	}
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	machines := make(map[uint64]*states.Machine, len(fleet.Machines))
	for i := range fleet.Machines {
		machines[fleet.Machines[i].ID] = &fleet.Machines[i]
	}
	one := &Network{*row, taken.on(row)}
	for i := range one.Addresses {
		one.Addresses[i].Machine = machines[one.Addresses[i].MachineID]
	}
	return one, nil
}

// Holding is the network that an address is on, and nil where it is on none.
func (s *Service) Holding(ctx context.Context, addr netip.Addr) (*models.Network, error) {
	var rows []models.Network
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].Subnet.Contains(addr) {
			return &rows[i], nil
		}
	}
	return nil, nil
}

// Free is the next addresses of a network that nobody has, as many as n where there are so
// many. Those that are given out come last, because a machine that keeps one of them leaves
// one less for others. Two who ask at once are told the same: only one can then have it.
func (s *Service) Free(ctx context.Context, id uint64, n int) ([]netip.Addr, error) {
	tx := s.db.WithContext(ctx)
	row, err := find(tx, id)
	if err != nil {
		return nil, err
	}
	taken, err := s.taken(tx)
	if err != nil {
		return nil, err
	}
	used := map[netip.Addr]bool{}
	for _, address := range taken.on(row) {
		used[address.Address] = true
	}

	first, last := hosts(row.Subnet)
	parts := [][2]netip.Addr{{first, last}}
	if row.GivesOut() {
		from, to := row.RangeFrom.Addr, row.RangeTo.Addr
		parts = [][2]netip.Addr{{first, from.Prev()}, {to.Next(), last}, {from, to}}
	}
	var free []netip.Addr
	for _, part := range parts {
		for addr := part[0]; len(free) < n && !part[1].Less(addr); addr = addr.Next() {
			if !used[addr] {
				free = append(free, addr)
			}
		}
	}
	return free, nil
}

// PutBack has an address given out again that was set aside.
func (s *Service) PutBack(ctx context.Context, id, leaseID uint64) error {
	var row *models.Network
	var lease models.Lease
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) (err error) {
		if row, err = find(tx, id); err != nil {
			return err
		}
		lease = models.Lease{}
		err = tx.Where("network_id = ? AND state = ?", id, models.LeaseAside).Take(&lease, leaseID).Error
		if db.IsNotFound(err) {
			return apierr.NotFound("This address is not set aside.")
		}
		if err != nil {
			return err
		}
		// Somebody may have been given it since, if its time was over.
		return tx.Where("state = ?", models.LeaseAside).Delete(&lease).Error
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "an address that was set aside can be given out again", "network", row.Name, "address", lease.Address)
	return nil
}

// taken is everything that an address can be in use for, on whichever network. It is read as
// a whole, so that a hundred networks take no more queries than one.
type taken struct {
	own    []netip.Addr
	cards  []card
	whose  map[models.MAC]uint64 // the machine that a MAC is of
	leases []models.Lease
}

// card is a network card of a machine.
type card struct {
	MachineID uint64
	Machine   string
	MAC       models.MAC
	Address   models.IP
}

func (s *Service) taken(tx *gorm.DB) (*taken, error) {
	t := &taken{own: s.own(), whose: map[models.MAC]uint64{}}
	var err error
	if t.cards, err = cards(tx); err != nil {
		return nil, err
	}
	for _, card := range t.cards {
		t.whose[card.MAC] = card.MachineID
	}
	return t, tx.Where("expires_at > ?", db.Now()).Find(&t.leases).Error
}

func cards(tx *gorm.DB) ([]card, error) {
	var all []card
	err := tx.Model(&models.Interface{}).
		Select("interfaces.machine_id, machines.name AS machine, interfaces.mac, interfaces.address").
		Joins("JOIN machines ON machines.id = interfaces.machine_id").Scan(&all).Error
	return all, err
}

// on is the addresses of a network that are in use. One can be so for more than one thing, and
// then goes by what says most of it: a gateway that is a machine of ours is that machine.
func (t *taken) on(row *models.Network) []Address {
	at := map[netip.Addr]Address{}
	add := func(address Address) {
		if row.Subnet.Contains(address.Address) {
			at[address.Address] = address
		}
	}
	for _, lease := range t.leases {
		address := Address{Address: lease.Address.Addr, Kind: Aside, LeaseID: lease.ID, Until: &lease.ExpiresAt}
		if lease.State != models.LeaseAside {
			address.Kind, address.MachineID = Lease, t.whose[lease.MAC]
			address.MAC, address.Hostname = lease.MAC, lease.Hostname
		}
		add(address)
	}
	for _, own := range t.own {
		add(Address{Address: own, Kind: Server})
	}
	add(Address{Address: row.Gateway.Addr, Kind: Gateway})
	for _, card := range t.cards {
		add(Address{Address: card.Address.Addr, Kind: Machine, MachineID: card.MachineID, MAC: card.MAC})
	}
	return slices.SortedFunc(maps.Values(at), func(a, b Address) int { return a.Address.Compare(b.Address) })
}
