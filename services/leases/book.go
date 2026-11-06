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

package leases

import (
	"cmp"
	"net/netip"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/dhcp"
)

// book is who has which address of a network, at one moment. As a network can have very many, it
// is only read as far as somebody asks.
type book struct {
	tx    *gorm.DB
	now   time.Time
	given map[netip.Addr]models.Lease // also those whose time is over
	kept  map[netip.Addr]bool         // are somebody's own, and so are given to nobody who asks

	// The name servers. One can have its address from here, and then it keeps it, but nobody
	// else is given it.
	servers map[netip.Addr]bool
}

// open reads all that there is to know of the addresses that a machine is given before any
// other: its own, the one that it had, and the one that it asks for.
func (s *Service) open(tx *gorm.DB, a *asker) (*book, error) {
	b := &book{
		tx: tx, now: db.Now(), given: map[netip.Addr]models.Lease{},
		kept: map[netip.Addr]bool{a.network.Gateway.Addr: true}, servers: map[netip.Addr]bool{},
	}
	for _, addr := range s.own() {
		b.kept[addr] = true
	}
	for _, addr := range a.nameServers {
		b.servers[addr] = true
	}
	first := []models.IP{{Addr: a.own()}, {Addr: a.Wants}}
	var leases []models.Lease
	err := tx.Where("(network_id = ? AND mac = ?) OR (network_id = ? AND address IN ?)", a.network.ID, a.mac, a.network.ID, first).Find(&leases).Error
	if err != nil {
		return nil, err
	}
	for _, lease := range leases {
		b.given[lease.Address.Addr] = lease
		first = append(first, lease.Address)
	}
	return b, b.keep("address IN ?", first)
}

// keep reads which addresses machines have as their own.
func (b *book) keep(which string, values ...any) error {
	var machines []models.IP
	err := b.tx.Model(&models.Interface{}).Where(which, values...).Pluck("address", &machines).Error
	for _, addr := range machines {
		b.kept[addr.Addr] = true
	}
	return err
}

// had is the address that a machine was given last.
func (b *book) had(a *asker) netip.Addr {
	for addr, lease := range b.given {
		if lease.MAC == a.mac {
			return addr
		}
	}
	return netip.Addr{}
}

// free reports whether a machine can be given an address of the range.
func (b *book) free(a *asker, addr netip.Addr) bool {
	lease := b.given[addr]
	return a.network.InRange(addr) && !b.kept[addr] && (lease.MAC == a.mac || !lease.Active(b.now) && !b.servers[addr])
}

// choose is the address that a machine is offered, if there is one for it. In this order: its
// own, the one that it had, the one that it asks for, one that nobody has had, the one whose
// time ran out longest ago, and last the one that was set aside longest ago.
func (b *book) choose(a *asker) (netip.Addr, error) {
	if own := a.own(); own.IsValid() {
		return own, nil
	}
	for _, addr := range []netip.Addr{b.had(a), a.Wants} {
		if b.free(a, addr) {
			return addr, nil
		}
	}
	return b.another(a.network)
}

// another is an address of the range that nobody has had, or else one that is nobody's now.
func (b *book) another(on *models.Network) (netip.Addr, error) {
	if !on.GivesOut() {
		return netip.Addr{}, nil
	}
	if err := b.keep("address IS NOT NULL"); err != nil {
		return netip.Addr{}, err
	}
	// These are the addresses of all networks. An index has them together, and does not say which
	// are of this one, so that would take far longer to find out.
	var had, over []models.IP
	if err := b.tx.Model(&models.Lease{}).Pluck("address", &had).Error; err != nil {
		return netip.Addr{}, err
	}
	known := make(map[netip.Addr]bool, len(had))
	for _, addr := range had {
		known[addr.Addr] = true
	}
	for addr := on.RangeFrom.Addr; on.InRange(addr); addr = addr.Next() {
		if !known[addr] && !b.kept[addr] && !b.servers[addr] {
			return addr, nil
		}
	}
	// What was set aside comes last, as its time is yet to run out. What answered to it may have
	// gone since, and a machine that still finds it there says so.
	err := b.tx.Model(&models.Lease{}).Where("network_id = ? AND (expires_at <= ? OR state = ?)", on.ID, b.now, models.LeaseAside).
		Order("expires_at, id").Pluck("address", &over).Error
	if err != nil {
		return netip.Addr{}, err
	}
	for _, addr := range over {
		if on.InRange(addr.Addr) && !b.kept[addr.Addr] && !b.servers[addr.Addr] {
			return addr.Addr, nil
		}
	}
	return netip.Addr{}, nil
}

// allow is the address that a machine wants, if it can have it. It is refused one that is not
// for it, so that it asks for another. But one that nothing here knows of can have its address
// from another server, and RFC 2131 has this one say nothing then.
func (b *book) allow(a *asker) (netip.Addr, error) {
	own, had := a.own(), b.had(a)
	switch {
	case !a.Wants.IsValid():
		return netip.Addr{}, nil
	case own.IsValid() && own == a.Wants:
		return own, nil
	case own.IsValid(), !a.network.Subnet.Contains(a.Wants), b.kept[a.Wants]:
		return netip.Addr{}, dhcp.ErrRefused
	case !had.IsValid() && !a.Named:
		return netip.Addr{}, nil
	case a.Wants != had, !b.free(a, had):
		return netip.Addr{}, dhcp.ErrRefused
	default:
		return had, nil
	}
}

// write has a machine have an address, and no other one on this network.
func (b *book) write(a *asker, addr netip.Addr, state models.LeaseState, lasts time.Duration) error {
	lease := b.given[addr]
	if lease.MAC != a.mac {
		// It takes the place of what the machine had before, and of whoever had the address.
		err := b.tx.Where("network_id = ? AND (mac = ? OR address = ?)", a.network.ID, a.mac, addr.String()).Delete(&models.Lease{}).Error
		if err != nil {
			return err
		}
		lease = models.Lease{NetworkID: a.network.ID, Address: models.IP{Addr: addr}, MAC: a.mac}
	} else if state == models.LeaseOffered && lease.State == models.LeaseTaken && lease.Active(b.now) {
		return nil // It has it for longer than it would be offered it.
	}
	lease.Hostname = cmp.Or(a.Hostname, lease.Hostname)
	lease.State, lease.ExpiresAt = state, b.now.Add(lasts)
	return b.tx.Save(&lease).Error
}
