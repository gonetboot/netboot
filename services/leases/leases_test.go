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

package leases_test

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/services/leases"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// These are machines that nobody has added, but for the first, which most tests add.
const (
	web01 models.MAC = "52:54:00:4a:10:01"
	one   models.MAC = "52:54:00:4a:20:01"
	two   models.MAC = "52:54:00:4a:20:02"
	three models.MAC = "52:54:00:4a:20:03"
)

// here is a server that is at 10.20.0.5, on 10.20.0.0/24.
type here struct {
	*leases.Service

	t   *testing.T
	db  *gorm.DB
	log *logbook.Book
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	h := &here{t: t, db: gdb, log: book}
	h.Service = h.another()
	return h
}

// another is a second server on the same database.
func (h *here) another() *leases.Service {
	own := func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("10.20.0.5")} }
	return leases.New(h.db, slog.New(h.log.Keep(slog.NewTextHandler(io.Discard, nil))), own)
}

// network adds the network that the server is on, which gives out these addresses, or none.
func (h *here) network(from, to string) *models.Network {
	h.t.Helper()
	return seed.Network(h.t, h.db, "Servers", "10.20.0.0/24", ranged(from, to), func(n *models.Network) {
		n.Gateway, n.NameServers, n.Domain, n.MTU = seed.IP("10.20.0.1"), []string{"10.20.0.53", "2001:db8::53", "10.20.0.54"}, "example.net", 9000
	})
}

func ranged(from, to string) func(*models.Network) {
	return func(n *models.Network) {
		if from != "" {
			n.RangeFrom, n.RangeTo = seed.IP(from), seed.IP(to)
		}
	}
}

// machine adds a machine that has this address.
func (h *here) machine(name string, mac models.MAC, address string) {
	h.t.Helper()
	seed.Machine(h.t, h.db, name, seed.On("eno1", mac, address))
}

// asks is what a machine says that this server hears on its own network.
func asks(mac models.MAC, change ...func(*dhcp.Request)) dhcp.Request {
	r := dhcp.Request{MAC: hardware(mac), On: []netip.Addr{netip.MustParseAddr("10.20.0.5")}}
	for _, change := range change {
		change(&r)
	}
	return r
}

func hardware(mac models.MAC) net.HardwareAddr {
	address, err := net.ParseMAC(string(mac))
	if err != nil {
		panic(err)
	}
	return address
}

func wants(address string) func(*dhcp.Request) {
	return func(r *dhcp.Request) { r.Wants = netip.MustParseAddr(address) }
}

// named is a machine that takes the offer of this server.
func named(r *dhcp.Request) { r.Named = true }

func on(addresses ...string) func(*dhcp.Request) {
	return func(r *dhcp.Request) {
		r.On = nil
		for _, address := range addresses {
			r.On = append(r.On, netip.MustParseAddr(address))
		}
	}
}

// offered is the address that a machine is offered, and nothing if there is none for it.
func (h *here) offered(mac models.MAC, change ...func(*dhcp.Request)) string {
	h.t.Helper()
	return address(check.Must[*dhcp.Grant](h.t)(h.Offer(h.t.Context(), asks(mac, change...))))
}

// takes has a machine take what it is offered, and is what that was.
func (h *here) takes(mac models.MAC) string {
	h.t.Helper()
	offered := h.offered(mac)
	grant := check.Must[*dhcp.Grant](h.t)(h.Confirm(h.t.Context(), asks(mac, wants(offered), named)))
	check.Equal(h.t, "what it is given of what it was offered", address(grant), offered)
	return offered
}

func address(grant *dhcp.Grant) string {
	if grant == nil {
		return ""
	}
	return grant.Address.String()
}

// written is what is on record of an address, if anything is.
func (h *here) written(address string) (lease models.Lease) {
	h.t.Helper()
	check.OK(h.t, h.db.Where("address = ?", address).Find(&lease).Error)
	return lease
}

// over has the time be over of what was given out, so many hours ago.
func (h *here) over(address string, hours int) {
	h.t.Helper()
	ended := db.Now().Add(-time.Duration(hours) * time.Hour)
	check.OK(h.t, h.db.Model(&models.Lease{}).Where("address = ?", address).Update("expires_at", ended).Error)
}

// logged is what was written down, the last of it first.
func (h *here) logged() (lines []string) {
	all, _ := h.log.Lines(logbook.Look{Limit: 100})
	for _, line := range all {
		lines = append(lines, line.Message+": "+line.Details)
	}
	return lines
}

