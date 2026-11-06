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

// Package leases gives out addresses to machines that ask for one over DHCP. One of ours gets
// the address that it has, and all others one of the range that their network has for them.
package leases

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/services/names"
)

const (
	// takenFor is long enough that nobody notices a server that starts again, and short enough
	// that what is changed about a network has reached every machine on it the same day.
	takenFor = 12 * time.Hour
	// offeredFor is how long an address is kept for a machine that was offered it. Firmware can
	// take its time.
	offeredFor = 2 * time.Minute
	// asideFor is how long nobody is given an address that something else answers to, unless no
	// other is left.
	asideFor = 24 * time.Hour

	// knownFor is how long it is on record which address a machine had. One that is away for some
	// weeks has it again when it comes back.
	knownFor = 90 * 24 * time.Hour
	// lapsedFor is the same for an offer that nobody took, and for what was set aside.
	lapsedFor = 24 * time.Hour
)

// Service gives them out. It is where services/dhcp has them from.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
	own func() []netip.Addr

	// giving is held by whoever gives one out, which only one can at a time. The others would
	// wait for that with a connection to the database each, and leave none for anybody else.
	giving sync.Mutex
}

// New makes one. own is the addresses that this server is at, which nobody else can have.
func New(gdb *gorm.DB, log *slog.Logger, own func() []netip.Addr) *Service {
	return &Service{db: gdb, log: log, own: own}
}

// asker is a machine that asks for something, with what is known of it.
type asker struct {
	dhcp.Request

	mac         models.MAC
	network     *models.Network // that it is on
	nameServers []netip.Addr    // of any network
	machine     *models.Machine // with its cards, if it is one of ours
	card        models.Interface
	timeServers []netip.Addr
}

// Offer finds an address for a machine, and keeps it for a while in case it is taken.
func (s *Service) Offer(ctx context.Context, r dhcp.Request) (*dhcp.Grant, error) {
	return s.give(ctx, r, models.LeaseOffered, offeredFor, (*book).choose)
}

// Confirm lets a machine have the address that it wants, for the first time or for longer.
func (s *Service) Confirm(ctx context.Context, r dhcp.Request) (*dhcp.Grant, error) {
	return s.give(ctx, r, models.LeaseTaken, takenFor, (*book).allow)
}

// give writes down that a machine has an address, which find says. It may find none.
func (s *Service) give(
	ctx context.Context, r dhcp.Request, state models.LeaseState, lasts time.Duration, find func(*book, *asker) (netip.Addr, error),
) (*dhcp.Grant, error) {
	a, err := s.about(ctx, r)
	if a == nil || err != nil {
		return nil, err
	}
	s.giving.Lock()
	defer s.giving.Unlock()
	var b *book
	var address netip.Addr
	err = db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, models.Lease{}.TableName()); err != nil {
			return err
		}
		if b, err = s.open(tx, a); err != nil {
			return err
		}
		if address, err = find(b, a); err != nil || !address.IsValid() {
			return err
		}
		return b.write(a, address, state, lasts)
	})
	if err != nil || !address.IsValid() {
		return nil, err
	}
	if had := b.given[address]; had.MAC != "" && had.MAC != a.mac && had.Active(b.now) {
		s.log.WarnContext(ctx, "a machine has an address that was given to another, which is given a new one when it next asks",
			"address", address, "mac", a.mac, "had", had.MAC)
	}
	return a.grant(address, takenFor), nil
}

// Describe is for a machine that has an address and wants to know the rest. None is given out
// by that, so nothing is written down.
func (s *Service) Describe(ctx context.Context, r dhcp.Request) (*dhcp.Grant, error) {
	a, err := s.about(ctx, r)
	if a == nil || err != nil {
		return nil, err
	}
	return a.grant(netip.Addr{}, 0), nil
}

// Forget lets go of what a machine was offered, because it takes the offer of another server.
// That can be one on this very database, so it is still on record who was offered it.
func (s *Service) Forget(ctx context.Context, mac net.HardwareAddr) error {
	return s.end(ctx, mac, "state = ?", models.LeaseOffered)
}

// Release takes back an address. The machine is given the same one when it comes back, unless
// all the others have gone by then.
func (s *Service) Release(ctx context.Context, mac net.HardwareAddr, address netip.Addr) error {
	return s.end(ctx, mac, "address = ?", models.IP{Addr: address})
}

func (s *Service) end(ctx context.Context, mac net.HardwareAddr, which string, value any) error {
	now := db.Now()
	return s.db.WithContext(ctx).Model(&models.Lease{}).
		Where("mac = ? AND expires_at > ?", mac.String(), now).Where(which, value).
		Update("expires_at", now).Error
}

// Decline sets an address aside that a machine found somebody else at. Only the one that was
// given it can say that, or anybody could have a whole range set aside.
func (s *Service) Decline(ctx context.Context, mac net.HardwareAddr, address netip.Addr) error {
	now := db.Now()
	aside := s.db.WithContext(ctx).Model(&models.Lease{}).
		Where("mac = ? AND address = ? AND expires_at > ?", mac.String(), address.String(), now).
		Updates(map[string]any{"mac": nil, "hostname": "", "state": models.LeaseAside, "expires_at": now.Add(asideFor)})
	if aside.RowsAffected > 0 {
		s.log.WarnContext(ctx, "something else on the network answers to an address that a machine was given",
			"address", address, "mac", mac.String())
	}
	return aside.Error
}

