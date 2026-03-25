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

// book is who has which address of a network, at one moment.
type book struct {
	now   time.Time
	given map[netip.Addr]models.Lease // also those whose time is over
	kept  map[netip.Addr]bool         // are somebody's own, and so are given to nobody who asks
}

func (s *Service) open(tx *gorm.DB, on *models.Network) (*book, error) {
	b := &book{now: db.Now(), given: map[netip.Addr]models.Lease{}, kept: map[netip.Addr]bool{on.Gateway.Addr: true}}
	for _, addr := range s.own() {
		b.kept[addr] = true
	}
	var machines []models.IP
	if err := tx.Model(&models.Interface{}).Where("address IS NOT NULL").Pluck("address", &machines).Error; err != nil {
		return nil, err
	}
	for _, addr := range machines {
		b.kept[addr.Addr] = true
	}
	var leases []models.Lease
	if err := tx.Where("network_id = ?", on.ID).Find(&leases).Error; err != nil {
		return nil, err
	}
	for _, lease := range leases {
		b.given[lease.Address.Addr] = lease
	}
	return b, nil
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
	return a.network.InRange(addr) && !b.kept[addr] && (lease.MAC == a.mac || !lease.Active(b.now))
}

// choose is the address that a machine is offered, if there is one for it. In this order: its
// own, the one that it had, the one that it asks for, one that nobody has had, and last the one
// whose time ran out longest ago.
func (b *book) choose(a *asker) (netip.Addr, error) {
	if own := a.own(); own.IsValid() {
		return own, nil
	}
	for _, addr := range []netip.Addr{b.had(a), a.Wants} {
		if b.free(a, addr) {
			return addr, nil
		}
	}
	var oldest netip.Addr
	for addr := a.network.RangeFrom.Addr; a.network.InRange(addr); addr = addr.Next() {
		if !b.free(a, addr) {
			continue
		}
		lease, given := b.given[addr]
		if !given {
			return addr, nil
		}
		if !oldest.IsValid() || lease.ExpiresAt.Before(b.given[oldest].ExpiresAt) {
			oldest = addr
		}
	}
	return oldest, nil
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
func (b *book) write(tx *gorm.DB, a *asker, addr netip.Addr, state models.LeaseState, lasts time.Duration) error {
	lease := b.given[addr]
	if lease.MAC != a.mac {
		// It takes the place of what the machine had before, and of whoever had the address.
		err := tx.Where("network_id = ? AND (mac = ? OR address = ?)", a.network.ID, a.mac, addr.String()).Delete(&models.Lease{}).Error
		if err != nil {
			return err
		}
		lease = models.Lease{NetworkID: a.network.ID, Address: models.IP{Addr: addr}, MAC: a.mac}
	} else if state == models.LeaseOffered && lease.State == models.LeaseTaken && lease.Active(b.now) {
		return nil // It has it for longer than it would be offered it.
	}
	lease.Hostname = cmp.Or(a.Hostname, lease.Hostname)
	lease.State, lease.ExpiresAt = state, b.now.Add(lasts)
	return tx.Save(&lease).Error
}