// lasting checks how long an address is still somebody's, to the minute.
func lasting(t *testing.T, lease models.Lease, want time.Duration) {
	t.Helper()
	check.Equal(t, "how long it is so", time.Until(lease.ExpiresAt).Round(time.Minute), want)
}

func TestAMachineOfOursGetsItsOwnAddressAlsoWhereNoneAreGivenOut(t *testing.T) {
	h := start(t)
	h.network("", "")
	h.machine("web01", web01, "10.20.0.21")
	check.Equal(t, "what it is offered", h.offered(web01), "10.20.0.21")
	grant := check.Must[*dhcp.Grant](t)(h.Confirm(t.Context(), asks(web01, wants("10.20.0.21"), named)))
	check.Equal(t, "what it is given", *grant, dhcp.Grant{
		Address: netip.MustParseAddr("10.20.0.21"), Subnet: netip.MustParsePrefix("10.20.0.0/24"), Router: netip.MustParseAddr("10.20.0.1"),
		NameServers: []netip.Addr{netip.MustParseAddr("10.20.0.53"), netip.MustParseAddr("10.20.0.54")},
		Hostname:    "web01", Domain: "example.net", MTU: 9000, Lease: 12 * time.Hour,
	})
}

func TestNobodyElseGetsOneWhereNoneAreGivenOut(t *testing.T) {
	h := start(t)
	h.network("", "")
	h.machine("web01", web01, "")
	check.Equal(t, "what somebody unknown is offered", h.offered(one), "")
	check.Equal(t, "what a machine without an address is", h.offered(web01), "")
	check.Equal(t, "and also when it asks for one", h.offered(one, wants("10.20.0.150")), "")
}

func TestNobodyGetsAnythingOnANetworkThatIsNotOurs(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	h.machine("web01", web01, "10.20.0.21")
	for _, r := range []dhcp.Request{
		asks(web01, on("10.99.0.1"), wants("10.20.0.21")), asks(one, on("10.99.0.1"), wants("10.20.0.150")), asks(one, on()),
	} {
		for what, ask := range map[string]func() (*dhcp.Grant, error){
			"an offer":  func() (*dhcp.Grant, error) { return h.Offer(t.Context(), r) },
			"an answer": func() (*dhcp.Grant, error) { return h.Confirm(t.Context(), r) },
			"the rest":  func() (*dhcp.Grant, error) { return h.Describe(t.Context(), r) },
		} {
			check.True(t, "there is not "+what, check.Must[*dhcp.Grant](t)(ask()) == nil)
		}
	}
}

func TestAMachineThatIsElsewhereThanItsAddressGetsOneOfTheRange(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	seed.Network(t, h.db, "Storage", "10.30.0.0/16")
	seed.Machine(t, h.db, "web01", seed.On("eno1", web01, "10.30.0.21"), func(m *models.Machine) {
		m.Interfaces[0].Gateway, m.Interfaces[0].MTU = seed.IP("10.30.0.1"), 1400
	})
	grant := check.Must[*dhcp.Grant](t)(h.Offer(t.Context(), asks(web01)))
	check.Equal(t, "what it is offered", address(grant), "10.20.0.150")
	check.Equal(t, "what it is told is of the network that it is on",
		[]any{grant.Subnet.String(), grant.Router.String(), grant.MTU, grant.Hostname}, []any{"10.20.0.0/24", "10.20.0.1", 9000, "web01"})
}

func TestOnlyWhatIsNobodysIsGivenOut(t *testing.T) {
	h := start(t)
	// It begins with the gateway, and has the address of this server in it and that of a machine.
	h.network("10.20.0.1", "10.20.0.7")
	h.machine("web01", web01, "10.20.0.3")
	h.machine("web02", "52:54:00:4a:10:02", "10.20.0.7")
	for _, taken := range []string{"10.20.0.1", "10.20.0.3", "10.20.0.5"} {
		check.Equal(t, "what is offered in place of "+taken, h.offered(one, wants(taken)), "10.20.0.2")
	}
	check.Equal(t, "the next one", h.offered(two), "10.20.0.4")
	check.Equal(t, "the last one", h.offered(three), "10.20.0.6")
	check.Equal(t, "what is left", h.offered("52:54:00:4a:20:04"), "")
}