// Prune forgets who had an address so long ago that it does not matter any more.
func (s *Service) Prune(ctx context.Context) error {
	now := db.Now()
	err := s.db.WithContext(ctx).
		Where("expires_at < ? OR (expires_at < ? AND state <> ?)", now.Add(-knownFor), now.Add(-lapsedFor), models.LeaseTaken).
		Delete(&models.Lease{}).Error
	if err != nil {
		return fmt.Errorf("forget who had an address long ago: %w", err)
	}
	return nil
}

// about is what is known of a machine that asks. There is none for one that is on no network
// of ours.
func (s *Service) about(ctx context.Context, r dhcp.Request) (*asker, error) {
	tx := s.db.WithContext(ctx)
	a := &asker{Request: r, mac: models.MAC(r.MAC.String())}
	var networks []models.Network
	if err := tx.Order("id").Find(&networks).Error; err != nil {
		return nil, err
	}

	var machines []models.Machine
	cards := s.db.Model(&models.Interface{}).Select("machine_id").Where("mac = ?", a.mac)
	if err := tx.Preload("Interfaces").Where("id IN (?)", cards).Find(&machines).Error; err != nil {
		return nil, err
	}
	for i, machine := range machines {
		at := slices.IndexFunc(machine.Interfaces, func(card models.Interface) bool { return card.MAC == a.mac })
		if at >= 0 { // It can have been taken out of the machine just now.
			a.machine, a.card = &machines[i], machine.Interfaces[at]
		}
	}
	if a.network = where(networks, r.On, a.card.Address.Addr); a.network == nil {
		return nil, nil
	}
	for _, network := range networks {
		a.nameServers = append(a.nameServers, ipv4(network.NameServers...)...)
	}

	site, err := defaults.Read(tx)
	if err != nil {
		return nil, err
	}
	a.timeServers = ipv4(site["ntp_server"])
	return a, nil
}

// where is the network that a machine is on. A card of this server can be on more than one,
// and the one that is meant is then where the machine has its own address, or else one that
// gives out addresses.
func where(networks []models.Network, on []netip.Addr, own netip.Addr) *models.Network {
	var here []*models.Network
	for _, addr := range on {
		for i := range networks {
			if networks[i].Subnet.Contains(addr) {
				here = append(here, &networks[i])
			}
		}
	}
	for _, fits := range []func(*models.Network) bool{
		func(n *models.Network) bool { return n.Subnet.Contains(own) },
		func(n *models.Network) bool { return n.GivesOut() },
		func(*models.Network) bool { return true },
	} {
		if i := slices.IndexFunc(here, fits); i >= 0 {
			return here[i]
		}
	}
	return nil
}

// own is the address that a machine of ours has on the network that it is on, if it has one.
func (a *asker) own() netip.Addr {
	if !a.network.Subnet.Contains(a.card.Address.Addr) {
		return netip.Addr{}
	}
	return a.card.Address.Addr
}

// grant is what a machine is told. What it says itself takes the place of what its network
// says, as in its answer file, so that it has the same whichever way it was set up.
func (a *asker) grant(address netip.Addr, lasts time.Duration) *dhcp.Grant {
	on := a.network
	g := &dhcp.Grant{
		Address: address, Subnet: on.Subnet.Prefix, Router: on.Gateway.Addr, NameServers: ipv4(on.NameServers...),
		TimeServers: a.timeServers, Domain: on.Domain, MTU: on.MTU, Lease: lasts,
	}
	if a.machine == nil {
		return g
	}
	g.Hostname = label(names.Hostname(a.machine))
	// A machine that is told of two ways out takes either of them, so only its primary card is.
	if !a.card.Primary && slices.ContainsFunc(a.machine.Interfaces, func(card models.Interface) bool { return card.Primary }) {
		g.Router = netip.Addr{}
	}
	if a.card.Address.IsValid() && !a.own().IsValid() {
		return g // The rest of what it says is about another network.
	}
	g.Router = cmp.Or(a.card.Gateway.Addr, g.Router)
	g.MTU = cmp.Or(a.card.MTU, g.MTU)
	return g
}

// ipv4 is those of these that can be told to a machine here: addresses, and those of IPv4.
func ipv4(texts ...string) []netip.Addr {
	var addrs []netip.Addr
	for _, text := range texts {
		if addr, err := netip.ParseAddr(strings.TrimSpace(text)); err == nil && addr.Is4() {
			addrs = append(addrs, addr)
		}
	}
	return addrs
}

var hostname = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// label is a hostname without its domain, and nothing for what could not be one: a machine
// writes down whatever it is told.
func label(name string) string {
	first, _, _ := strings.Cut(name, ".")
	if !hostname.MatchString(first) {
		return ""
	}
	return first
}
