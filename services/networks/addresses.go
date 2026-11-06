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
	"encoding/binary"
	"net/netip"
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
	Itself    Kind = "network"   // the first of a network, which stands for the whole of it
	Broadcast Kind = "broadcast" // the last, which is everybody on it
	Gateway   Kind = "gateway"
	Server    Kind = "server" // this one
	Machine   Kind = "machine"
	Lease     Kind = "lease" // given out, to whoever asked for one
	Aside     Kind = "aside" // given to nobody for a while, because something else answered to it

	// NameServer is one that machines ask for names, of this network or of another. Nobody is
	// given its address, but a machine that is one can be told to have it.
	NameServer Kind = "name_server"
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
	book, err := s.Read(s.db.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	all := make([]Network, len(book.networks))
	for i := range book.networks {
		all[i] = Network{book.networks[i], book.on(&book.networks[i])}
	}
	return all, nil
}

// One is a network, with the machines that are on it.
func (s *Service) One(ctx context.Context, id uint64) (*Network, error) {
	book, err := s.Read(s.db.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	row, err := book.Network(id)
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
	one := &Network{*row, book.on(row)}
	for i := range one.Addresses {
		one.Addresses[i].Machine = machines[one.Addresses[i].MachineID]
	}
	return one, nil
}

// Free is the next addresses of a network that nobody has, as Book.Free says them. Two who ask
// at once are told the same: only one can then have it.
func (s *Service) Free(ctx context.Context, id uint64, near Near, n int) ([]netip.Addr, error) {
	book, err := s.Read(s.db.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	row, err := book.Network(id)
	if err != nil {
		return nil, err
	}
	return book.Free(row, near, n), nil
}

// GivenOut is how many addresses there are to give out, on all networks together, and how many
// of them somebody has.
func (s *Service) GivenOut(ctx context.Context) (used, of int, err error) {
	all, err := s.All(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, network := range all {
		if !network.GivesOut() {
			continue
		}
		of += number(network.RangeTo.Addr) - number(network.RangeFrom.Addr) + 1
		for _, address := range network.Addresses {
			if network.InRange(address.Address) {
				used++
			}
		}
	}
	return used, of, nil
}

// number is an IPv4 address as the number that it is.
func number(addr netip.Addr) int {
	four := addr.As4()
	return int(binary.BigEndian.Uint32(four[:]))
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