// A name server can be a machine that has its address from here, and has to keep it then.
func TestTheAddressOfANameServerIsOnlyGivenToWhoeverHasIt(t *testing.T) {
	h := start(t)
	servers := h.network("10.20.0.52", "10.20.0.56") // with name servers at .53 and .54
	seed.Network(t, h.db, "Lab", "10.40.0.0/24", func(n *models.Network) { n.NameServers = []string{"10.20.0.55"} })
	for _, taken := range []string{"10.20.0.53", "10.20.0.54", "10.20.0.55"} {
		check.Equal(t, "what is offered in place of "+taken, h.offered(one, wants(taken)), "10.20.0.52")
	}
	check.Equal(t, "the last one", h.offered(two), "10.20.0.56")
	check.Equal(t, "what is left", h.offered(three), "")

	seed.Lease(t, h.db, servers, "10.20.0.53", three)
	check.Equal(t, "it had it before", h.offered(three), "10.20.0.53")
	h.over("10.20.0.53", 1)
	check.Equal(t, "and has it again", h.takes(three), "10.20.0.53")
	h.over("10.20.0.53", 1)
	check.Equal(t, "but nobody else does once its time is over", h.offered("52:54:00:4a:20:04"), "")

	h.machine("dns", "52:54:00:4a:10:02", "10.20.0.54")
	check.Equal(t, "a machine that was told to have one", h.takes("52:54:00:4a:10:02"), "10.20.0.54")
	grant, err := h.Confirm(t.Context(), asks("52:54:00:4a:20:05", wants("10.20.0.55")))
	check.True(t, "one that has it from another server hears nothing", grant == nil && err == nil)
}

func TestAMachineIsOfferedTheSameAddressEachTime(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	check.Equal(t, "the first", h.offered(one), "10.20.0.150")
	check.Equal(t, "the second", h.offered(two), "10.20.0.151")
	check.Equal(t, "the first again", h.offered(one), "10.20.0.150")
	lease := h.written("10.20.0.150")
	check.Equal(t, "what is on record", []any{lease.MAC, lease.State}, []any{one, models.LeaseOffered})
	lasting(t, lease, 2*time.Minute)
}

func TestAMachineIsOfferedWhatItAsksForIfNobodyHasIt(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	check.Equal(t, "one that is free", h.offered(one, wants("10.20.0.160")), "10.20.0.160")
	check.Equal(t, "one that somebody has", h.offered(two, wants("10.20.0.160")), "10.20.0.150")
	check.Equal(t, "one that is not given out", h.offered(three, wants("10.20.0.200")), "10.20.0.151")
	h.over("10.20.0.160", 1)
	check.Equal(t, "one that somebody had", h.offered("52:54:00:4a:20:04", wants("10.20.0.160")), "10.20.0.160")
}

func TestAMachineThatComesBackGetsTheAddressThatItHad(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	check.Equal(t, "the first", h.takes(one), "10.20.0.150")
	check.Equal(t, "the second", h.takes(two), "10.20.0.151")
	h.over("10.20.0.150", 48)
	h.over("10.20.0.151", 24)
	check.Equal(t, "the second again", h.offered(two), "10.20.0.151")
	check.Equal(t, "the first again, also when it asks for another", h.offered(one, wants("10.20.0.199")), "10.20.0.150")
}

func TestAMachineHasAnAddressOnEachNetworkThatItIsOn(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	seed.Network(t, h.db, "Lab", "10.40.0.0/24", ranged("10.40.0.150", "10.40.0.199"))
	h.takes(two)
	check.Equal(t, "what it has at first", h.takes(one), "10.20.0.151")
	check.Equal(t, "what it is offered elsewhere", h.offered(one, on("10.40.0.5"), wants("10.20.0.151")), "10.40.0.150")
	for range 20 {
		check.Equal(t, "what it is offered when it is back", h.offered(one, wants("10.40.0.150")), "10.20.0.151")
	}
}

