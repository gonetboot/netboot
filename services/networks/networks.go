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

// Package networks is the parts of the network that machines are on: what those on each are
// told, who has which of its addresses, and which are free.
package networks

import (
	"context"
	"log/slog"
	"net/netip"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/states"
)

// Service looks after them.
type Service struct {
	db       *gorm.DB
	log      *slog.Logger
	machines *states.Service
	own      func() []netip.Addr
}

// New makes one. own is the addresses that this server is at, which nobody else can have.
func New(gdb *gorm.DB, log *slog.Logger, machines *states.Service, own func() []netip.Addr) *Service {
	return &Service{db: gdb, log: log, machines: machines, own: own}
}

// NewNetwork is a network as somebody wrote it down.
type NewNetwork struct {
	Name        string
	Comment     string
	Subnet      string
	Gateway     string
	NameServers []string
	Domain      string
	MTU         int
	RangeFrom   string
	RangeTo     string
}

// Change is what is to be different about one. What is nothing stays as it is.
type Change struct {
	Name        *string
	Comment     *string
	Subnet      *string
	Gateway     *string
	NameServers *[]string
	Domain      *string
	MTU         *int
	RangeFrom   *string
	RangeTo     *string
}

// of is a network with the change made to it, as somebody would write that down.
func (c Change) of(row *models.Network) NewNetwork {
	want := NewNetwork{
		Name: row.Name, Comment: row.Comment, Subnet: row.Subnet.String(), Gateway: row.Gateway.String(),
		NameServers: row.NameServers, Domain: row.Domain, MTU: row.MTU,
		RangeFrom: row.RangeFrom.String(), RangeTo: row.RangeTo.String(),
	}
	set(&want.Name, c.Name)
	set(&want.Comment, c.Comment)
	set(&want.Subnet, c.Subnet)
	set(&want.Gateway, c.Gateway)
	set(&want.NameServers, c.NameServers)
	set(&want.Domain, c.Domain)
	set(&want.MTU, c.MTU)
	set(&want.RangeFrom, c.RangeFrom)
	set(&want.RangeTo, c.RangeTo)
	return want
}

func set[T any](value, to *T) {
	if to != nil {
		*value = *to
	}
}

// Add adds a network.
func (s *Service) Add(ctx context.Context, want NewNetwork) (*models.Network, error) {
	var row *models.Network
	err := s.alone(ctx, func(tx *gorm.DB) (err error) {
		if row, err = check(tx, nil, want); err != nil {
			return err
		}
		return tx.Create(row).Error
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a network was added", "network", row.Name, "subnet", row.Subnet)
	return row, nil
}

// Draft is what a network would be with a change, checked as it is when that is saved.
func (s *Service) Draft(ctx context.Context, id uint64, change Change) (*models.Network, error) {
	tx := s.db.WithContext(ctx)
	was, err := find(tx, id)
	if err != nil {
		return nil, err
	}
	return check(tx, was, change.of(was))
}

// Change changes a network. Its addresses can only become others that every machine on it has
// a place in. What was given out of the rest is forgotten, and whoever has one of those is
// given another when it next asks.
func (s *Service) Change(ctx context.Context, id uint64, change Change) (*models.Network, error) {
	var row *models.Network
	err := s.alone(ctx, func(tx *gorm.DB) error {
		was, err := find(tx, id)
		if err != nil {
			return err
		}
		if row, err = check(tx, was, change.of(was)); err != nil {
			return err
		}
		if row.Subnet != was.Subnet {
			if err := forget(tx, row); err != nil {
				return err
			}
		}
		return tx.Select("*").Updates(row).Error
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a network was changed", "network", row.Name, "subnet", row.Subnet)
	return row, nil
}

// Delete removes a network, with what was given out on it. Machines that have an address there
// are told their gateway and all else by it, so it stays for as long as there are any.
func (s *Service) Delete(ctx context.Context, id uint64) error {
	var row *models.Network
	err := s.alone(ctx, func(tx *gorm.DB) (err error) {
		if row, err = find(tx, id); err != nil {
			return err
		}
		on, err := machinesOf(tx, row.Subnet.Contains)
		if err != nil {
			return err
		}
		if len(on) > 0 {
			return apierr.InUse(
				"%s still has %s on it. Machines have to be on another network first, or take their address from DHCP.",
				row.Name, names.Some(on))
		}
		return tx.Delete(row).Error
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "a network was deleted", "network", row.Name, "subnet", row.Subnet)
	return nil
}

// alone runs fn while nobody else adds or changes a network, or a machine. No two networks may
// share an address or a name, and every address that a machine has must stay on one. Both are
// seen by looking at all of them.
func (s *Service) alone(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, models.Machine{}.TableName(), models.Network{}.TableName()); err != nil {
			return err
		}
		return fn(tx)
	})
}

func find(tx *gorm.DB, id uint64) (*models.Network, error) {
	var row models.Network
	if err := tx.Take(&row, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("This network is not here.")
		}
		return nil, err
	}
	return &row, nil
}

// machinesOf is the names of the machines that have an address of a kind, each of them once.
func machinesOf(tx *gorm.DB, is func(netip.Addr) bool) ([]string, error) {
	cards, err := cards(tx)
	if err != nil {
		return nil, err
	}
	var on []string
	for _, card := range cards {
		if card.Address.IsValid() && is(card.Address.Addr) {
			on = append(on, card.Machine)
		}
	}
	slices.SortFunc(on, names.Compare)
	return slices.Compact(on), nil
}

// forget removes what was given out of addresses that nobody can have on a network.
func forget(tx *gorm.DB, row *models.Network) error {
	var leases []models.Lease
	if err := tx.Select("id", "address").Where("network_id = ?", row.ID).Find(&leases).Error; err != nil {
		return err
	}
	var gone []uint64
	for _, lease := range leases {
		if !hasPlace(row.Subnet, lease.Address.Addr) {
			gone = append(gone, lease.ID)
		}
	}
	// No engine takes any number of values in one statement.
	const atOnce = 500
	for ids := range slices.Chunk(gone, atOnce) {
		if err := tx.Delete(&models.Lease{}, ids).Error; err != nil {
			return err
		}
	}
	return nil
}