// A server can have given out many thousands of addresses, and every machine that boots asks for
// its own twice over.
func TestWhoIsKnownIsFoundWithoutReadingAboutAllOthers(t *testing.T) {
	h := start(t)
	network := h.network("10.20.0.10", "10.20.0.250")
	h.machine("web01", web01, "10.20.0.7")
	for i := range 50 {
		seed.Lease(t, h.db, network, fmt.Sprintf("10.20.0.%d", 100+i), models.MAC(fmt.Sprintf("52:54:00:4a:50:%02x", i)))
	}
	had := h.takes(one)
	var read int64
	check.OK(t, h.db.Callback().Query().After("*").Register("test:read", func(tx *gorm.DB) {
		if _, locks := tx.Statement.Clauses["FOR"]; !locks {
			read += tx.RowsAffected
		}
	}))
	for what, ask := range map[string]func() string{
		"one of ours":                    func() string { return h.offered(web01) },
		"one that comes back":            func() string { return h.offered(one) },
		"one that asks for what is free": func() string { return h.offered(two, wants("10.20.0.240")) },
		"one that wants to have its longer": func() string {
			return address(check.Must[*dhcp.Grant](t)(h.Confirm(t.Context(), asks(one, wants(had)))))
		},
	} {
		read = 0
		check.True(t, what+" has an address", ask() != "")
		check.True(t, fmt.Sprintf("for %s the database is asked for few rows, and not for %d", what, read), read < 20)
	}
}

func TestARangeThatIsUsedUpGivesOutWhatRanOutLongestAgo(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.152")
	for _, mac := range []models.MAC{one, two, three} {
		h.takes(mac)
	}
	const next = models.MAC("52:54:00:4a:20:04")
	check.Equal(t, "what is left while all are somebody's", h.offered(next), "")
	h.over("10.20.0.150", 1)
	h.over("10.20.0.151", 3)
	h.over("10.20.0.152", 2)
	check.Equal(t, "what is given out again", h.offered(next), "10.20.0.151")
	check.Equal(t, "who has it", h.written("10.20.0.151").MAC, next)
	check.Equal(t, "what the one that had it gets", h.offered(two), "10.20.0.152")
}

func TestManyMachinesAtOnceAndTwoServersGiveNobodyTheAddressOfAnother(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.189")
	servers := []*leases.Service{h.Service, h.another()}
	var mu sync.Mutex
	has := map[string]string{}
	var machines sync.WaitGroup
	for i := range 40 {
		mac := models.MAC(fmt.Sprintf("52:54:00:4a:30:%02x", i))
		machines.Go(func() {
			// Both servers hear it, as they do on one network, and it takes the offer of one.
			var offers [2]string
			var both sync.WaitGroup
			for n, server := range servers {
				both.Go(func() {
					grant, err := server.Offer(t.Context(), asks(mac))
					if err != nil {
						t.Errorf("offer %s an address: %v", mac, err)
					}
					offers[n] = address(grant)
				})
			}
			both.Wait()
			if offers[0] == "" || offers[0] != offers[1] {
				t.Errorf("%s was offered %q and %q", mac, offers[0], offers[1])
				return
			}
			both.Go(func() { check.OK(t, servers[1-i%2].Forget(t.Context(), hardware(mac))) })
			grant, err := servers[i%2].Confirm(t.Context(), asks(mac, wants(offers[0]), named))
			both.Wait()
			mu.Lock()
			defer mu.Unlock()
			if other, taken := has[address(grant)]; taken || err != nil {
				t.Errorf("%s was given %q, which %q has: %v", mac, address(grant), other, err)
			}
			has[address(grant)] = string(mac)
		})
	}
	machines.Wait()
	check.Equal(t, "how many have an address", len(has), 40)
}

func TestAMachineHasItsAddressForTwelveHours(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	r := asks(one, wants(h.offered(one)), named, func(r *dhcp.Request) { r.Hostname = "web-tmp-3" })
	grant := check.Must[*dhcp.Grant](t)(h.Confirm(t.Context(), r))
	check.Equal(t, "what it is told of it", []any{address(grant), grant.Lease}, []any{"10.20.0.150", 12 * time.Hour})
	lease := h.written("10.20.0.150")
	check.Equal(t, "what is on record", []any{lease.MAC, lease.State, lease.Hostname}, []any{one, models.LeaseTaken, "web-tmp-3"})
	lasting(t, lease, 12*time.Hour)

	// It asks for longer before that is over, or after, and firmware does not say its name.
	h.over("10.20.0.150", 1)
	again := check.Must[*dhcp.Grant](t)(h.Confirm(t.Context(), asks(one, wants("10.20.0.150"), on("10.20.0.150"))))
	check.Equal(t, "what it is told then", again, grant)
	check.Equal(t, "what it is called", h.written("10.20.0.150").Hostname, "web-tmp-3")
	lasting(t, h.written("10.20.0.150"), 12*time.Hour)
}

func TestWhatAMachineHasIsNoShorterItsBecauseItAsksAgain(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	h.takes(one)
	check.Equal(t, "what it is offered", h.offered(one), "10.20.0.150")
	check.OK(t, h.Forget(t.Context(), hardware(one)))
	check.Equal(t, "what is on record", h.written("10.20.0.150").State, models.LeaseTaken)
	lasting(t, h.written("10.20.0.150"), 12*time.Hour)
}

func TestWhenAMachineIsRefusedAndWhenItHearsNothing(t *testing.T) {
	h := start(t)
	network := h.network("10.20.0.150", "10.20.0.199")
	h.machine("web01", web01, "10.20.0.21")
	check.Equal(t, "what the first has", h.takes(one), "10.20.0.150")
	check.Equal(t, "what the second is offered", h.offered(two), "10.20.0.151")
	for name, c := range map[string]struct {
		asks    dhcp.Request
		refused bool
	}{
		"what another has":                            {asks(two, wants("10.20.0.150"), named), true},
		"what a machine of ours has":                  {asks(two, wants("10.20.0.21")), true},
		"what this server has":                        {asks(two, wants("10.20.0.5"), named), true},
		"another than it was offered":                 {asks(two, wants("10.20.0.160"), named), true},
		"one of another network":                      {asks(two, wants("10.99.0.21")), true},
		"another than its own":                        {asks(web01, wants("10.20.0.160")), true},
		"one that it was offered, and nobody recalls": {asks(three, wants("10.20.0.160"), named), true},
		"one that it may have from another server":    {asks(three, wants("10.20.0.160")), false},
		"none": {asks(two, named), false},
	} {
		grant, err := h.Confirm(t.Context(), c.asks)
		if grant != nil || errors.Is(err, dhcp.ErrRefused) != c.refused || !c.refused && err != nil {
			t.Errorf("a machine that wants %s: it got %v and %v", name, grant, err)
		}
	}
	check.True(t, "the first still has its address", check.Must[*dhcp.Grant](t)(h.Confirm(t.Context(), asks(one, wants("10.20.0.150")))) != nil)
	check.True(t, "the second can take its own", check.Must[*dhcp.Grant](t)(h.Confirm(t.Context(), asks(two, wants("10.20.0.151")))) != nil)

	// Somebody has other plans for these addresses, so whoever has one has to move.
	check.OK(t, h.db.Model(network).Update("range_from", "10.20.0.151").Error)
	_, err := h.Confirm(t.Context(), asks(one, wants("10.20.0.150")))
	check.True(t, "one that is given out no more is refused", errors.Is(err, dhcp.ErrRefused))
	check.Equal(t, "what it is offered then", h.offered(one), "10.20.0.152")
}

func TestAMachineOfOursGetsItsAddressWhoeverHasIt(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	check.Equal(t, "what somebody has", h.takes(one), "10.20.0.150")
	h.machine("web01", web01, "10.20.0.150")
	check.Equal(t, "what the machine gets", h.takes(web01), "10.20.0.150")
	check.Equal(t, "what is written down", h.logged(), []string{
		"a machine has an address that was given to another, which is given a new one when it next asks: " +
			"address=10.20.0.150 mac=52:54:00:4a:10:01 had=52:54:00:4a:20:01",
	})

	_, err := h.Confirm(t.Context(), asks(one, wants("10.20.0.150"), on("10.20.0.150")))
	check.True(t, "whoever had it is refused", errors.Is(err, dhcp.ErrRefused))
	check.Equal(t, "and offered another", h.offered(one), "10.20.0.151")
}

func TestAnOfferThatIsNotTakenIsFreeForOthers(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.150")
	check.Equal(t, "what the first is offered", h.offered(one), "10.20.0.150")
	check.Equal(t, "what is left", h.offered(two), "")
	check.OK(t, h.Forget(t.Context(), hardware(two)))
	check.Equal(t, "and also after another has forgotten its own", h.offered(two), "")
	check.OK(t, h.Forget(t.Context(), hardware(one)))
	check.Equal(t, "what the second gets", h.takes(two), "10.20.0.150")
}

func TestAnAddressThatIsGivenBackGoesToTheSameMachineAgain(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.151")
	check.Equal(t, "what the first has", h.takes(one), "10.20.0.150")
	check.OK(t, h.Release(t.Context(), hardware(one), netip.MustParseAddr("10.20.0.150")))
	check.Equal(t, "what another gets, as nobody has had it", h.takes(two), "10.20.0.151")
	check.Equal(t, "what the first gets again", h.takes(one), "10.20.0.150")
	check.OK(t, h.Release(t.Context(), hardware(one), netip.MustParseAddr("10.20.0.150")))
	check.Equal(t, "what is left for the next", h.takes(three), "10.20.0.150")
}

func TestOnlyWhoHasAnAddressCanGiveItUp(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.150")
	h.takes(one)
	was := h.written("10.20.0.150")
	check.OK(t, h.Release(t.Context(), hardware(two), netip.MustParseAddr("10.20.0.150")))
	check.OK(t, h.Decline(t.Context(), hardware(two), netip.MustParseAddr("10.20.0.150")))
	check.OK(t, h.Release(t.Context(), hardware(one), netip.MustParseAddr("10.20.0.151")))
	check.Equal(t, "what is on record", h.written("10.20.0.150"), was)

	h.over("10.20.0.150", 1)
	was = h.written("10.20.0.150")
	check.OK(t, h.Release(t.Context(), hardware(one), netip.MustParseAddr("10.20.0.150")))
	check.OK(t, h.Decline(t.Context(), hardware(one), netip.MustParseAddr("10.20.0.150")))
	check.Equal(t, "what is on record of who had it", h.written("10.20.0.150"), was)
	check.Equal(t, "how much is written down of that", len(h.logged()), 0)
}

func TestAnAddressThatSomethingElseAnswersToIsNobodysForADay(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.152")
	h.takes(one)
	check.OK(t, h.Decline(t.Context(), hardware(one), netip.MustParseAddr("10.20.0.150")))
	lease := h.written("10.20.0.150")
	check.Equal(t, "what is on record", []any{lease.State, lease.MAC, lease.Hostname}, []any{models.LeaseAside, models.MAC(""), ""})
	lasting(t, lease, 24*time.Hour)
	check.Equal(t, "what is written down", h.logged(), []string{
		"something else on the network answers to an address that a machine was given: address=10.20.0.150 mac=52:54:00:4a:20:01",
	})

	check.Equal(t, "what the machine gets", h.offered(one, wants("10.20.0.150")), "10.20.0.151")
	check.Equal(t, "what the next one gets", h.offered(two, wants("10.20.0.150")), "10.20.0.152")
	h.over("10.20.0.150", 0)
	check.Equal(t, "what is left a day later", h.offered(three), "10.20.0.150")
}

// A machine that turns down everything would have the whole range set aside, and nobody else could
// boot for a day.
func TestWhatWasSetAsideIsBetterThanNothing(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.152")
	h.machine("web01", web01, "10.20.0.151")
	for _, addr := range []string{"10.20.0.150", "10.20.0.152"} {
		check.Equal(t, "what it is offered", h.takes(one), addr)
		check.OK(t, h.Decline(t.Context(), hardware(one), netip.MustParseAddr(addr)))
	}
	check.OK(t, h.db.Model(&models.Lease{}).Where("address = ?", "10.20.0.150").Update("expires_at", db.Now().Add(time.Hour)).Error)
	check.Equal(t, "what was set aside longest ago", h.offered(two), "10.20.0.150")
	check.Equal(t, "what is left after that", h.offered(three), "10.20.0.152")
	check.Equal(t, "what it can have", h.takes(two), "10.20.0.150")
	check.Equal(t, "what is left in the end", h.offered("52:54:00:4a:20:04"), "")
}

// Nobody else is given the address of a machine that is away, as long as there are others. But
// whoever has once asked for one is not kept in mind for good.
func TestWhatWasGivenOutLongAgoIsForgotten(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	const day = 24
	mac := func(n int) models.MAC { return models.MAC(fmt.Sprintf("52:54:00:4a:60:%02x", n)) }
	for n, had := range []struct {
		over  int // in hours
		state models.LeaseState
	}{
		{30 * day, models.LeaseTaken}, {100 * day, models.LeaseTaken}, {-1, models.LeaseTaken},
		{2, models.LeaseOffered}, {2 * day, models.LeaseOffered}, {-1, models.LeaseAside}, {2 * day, models.LeaseAside},
	} {
		addr := h.takes(mac(n))
		check.OK(t, h.db.Model(&models.Lease{}).Where("address = ?", addr).Update("state", had.state).Error)
		h.over(addr, had.over)
	}
	testsupport.FaultsIn(t, h.db).Each(t, func() error { return h.Prune(t.Context()) })
	var left []string
	check.OK(t, h.db.Model(&models.Lease{}).Order("id").Pluck("address", &left).Error)
	check.Equal(t, "what is on record still", left, []string{"10.20.0.150", "10.20.0.152", "10.20.0.153", "10.20.0.155"})
	check.Equal(t, "what is given out to the next", h.offered(one), "10.20.0.151")
	check.Equal(t, "what a machine gets that was away for a month", h.offered(mac(0)), "10.20.0.150")
}

func TestAMachineThatFindsSomebodyAtItsOwnAddressIsStillGivenIt(t *testing.T) {
	h := start(t)
	h.network("", "")
	h.machine("web01", web01, "10.20.0.21")
	h.takes(web01)
	check.OK(t, h.Decline(t.Context(), hardware(web01), netip.MustParseAddr("10.20.0.21")))
	check.Equal(t, "what it gets", h.takes(web01), "10.20.0.21")
	check.Equal(t, "how often that is written down", len(h.logged()), 1)
}

func TestAMachineIsToldWhatItSaysItselfBeforeWhatItsNetworkSays(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	const second, third, fourth models.MAC = "52:54:00:4a:10:02", "52:54:00:4a:10:03", "52:54:00:4a:10:04"
	seed.Machine(t, h.db, "web01", func(m *models.Machine) { m.Hostname = "web01.lab.example" },
		seed.On("eno1", web01, "10.20.0.21"), seed.On("eno2", second, "10.20.0.22"),
		seed.On("eno3", third, "10.20.0.23"), seed.On("eno4", fourth, ""),
		func(m *models.Machine) {
			m.Interfaces[0].Gateway, m.Interfaces[0].MTU = seed.IP("10.20.0.2"), 1500
			m.Interfaces[2].Gateway = seed.IP("10.20.0.3")
			m.Interfaces[3].MTU = 1400
		})
	for _, c := range []struct {
		card             models.MAC
		address, gateway string
		mtu              int
	}{
		{web01, "10.20.0.21", "10.20.0.2", 1500},
		{second, "10.20.0.22", "invalid IP", 9000}, // One way out is enough for a machine.
		{third, "10.20.0.23", "10.20.0.3", 9000},
		{fourth, "10.20.0.150", "invalid IP", 1400},
	} {
		grant := check.Must[*dhcp.Grant](t)(h.Offer(t.Context(), asks(c.card)))
		check.Equal(t, "what "+string(c.card)+" is told", []any{address(grant), grant.Router.String(), grant.MTU, grant.Hostname, grant.Domain},
			[]any{c.address, c.gateway, c.mtu, "web01", "example.net"})
	}
}

func TestAMachineWhosePrimaryCardNobodyHasNamedIsToldTheGateway(t *testing.T) {
	h := start(t)
	h.network("", "")
	seed.Machine(t, h.db, "web01", seed.On("eno1", web01, "10.20.0.21"), func(m *models.Machine) { m.Interfaces[0].Primary = false })
	check.Equal(t, "its gateway", check.Must[*dhcp.Grant](t)(h.Offer(t.Context(), asks(web01))).Router.String(), "10.20.0.1")
}

func TestAMachineIsToldItsNameOnlyIfItCanBeOne(t *testing.T) {
	h := start(t)
	h.network("", "")
	for i, c := range []struct{ name, hostname, told string }{
		{"web02", "", "web02"},
		{"Database 1", "", "database-1"},
		{"web03", "WEB03", "WEB03"},
		{"web04", "not a hostname", ""},
		{"web05", ".lab.example", ""},
		{"web06", "-web06", ""},
	} {
		mac := models.MAC(fmt.Sprintf("52:54:00:4a:40:%02x", i))
		seed.Machine(t, h.db, c.name, seed.On("eno1", mac, fmt.Sprintf("10.20.0.%d", 30+i)), func(m *models.Machine) { m.Hostname = c.hostname })
		check.Equal(t, "what "+c.name+" is told", check.Must[*dhcp.Grant](t)(h.Offer(t.Context(), asks(mac))).Hostname, c.told)
	}
}

func TestATimeServerIsToldWhereItIsAnAddress(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	site := defaults.New(h.db, testsupport.Logger())
	for said, want := range map[string][]netip.Addr{
		"10.20.0.123": {netip.MustParseAddr("10.20.0.123")}, "pool.ntp.org": nil, "2001:db8::123": nil, "": nil,
	} {
		_ = check.Must[map[string]string](t)(site.Change(t.Context(), map[string]*string{"ntp_server": new(said)}))
		grant := check.Must[*dhcp.Grant](t)(h.Offer(t.Context(), asks(one)))
		check.Equal(t, "the time servers where it says "+said, grant.TimeServers, want)
	}
}

func TestAMachineThatHasAnAddressIsToldTheRest(t *testing.T) {
	h := start(t)
	h.network("", "")
	grant := check.Must[*dhcp.Grant](t)(h.Describe(t.Context(), asks(one, on("10.20.0.77"))))
	check.Equal(t, "what it is told", *grant, dhcp.Grant{
		Subnet: netip.MustParsePrefix("10.20.0.0/24"), Router: netip.MustParseAddr("10.20.0.1"),
		NameServers: []netip.Addr{netip.MustParseAddr("10.20.0.53"), netip.MustParseAddr("10.20.0.54")},
		Domain:      "example.net", MTU: 9000,
	})
	var written int64
	check.OK(t, h.db.Model(&models.Lease{}).Count(&written).Error)
	check.Equal(t, "how much is on record of it", written, int64(0))
}

func TestOfTheNetworksOnOneCableTheOneThatHasSomethingForAMachine(t *testing.T) {
	h := start(t)
	h.network("", "")
	seed.Network(t, h.db, "Lab", "10.40.0.0/24", ranged("10.40.0.150", "10.40.0.199"))
	seed.Network(t, h.db, "Storage", "10.30.0.0/24")
	h.machine("web01", web01, "10.30.0.21")
	all := on("fe80::5", "10.20.0.5", "10.40.0.5", "10.30.0.5")
	check.Equal(t, "what one of ours is offered", h.offered(web01, all), "10.30.0.21")
	check.Equal(t, "what somebody unknown is", h.offered(one, all), "10.40.0.150")
	grant := check.Must[*dhcp.Grant](t)(h.Describe(t.Context(), asks(one, on("10.20.0.5", "10.30.0.5"))))
	check.Equal(t, "which network it is told of where none gives any out", grant.Subnet.String(), "10.20.0.0/24")
}

func TestAMachineThatWasDeletedKeepsItsAddressUntilItsTimeIsOver(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	h.machine("web01", web01, "10.20.0.150")
	h.takes(web01)
	check.OK(t, h.db.Where("1 = 1").Delete(&models.Machine{}).Error)
	check.Equal(t, "what the next one is offered", h.offered(one), "10.20.0.151")
	check.Equal(t, "what it is given itself, when it asks for longer",
		address(check.Must[*dhcp.Grant](t)(h.Confirm(t.Context(), asks(web01, wants("10.20.0.150"))))), "10.20.0.150")
}

func TestADatabaseThatFailsGivesNothingOutAndLosesNothing(t *testing.T) {
	h := start(t)
	h.network("10.20.0.150", "10.20.0.199")
	h.machine("web01", web01, "10.20.0.21")
	h.takes(two)
	faults := testsupport.FaultsIn(t, h.db)
	answer := func(ask func() (*dhcp.Grant, error)) func() error {
		return func() error {
			grant, err := ask()
			if (grant == nil) == (err == nil) {
				t.Errorf("it said %v, and gave %v", err, grant)
			}
			return err
		}
	}
	given := netip.MustParseAddr("10.20.0.150")
	for _, do := range []func() error{
		answer(func() (*dhcp.Grant, error) { return h.Offer(t.Context(), asks(web01)) }),
		answer(func() (*dhcp.Grant, error) { return h.Confirm(t.Context(), asks(web01, wants("10.20.0.21"))) }),
		answer(func() (*dhcp.Grant, error) { return h.Describe(t.Context(), asks(web01)) }),
		answer(func() (*dhcp.Grant, error) { return h.Offer(t.Context(), asks(one)) }),
		func() error { return h.Forget(t.Context(), hardware(one)) },
		answer(func() (*dhcp.Grant, error) { return h.Confirm(t.Context(), asks(one, wants("10.20.0.151"), named)) }),
		func() error { return h.Release(t.Context(), hardware(one), netip.MustParseAddr("10.20.0.151")) },
		func() error { return h.Decline(t.Context(), hardware(two), given) },
	} {
		faults.Each(t, do)
	}
	check.Equal(t, "what became of the address that was declined", h.written("10.20.0.150").State, models.LeaseAside)
	check.Equal(t, "how often that is written down", len(h.logged()), 1)
}
