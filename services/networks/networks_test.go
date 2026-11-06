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

package networks_test

import (
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// here is a service of a server that is at 10.20.0.5.
type here struct {
	*networks.Service

	t   *testing.T
	db  *gorm.DB
	log *logbook.Book
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))
	own := func() []netip.Addr {
		return []netip.Addr{netip.MustParseAddr("10.20.0.5"), netip.MustParseAddr("fe80::5")}
	}
	return &here{Service: networks.New(gdb, log, states.New(gdb), own), t: t, db: gdb, log: book}
}

// servers is a network that has all there is to say of one.
func servers() networks.NewNetwork {
	return networks.NewNetwork{
		Name: "Servers", Comment: "Production, racks 1 to 4", Subnet: "10.20.0.0/24", Gateway: "10.20.0.1",
		NameServers: []string{"10.20.0.53", "10.20.0.54"}, Domain: "example.net", MTU: 9000,
		RangeFrom: "10.20.0.150", RangeTo: "10.20.0.199",
	}
}

// add adds a network, which has to work.
func (h *here) add(want networks.NewNetwork) *models.Network {
	h.t.Helper()
	return check.Must[*models.Network](h.t)(h.Add(h.t.Context(), want))
}

// inUse is what is in use of a network, a line for each address.
func (h *here) inUse(id uint64) []string {
	h.t.Helper()
	one := check.Must[*networks.Network](h.t)(h.One(h.t.Context(), id))
	lines := make([]string, len(one.Addresses))
	for i, a := range one.Addresses {
		lines[i] = strings.TrimSpace(fmt.Sprintf("%s %s", a.Address, a.Kind))
		if a.Machine != nil {
			lines[i] += " " + a.Machine.Name
		}
	}
	return lines
}

func (h *here) leases() (addresses []string) {
	h.t.Helper()
	check.OK(h.t, h.db.Model(&models.Lease{}).Order("id").Pluck("address", &addresses).Error)
	return addresses
}

// logged is the last line that was written down, and how many there are.
func (h *here) logged() (last string, lines int) {
	h.t.Helper()
	all, _ := h.log.Lines(logbook.Look{Limit: 100})
	if len(all) == 0 {
		return "", 0
	}
	return all[0].Message + ": " + all[0].Details, len(all)
}

func TestANetworkIsKeptTheOneWayItIsWritten(t *testing.T) {
	h := start(t)
	want := servers()
	want.Name, want.Subnet, want.Gateway = " Servers ", " 10.20.0.77/24 ", " 10.20.0.1 "
	want.NameServers = []string{"", " 10.20.0.53", "2001:DB8:0::53 "}
	id := h.add(want).ID

	row := check.Must[*networks.Network](t)(h.One(t.Context(), id))
	check.Equal(t, "its name", row.Name, "Servers")
	check.Equal(t, "its addresses", row.Subnet.String(), "10.20.0.0/24")
	check.Equal(t, "its gateway", row.Gateway.String(), "10.20.0.1")
	check.Equal(t, "its name servers", row.NameServers, []string{"10.20.0.53", "2001:db8::53"})
	check.Equal(t, "the rest", []any{row.Comment, row.Domain, row.MTU, row.RangeFrom.String(), row.RangeTo.String()},
		[]any{"Production, racks 1 to 4", "example.net", 9000, "10.20.0.150", "10.20.0.199"})
	line, lines := h.logged()
	check.Equal(t, "what is written down of it", line, "a network was added: network=Servers subnet=10.20.0.0/24")
	check.Equal(t, "and that once", lines, 1)
}

func TestANetworkNeedsOnlyANameAndItsAddresses(t *testing.T) {
	h := start(t)
	row := h.add(networks.NewNetwork{Name: "Lab", Subnet: "10.40.0.0/24"})
	check.True(t, "it has none of the rest", !row.Gateway.IsValid() && !row.GivesOut() && row.MTU == 0 && row.Domain == "")
	check.Equal(t, "nobody is on it", h.inUse(row.ID), []string{"10.40.0.0 network", "10.40.0.255 broadcast"})
}

func TestANetworkThatCouldNotWorkIsRefused(t *testing.T) {
	h := start(t)
	for name, c := range map[string]struct {
		change      func(*networks.NewNetwork)
		field, says string
	}{
		"no name":                      {func(n *networks.NewNetwork) { n.Name = " " }, "name", "needs a name"},
		"a comment nobody can see":     {func(n *networks.NewNetwork) { n.Comment = "a\x00b" }, "comment", "cannot be seen"},
		"no addresses":                 {func(n *networks.NewNetwork) { n.Subnet = " " }, "subnet", "needs its addresses"},
		"no size":                      {func(n *networks.NewNetwork) { n.Subnet = "10.20.0.0" }, "subnet", "the size of the whole"},
		"IPv6":                         {func(n *networks.NewNetwork) { n.Subnet = "2001:db8::/64" }, "subnet", "IPv4"},
		"too large":                    {func(n *networks.NewNetwork) { n.Subnet = "10.0.0.0/7" }, "subnet", "this is a /7"},
		"too small":                    {func(n *networks.NewNetwork) { n.Subnet = "10.20.0.0/31" }, "subnet", "this is a /31"},
		"a gateway elsewhere":          {func(n *networks.NewNetwork) { n.Gateway = "10.21.0.1" }, "gateway", "from 10.20.0.1 to 10.20.0.254"},
		"a gateway of IPv6":            {func(n *networks.NewNetwork) { n.Gateway = "2001:db8::1" }, "gateway", "from 10.20.0.1"},
		"the first address":            {func(n *networks.NewNetwork) { n.Gateway = "10.20.0.0" }, "gateway", "from 10.20.0.1"},
		"the last address":             {func(n *networks.NewNetwork) { n.Gateway = "10.20.0.255" }, "gateway", "to 10.20.0.254"},
		"a gateway by its name":        {func(n *networks.NewNetwork) { n.Gateway = "router" }, "gateway", "not an address"},
		"a name server by its name":    {func(n *networks.NewNetwork) { n.NameServers = []string{"10.20.0.53", "ns1"} }, "name_servers", "“ns1”"},
		"no domain":                    {func(n *networks.NewNetwork) { n.Domain = "example net" }, "domain", "not a domain"},
		"too long a domain":            {func(n *networks.NewNetwork) { n.Domain = strings.Repeat("a.", 127) + "a" }, "domain", "not a domain"},
		"too long a part of a domain":  {func(n *networks.NewNetwork) { n.Domain = strings.Repeat("a", 64) }, "domain", "not a domain"},
		"too small an MTU":             {func(n *networks.NewNetwork) { n.MTU = 67 }, "mtu", "from 68 to 65535"},
		"too large an MTU":             {func(n *networks.NewNetwork) { n.MTU = 65536 }, "mtu", "from 68 to 65535"},
		"a range without an end":       {func(n *networks.NewNetwork) { n.RangeTo = "" }, "range_to", "where they end"},
		"a range without a beginning":  {func(n *networks.NewNetwork) { n.RangeFrom = "" }, "range_from", "where they begin"},
		"a range that ends elsewhere":  {func(n *networks.NewNetwork) { n.RangeTo = "10.20.1.10" }, "range_to", "to 10.20.0.254"},
		"a range that starts too soon": {func(n *networks.NewNetwork) { n.RangeFrom = "10.20.0.0" }, "range_from", "from 10.20.0.1"},
		"a range backwards":            {func(n *networks.NewNetwork) { n.RangeTo = "10.20.0.149" }, "range_to", "before 10.20.0.150"},
		"a range with the gateway":     {func(n *networks.NewNetwork) { n.RangeFrom = "10.20.0.1" }, "range_from", "10.20.0.1, is among these"},
	} {
		want := servers()
		c.change(&want)
		_, err := h.Add(t.Context(), want)
		if fields := apierr.FieldsOf(err); len(fields) != 1 {
			t.Errorf("%s: one field is wrong, and this came: %v", name, err)
		}
		check.Field(t, err, c.field, c.says)
	}
	check.Equal(t, "what was kept", len(check.Must[[]networks.Network](t)(h.All(t.Context()))), 0)
}

func TestAllThatIsWrongIsSaidAtOnce(t *testing.T) {
	h := start(t)
	h.add(servers())
	_, err := h.Add(t.Context(), networks.NewNetwork{
		Name: "SERVERS", Subnet: "10.20.0.128/25", Gateway: "10.20.0.1", NameServers: []string{"ns1"}, Domain: "-", MTU: 1, RangeTo: "10",
	})
	for field, says := range map[string]string{
		"name": "called Servers already", "subnet": "overlaps Servers, which is 10.20.0.0/24", "gateway": "from 10.20.0.129",
		"name_servers": "“ns1”", "domain": "domain", "mtu": "MTU", "range_to": "not an address",
	} {
		check.Field(t, err, field, says)
	}
	check.Equal(t, "how much is wrong", len(apierr.FieldsOf(err)), 7)
}

func TestTheSmallestAndTheLargestNetwork(t *testing.T) {
	h := start(t)
	small := h.add(networks.NewNetwork{Name: "small", Subnet: "10.99.0.4/30", Gateway: "10.99.0.5", RangeFrom: "10.99.0.6", RangeTo: "10.99.0.6"})
	check.Equal(t, "what is left of it", check.Must[[]netip.Addr](t)(h.Free(t.Context(), small.ID, networks.Near{}, 9)), []netip.Addr{netip.MustParseAddr("10.99.0.6")})
	large := h.add(networks.NewNetwork{Name: "large", Subnet: "255.0.0.0/8", RangeFrom: "255.0.0.1", RangeTo: "255.255.255.252"})
	last := []netip.Addr{netip.MustParseAddr("255.255.255.253"), netip.MustParseAddr("255.255.255.254"), netip.MustParseAddr("255.0.0.1")}
	check.Equal(t, "what is free of it", check.Must[[]netip.Addr](t)(h.Free(t.Context(), large.ID, networks.Near{}, 3)), last)
}

func TestOnlyWhatIsSentIsChanged(t *testing.T) {
	h := start(t)
	row := h.add(servers())
	h.add(networks.NewNetwork{Name: "Lab", Subnet: "10.40.0.0/24"})

	same := check.Must[*models.Network](t)(h.Change(t.Context(), row.ID, networks.Change{}))
	same.UpdatedAt = row.UpdatedAt
	check.Equal(t, "with nothing to change", same, row)

	now := check.Must[*models.Network](t)(h.Change(t.Context(), row.ID, networks.Change{
		Name: new("SERVERS"), Comment: new(""), NameServers: new([]string{}), Domain: new(""), MTU: new(0), RangeTo: new("10.20.0.219"),
	}))
	kept := check.Must[*networks.Network](t)(h.One(t.Context(), row.ID))
	check.Equal(t, "what is kept is what was said", kept.RangeTo, now.RangeTo)
	check.Equal(t, "what was changed",
		[]any{kept.Name, kept.Comment, kept.NameServers, kept.Domain, kept.MTU, kept.RangeTo.String()}, []any{"SERVERS", "", []string{}, "", 0, "10.20.0.219"})
	check.Equal(t, "what was not", []any{kept.Subnet, kept.Gateway, kept.RangeFrom, kept.CreatedAt.Equal(row.CreatedAt)}, []any{row.Subnet, row.Gateway, row.RangeFrom, true})

	none := check.Must[*models.Network](t)(h.Change(t.Context(), row.ID, networks.Change{Gateway: new(""), RangeFrom: new(""), RangeTo: new("")}))
	check.True(t, "it gives out none, and has no gateway", !none.GivesOut() && !none.Gateway.IsValid())

	_, err := h.Change(t.Context(), row.ID, networks.Change{Name: new("lab"), Subnet: new("10.40.0.0/16")})
	check.Field(t, err, "name", "called Lab already")
	check.Field(t, err, "subnet", "overlaps Lab")
	_, err = h.Change(t.Context(), row.ID, networks.Change{Name: new("(Lab)")})
	check.Field(t, err, "name", "There is a network called Lab already, and their pages would have the same address.")
	_, err = h.Change(t.Context(), 404, networks.Change{})
	check.Code(t, err, apierr.CodeNotFound)
}

func TestADraftIsCheckedAndNotSaved(t *testing.T) {
	h := start(t)
	row := h.add(servers())
	got := check.Must[*models.Network](t)(h.Draft(t.Context(), row.ID, networks.Change{Name: new(" Office "), Subnet: new("10.20.0.7/23")}))
	check.Equal(t, "what it would be", []string{got.Name, got.Subnet.String(), got.Domain}, []string{"Office", "10.20.0.0/23", "example.net"})
	is := check.Must[*networks.Network](t)(h.One(t.Context(), row.ID))
	check.Equal(t, "what it is", []string{is.Name, is.Subnet.String()}, []string{"Servers", "10.20.0.0/24"})

	seed.Machine(t, h.db, "web01", seed.On("eno1", "", "10.20.0.21"))
	_, err := h.Draft(t.Context(), row.ID, networks.Change{Subnet: new("10.30.0.0/24")})
	check.Field(t, err, "subnet", "This would leave web01 off the network.")
	_, err = h.Draft(t.Context(), row.ID+1, networks.Change{})
	check.Code(t, err, apierr.CodeNotFound)
}

// A machine can have any address that is on no network here. Once there is one around it, two of
// them are nobody's.
func TestTheFirstAndTheLastAddressAreReserved(t *testing.T) {
	h := start(t)
	seed.Machine(t, h.db, "old01", seed.On("eno1", "02:00:00:00:00:01", "10.50.1.0"), seed.On("eno2", "02:00:00:00:00:02", ""))
	seed.Machine(t, h.db, "old02", seed.On("eno1", "02:00:00:00:00:03", "10.50.3.255"))
	wrong := func(subnet string) string {
		t.Helper()
		_, err := h.Add(t.Context(), networks.NewNetwork{Name: "Old", Subnet: subnet})
		return apierr.FieldsOf(err)["subnet"]
	}
	check.Equal(t, "with the first", wrong("10.50.1.0/24"),
		"old01 has 10.50.1.0, which would be the network address. Give it another one first, or write a larger network.")
	check.Equal(t, "with the last", wrong("10.50.3.0/24"),
		"old02 has 10.50.3.255, which would be the broadcast address. Give it another one first, or write a larger network.")

	row := h.add(networks.NewNetwork{Name: "Old", Subnet: "10.50.0.0/16"})
	check.Equal(t, "in the midst of a larger one", h.inUse(row.ID),
		[]string{"10.50.0.0 network", "10.50.1.0 machine old01", "10.50.3.255 machine old02", "10.50.255.255 broadcast"})
	_, err := h.Change(t.Context(), row.ID, networks.Change{Subnet: new("10.50.0.0/22")})
	check.Field(t, err, "subnet", "old02 has 10.50.3.255, which would be the broadcast address.")
	_, err = h.Change(t.Context(), row.ID, networks.Change{Subnet: new("10.50.1.0/24")})
	check.Field(t, err, "subnet", "This would leave old02 off the network.")

	// What was given out is forgotten.
	seed.Lease(t, h.db, row, "10.50.3.255", "9c:6b:00:1e:42:a7")
	kept := seed.Lease(t, h.db, row, "10.50.3.254", "9c:6b:00:1e:42:b1")
	check.OK(t, h.db.Where("name = ?", "old02").Delete(&models.Machine{}).Error)
	check.Must[*models.Network](t)(h.Change(t.Context(), row.ID, networks.Change{Subnet: new("10.50.0.0/22")}))
	check.Equal(t, "what was given out", h.leases(), []string{kept.Address.String()})
}

func TestANetworkIsAddedAsAWholeOrNotAtAll(t *testing.T) {
	h := start(t)
	seed.Machine(t, h.db, "web01", seed.On("eno1", "02:00:00:00:00:01", "10.20.0.21"))
	testsupport.FaultsIn(t, h.db).Each(t, func() error {
		_, err := h.Add(t.Context(), servers())
		return err
	})
	check.Equal(t, "how many there are", len(check.Must[[]networks.Network](t)(h.All(t.Context()))), 1)
}

func TestANetworkIsNotMovedFromUnderItsMachines(t *testing.T) {
	h := start(t)
	row := h.add(servers())
	for i := range 6 {
		seed.Machine(t, h.db, fmt.Sprintf("web%d", 6-i), seed.On("eno1", models.MAC(fmt.Sprintf("02:00:00:00:00:%02d", i)), fmt.Sprintf("10.20.0.%d", 26-i)))
	}
	seed.Machine(t, h.db, "db01", seed.On("eno1", "02:00:00:00:01:01", "10.20.0.130"), seed.On("eno2", "02:00:00:00:01:02", ""))
	seed.Machine(t, h.db, "elsewhere", seed.On("eno1", "02:00:00:00:01:03", "10.30.0.7"))
	taken := seed.Lease(t, h.db, row, "10.20.0.150", "02:00:00:00:02:01")
	seed.Lease(t, h.db, row, "10.20.0.120", "02:00:00:00:02:02")

	upper := networks.Change{Subnet: new("10.20.0.128/25"), Gateway: new("10.20.0.129")}
	_, err := h.Change(t.Context(), row.ID, upper)
	check.Field(t, err, "subnet", "web1, web2, web3 and 3 more")
	check.Equal(t, "what was given out", h.leases(), []string{"10.20.0.150", "10.20.0.120"})

	check.OK(t, h.db.Where("name LIKE ?", "web%").Delete(&models.Machine{}).Error)
	testsupport.FaultsIn(t, h.db).Each(t, func() error {
		_, err := h.Change(t.Context(), row.ID, upper)
		return err
	})
	check.Equal(t, "what was given out of what it still has", h.leases(), []string{taken.Address.String()})

	// All that is on it has a place on a larger one.
	check.OK(t, h.db.Create(&models.Lease{NetworkID: row.ID, Address: seed.IP("10.20.0.151"), State: models.LeaseAside, ExpiresAt: db.Now()}).Error)
	larger := check.Must[*models.Network](t)(h.Change(t.Context(), row.ID, networks.Change{Subnet: new("10.20.0.0/16")}))
	check.Equal(t, "its addresses", larger.Subnet.String(), "10.20.0.0/16")
	check.Equal(t, "what was given out", len(h.leases()), 2)
}

func TestManyLeasesAreForgottenAtOnce(t *testing.T) {
	h := start(t)
	row := h.add(networks.NewNetwork{Name: "Office", Subnet: "10.30.0.0/16"})
	leases := make([]models.Lease, 1200)
	for i := range leases {
		leases[i] = models.Lease{
			NetworkID: row.ID, Address: seed.IP(fmt.Sprintf("10.30.%d.%d", i/250, 1+i%250)), State: models.LeaseTaken, ExpiresAt: db.Now(),
			MAC: models.MAC(fmt.Sprintf("02:00:00:00:%02x:%02x", i/256, i%256)),
		}
	}
	check.OK(t, h.db.CreateInBatches(leases, 200).Error)
	check.Must[*models.Network](t)(h.Change(t.Context(), row.ID, networks.Change{Subnet: new("10.30.4.0/24")}))
	check.Equal(t, "what is left", len(h.leases()), 200)
}

func TestANetworkWithMachinesOnItIsNotDeleted(t *testing.T) {
	h := start(t)
	row := h.add(servers())
	h.add(networks.NewNetwork{Name: "Lab", Subnet: "10.40.0.0/24"})
	web := seed.Machine(t, h.db, "web01", seed.On("eno1", "02:00:00:00:00:01", "10.20.0.21"), seed.On("eno2", "02:00:00:00:00:02", "10.20.0.22"))
	seed.Lease(t, h.db, row, "10.20.0.150", "02:00:00:00:00:03")

	err := h.Delete(t.Context(), row.ID)
	check.Code(t, err, apierr.CodeInUse)
	check.Contains(t, err.Error(), "Servers still has web01 on it.")

	check.OK(t, h.db.Delete(web).Error)
	testsupport.FaultsIn(t, h.db).Each(t, func() error { return h.Delete(t.Context(), row.ID) })
	check.Equal(t, "what was given out on it", h.leases(), []string{})
	check.Equal(t, "what is left", len(check.Must[[]networks.Network](t)(h.All(t.Context()))), 1)
	check.Code(t, h.Delete(t.Context(), row.ID), apierr.CodeNotFound)
}

func TestWhoHasWhichAddress(t *testing.T) {
	h := start(t)
	row := h.add(servers())
	lab := h.add(networks.NewNetwork{Name: "Lab", Subnet: "10.4.0.0/24", Gateway: "10.4.0.1"})
	seed.Machine(t, h.db, "web01", seed.On("eno1", "02:00:00:00:00:01", "10.20.0.21"))
	seed.Machine(t, h.db, "asks", seed.On("eno1", "02:00:00:00:00:02", ""), seed.On("eno2", "", ""))
	seed.Machine(t, h.db, "router", seed.On("eno1", "02:00:00:00:00:03", "10.4.0.1"))
	seed.Lease(t, h.db, row, "10.20.0.150", "02:00:00:00:00:02")
	stranger := seed.Lease(t, h.db, row, "10.20.0.151", "9c:6b:00:1e:42:a7", func(l *models.Lease) { l.Hostname, l.State = "printer", models.LeaseOffered })
	aside := seed.Lease(t, h.db, row, "10.20.0.158", "", func(l *models.Lease) { l.State = models.LeaseAside })
	seed.Lease(t, h.db, row, "10.20.0.21", "02:00:00:00:00:01")
	seed.Lease(t, h.db, row, "10.20.0.160", "9c:6b:00:1e:42:b1", func(l *models.Lease) { l.ExpiresAt = db.Now().Add(-time.Minute) })

	check.Equal(t, "on one", h.inUse(row.ID), []string{
		"10.20.0.0 network", "10.20.0.1 gateway", "10.20.0.5 server", "10.20.0.21 machine web01",
		"10.20.0.53 name_server", "10.20.0.54 name_server",
		"10.20.0.150 lease asks", "10.20.0.151 lease", "10.20.0.158 aside", "10.20.0.255 broadcast",
	})
	check.Equal(t, "on the other, where the gateway is a machine", h.inUse(lab.ID), []string{"10.4.0.0 network", "10.4.0.1 machine router", "10.4.0.255 broadcast"})

	one := check.Must[*networks.Network](t)(h.One(t.Context(), row.ID)).Addresses
	check.Equal(t, "the MAC of a machine", one[3].MAC, models.MAC("02:00:00:00:00:01"))
	given := one[7]
	check.Equal(t, "what is known of a stranger",
		[]any{given.LeaseID, given.MAC, given.Hostname, given.Until.Equal(stranger.ExpiresAt)}, []any{stranger.ID, stranger.MAC, "printer", true})
	check.Equal(t, "and of what is set aside", []any{one[8].LeaseID, one[8].MAC, one[8].Until.Equal(aside.ExpiresAt)}, []any{aside.ID, models.MAC(""), true})

	all := check.Must[[]networks.Network](t)(h.All(t.Context()))
	check.Equal(t, "all of them, by their addresses", []string{all[0].Name, all[1].Name}, []string{"Lab", "Servers"})
	for i := range one {
		one[i].Machine = nil
		one[i].Until, all[1].Addresses[i].Until = nil, nil
	}
	check.Equal(t, "the list says the same, without how the machines are doing", all[1].Addresses, one)
	_, err := h.One(t.Context(), 404)
	check.Code(t, err, apierr.CodeNotFound)
}

func TestTheListTakesNoMoreQueriesForManyThanForOne(t *testing.T) {
	h := start(t)
	asked := 0
	count := func(*gorm.DB) { asked++ }
	check.OK(t, h.db.Callback().Query().Before("*").Register("test:count", count))
	check.OK(t, h.db.Callback().Row().Before("*").Register("test:count", count))
	list := func() int {
		asked = 0
		check.Must[[]networks.Network](t)(h.All(t.Context()))
		return asked
	}
	h.add(servers())
	one := list()
	for i := range 5 {
		row := h.add(networks.NewNetwork{Name: fmt.Sprint(i), Subnet: fmt.Sprintf("10.30.%d.0/24", i)})
		seed.Lease(t, h.db, row, fmt.Sprintf("10.30.%d.9", i), "9c:6b:00:1e:42:a7")
	}
	check.Equal(t, "queries", []int{one, list()}, []int{3, 3})
}

func TestTheNextFreeAddresses(t *testing.T) {
	h := start(t)
	want := networks.NewNetwork{Name: "small", Subnet: "10.20.0.0/28", Gateway: "10.20.0.1", RangeFrom: "10.20.0.3", RangeTo: "10.20.0.12"}
	row := h.add(want)
	next := func(n int) string {
		t.Helper()
		return short(check.Must[[]netip.Addr](t)(h.Free(t.Context(), row.ID, networks.Near{}, n)))
	}
	check.Equal(t, "beside the gateway, and around the range", next(1), ".2")
	check.Equal(t, "and no more", next(0), "")
	seed.Machine(t, h.db, "web01", seed.On("eno1", "02:00:00:00:00:01", "10.20.0.2"))
	seed.Lease(t, h.db, row, "10.20.0.14", "9c:6b:00:1e:42:a7")
	check.Equal(t, "beside what is in use", next(1), ".13")
	seed.Lease(t, h.db, row, "10.20.0.3", "9c:6b:00:1e:42:b1")
	seed.Lease(t, h.db, row, "10.20.0.4", "9c:6b:00:1e:42:b2", func(l *models.Lease) { l.ExpiresAt = db.Now().Add(-time.Minute) })
	seed.Lease(t, h.db, row, "10.20.0.6", "", func(l *models.Lease) { l.State = models.LeaseAside })
	check.Equal(t, "out of the range once nothing else is left, but not this server", next(4), ".13 .4 .7 .8")
	check.Equal(t, "all there are", next(256), ".13 .4 .7 .8 .9 .10 .11 .12")

	_, err := h.Free(t.Context(), 404, networks.Near{}, 1)
	check.Code(t, err, apierr.CodeNotFound)
}

// short is addresses of 10.20.0.0/24 by their last number.
func short(all []netip.Addr) string {
	return strings.Trim(strings.ReplaceAll(fmt.Sprint(all), "10.20.0", ""), "[]")
}

// A rack is mostly numbered one after another, and a gap further down is one for a reason.
func TestAFreeAddressIsNearToOthers(t *testing.T) {
	h := start(t)
	row := h.add(networks.NewNetwork{Name: "Servers", Subnet: "10.20.0.0/28", Gateway: "10.20.0.1", RangeFrom: "10.20.0.11", RangeTo: "10.20.0.12"})
	h.add(networks.NewNetwork{Name: "Storage", Subnet: "10.20.8.0/24"})
	web, storage, empty := seed.Group(t, h.db, "Web servers"), seed.Group(t, h.db, "Storage"), seed.Group(t, h.db, "Databases")
	in := func(group *models.Group) func(*models.Machine) {
		return func(m *models.Machine) { m.GroupID = &group.ID }
	}
	seed.Machine(t, h.db, "web01", in(web), seed.On("eno1", "02:00:00:00:00:01", "10.20.0.3"), seed.On("eno2", "02:00:00:00:00:02", "10.20.8.40"))
	seed.Machine(t, h.db, "web02", in(web), seed.On("eno1", "02:00:00:00:00:03", "10.20.0.8"))
	seed.Machine(t, h.db, "ceph01", in(storage), seed.On("eno1", "02:00:00:00:00:04", "10.20.8.20"))
	seed.Machine(t, h.db, "bench01", seed.On("eno1", "02:00:00:00:00:05", "10.20.0.9"))

	for _, c := range []struct {
		what string
		near networks.Near
		want string
	}{
		{"near to nobody", networks.Near{}, ".2 .4 .6 .7 .10 .13 .14 .11 .12"},
		{"after the last of a group", networks.Near{GroupID: web.ID}, ".10 .13 .14 .2 .4 .6 .7 .11 .12"},
		{"a group that has none here", networks.Near{GroupID: storage.ID}, ".2 .4 .6 .7 .10 .13 .14 .11 .12"},
		{"a group that nobody is in", networks.Near{GroupID: empty.ID}, ".2 .4 .6 .7 .10 .13 .14 .11 .12"},
		{"after another one", networks.Near{After: netip.MustParseAddr("10.20.0.3")}, ".4 .6 .7 .10 .13 .14 .2 .11 .12"},
		{"after one that is given out", networks.Near{After: netip.MustParseAddr("10.20.0.11")}, ".13 .14 .2 .4 .6 .7 .10 .11 .12"},
		{"after the last there is", networks.Near{After: netip.MustParseAddr("10.20.0.14")}, ".2 .4 .6 .7 .10 .13 .14 .11 .12"},
	} {
		check.Equal(t, c.what, short(check.Must[[]netip.Addr](t)(h.Free(t.Context(), row.ID, c.near, 99))), c.want)
	}
}

func TestHowManyAddressesThereAreToGiveOut(t *testing.T) {
	h := start(t)
	given := func() [2]int {
		t.Helper()
		used, of, err := h.GivenOut(t.Context())
		check.OK(t, err)
		return [2]int{used, of}
	}
	h.add(networks.NewNetwork{Name: "lab", Subnet: "10.30.0.0/24"})
	check.Equal(t, "where none are", given(), [2]int{0, 0})
	small := h.add(networks.NewNetwork{Name: "small", Subnet: "10.20.0.0/28", RangeFrom: "10.20.0.3", RangeTo: "10.20.0.12"})
	large := h.add(networks.NewNetwork{Name: "large", Subnet: "10.40.0.0/16", RangeFrom: "10.40.0.250", RangeTo: "10.40.2.1"})
	check.Equal(t, "of all networks, one of which is this server's", given(), [2]int{1, 10 + 264})

	seed.Machine(t, h.db, "web01", seed.On("eno1", "02:00:00:00:00:01", "10.20.0.2"))
	seed.Machine(t, h.db, "web02", seed.On("eno1", "02:00:00:00:00:02", "10.20.0.12"))
	seed.Lease(t, h.db, small, "10.20.0.14", "9c:6b:00:1e:42:a7")
	seed.Lease(t, h.db, large, "10.40.1.1", "9c:6b:00:1e:42:b1")
	check.Equal(t, "with a machine and a lease among them", given(), [2]int{3, 274})

	testsupport.FaultsIn(t, h.db).Each(t, func() error {
		_, _, err := h.GivenOut(t.Context())
		return err
	})
}

func TestWhoeverGivesOutAddressesSeesWhatIsInUse(t *testing.T) {
	h := start(t)
	row := h.add(servers())
	h.add(networks.NewNetwork{Name: "Lab", Subnet: "10.40.0.0/24"})
	web01 := seed.Machine(t, h.db, "web01", seed.On("eno1", "02:00:00:00:00:01", "10.20.0.2"), seed.On("eno2", "02:00:00:00:00:02", "10.30.0.2"))
	book := check.Must[*networks.Book](t)(h.Read(h.db.WithContext(t.Context())))

	on := func(address string) *models.Network { return book.Holding(netip.MustParseAddr(address)) }
	check.Equal(t, "the network of an address", on("10.20.0.200").ID, row.ID)
	check.True(t, "also of one that nobody can have", on("10.20.0.0") != nil && on("10.20.0.255") != nil)
	check.True(t, "none has this one", on("10.21.0.1") == nil && on("2001:db8::1") == nil && book.Holding(netip.Addr{}) == nil)
	check.Equal(t, "where it would be no machine's", networks.Misplaced(row.Subnet, netip.MustParseAddr("10.20.0.255")),
		"On 10.20.0.0/24 this can be an address from 10.20.0.1 to 10.20.0.254.")
	check.Equal(t, "and where it would", networks.Misplaced(row.Subnet, netip.MustParseAddr("10.20.0.254")), "")

	kinds := map[string]networks.Kind{}
	for _, address := range []string{"10.20.0.0", "10.20.0.1", "10.20.0.2", "10.20.0.3", "10.20.0.5", "10.20.0.255", "10.30.0.2"} {
		at, _ := book.At(netip.MustParseAddr(address))
		kinds[address] = at.Kind
	}
	check.Equal(t, "what each is in use for, on no network as well", kinds, map[string]networks.Kind{
		"10.20.0.0": networks.Itself, "10.20.0.1": networks.Gateway, "10.20.0.2": networks.Machine, "10.20.0.3": "", "10.20.0.5": networks.Server,
		"10.20.0.255": networks.Broadcast, "10.30.0.2": networks.Machine,
	})
	at, _ := book.At(netip.MustParseAddr("10.20.0.2"))
	check.Equal(t, "whose it is", at.MachineID, web01.ID)

	for _, want := range []string{".3", ".4", ".6"} {
		next := book.Free(row, networks.Near{}, 1)
		check.Equal(t, "the next one", short(next), want)
		book.Take(next[0])
	}
}

// A machine could otherwise be given the address that all others ask for names.
func TestTheAddressOfANameServerIsNotFree(t *testing.T) {
	h := start(t)
	row := h.add(networks.NewNetwork{Name: "Servers", Subnet: "10.20.0.0/28", Gateway: "10.20.0.1", NameServers: []string{"10.20.0.2", "10.20.0.5", "2001:db8::53"}})
	h.add(networks.NewNetwork{Name: "Lab", Subnet: "10.40.0.0/24", NameServers: []string{"10.20.0.3", "10.20.0.1", "10.20.0.6"}})
	dns := seed.Machine(t, h.db, "dns", seed.On("eno1", "02:00:00:00:00:01", "10.20.0.6"))
	check.Equal(t, "the next free ones", short(check.Must[[]netip.Addr](t)(h.Free(t.Context(), row.ID, networks.Near{}, 3))), ".4 .7 .8")

	kinds := map[string]networks.Kind{}
	for _, one := range check.Must[*networks.Network](t)(h.One(t.Context(), row.ID)).Addresses {
		kinds[strings.TrimPrefix(one.Address.String(), "10.20.0")] = one.Kind
		if one.Kind == networks.Machine {
			check.Equal(t, "whose it is", one.MachineID, dns.ID)
		}
	}
	check.Equal(t, "what each is, by what says most of it", kinds, map[string]networks.Kind{
		".0": networks.Itself, ".1": networks.Gateway, ".2": networks.NameServer, ".3": networks.NameServer, ".5": networks.Server,
		".6": networks.Machine, ".15": networks.Broadcast,
	})
}

func TestAnAddressThatWasSetAsideCanBePutBack(t *testing.T) {
	h := start(t)
	row := h.add(servers())
	lab := h.add(networks.NewNetwork{Name: "Lab", Subnet: "10.40.0.0/24"})
	taken := seed.Lease(t, h.db, row, "10.20.0.150", "9c:6b:00:1e:42:a7")
	aside := seed.Lease(t, h.db, row, "10.20.0.158", "", func(l *models.Lease) { l.State = models.LeaseAside })

	check.Code(t, h.PutBack(t.Context(), row.ID, taken.ID), apierr.CodeNotFound)
	check.Code(t, h.PutBack(t.Context(), lab.ID, aside.ID), apierr.CodeNotFound)
	check.Code(t, h.PutBack(t.Context(), 404, aside.ID), apierr.CodeNotFound)
	testsupport.FaultsIn(t, h.db).Each(t, func() error { return h.PutBack(t.Context(), row.ID, aside.ID) })
	check.Code(t, h.PutBack(t.Context(), row.ID, aside.ID), apierr.CodeNotFound)
	check.Equal(t, "what is left", h.leases(), []string{"10.20.0.150"})
	line, _ := h.logged()
	check.Contains(t, line, "network=Servers address=10.20.0.158")
}

func TestOfSeveralThatOverlapOnlyOneIsAdded(t *testing.T) {
	h := start(t)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			_, err := h.Add(t.Context(), networks.NewNetwork{Name: fmt.Sprint(i), Subnet: fmt.Sprintf("10.0.0.0/%d", 10+i)})
			if err != nil && apierr.FieldsOf(err)["subnet"] == "" {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check.Equal(t, "how many there are", len(check.Must[[]networks.Network](t)(h.All(t.Context()))), 1)
}

// Somebody gives a machine an address on it, and is not done yet when it is to go.
func TestANetworkStaysForAMachineThatIsJustComing(t *testing.T) {
	h := start(t)
	for i, goes := range []func(id uint64) error{
		func(id uint64) error { return h.Delete(t.Context(), id) },
		func(id uint64) error {
			_, err := h.Change(t.Context(), id, networks.Change{Subnet: new("10.99.0.0/24")})
			return err
		},
	} {
		name, network := fmt.Sprint("web0", i), seed.Network(t, h.db, fmt.Sprint("Network ", i), fmt.Sprintf("10.3%d.0.0/24", i))
		said := make(chan error, 1)
		check.OK(t, h.db.Transaction(func(tx *gorm.DB) error {
			check.OK(t, db.Alone(tx, "machines"))
			seed.Machine(t, tx, name, seed.On("eno1", models.MAC(fmt.Sprint("52:54:00:00:00:0", i)), fmt.Sprintf("10.3%d.0.9", i)))
			go func() { said <- goes(network.ID) }()
			time.Sleep(50 * time.Millisecond) // which is enough for whoever does not wait
			return nil
		}))
		err := <-said
		check.True(t, "it stays", err != nil)
		check.Contains(t, fmt.Sprint(err), name)
	}
}

func TestAFaultOfTheDatabaseIsSaid(t *testing.T) {
	h := start(t)
	faults := testsupport.FaultsIn(t, h.db)
	var row *models.Network
	faults.Each(t, func() (err error) {
		row, err = h.Add(t.Context(), servers())
		return err
	})
	for _, read := range []func() error{
		func() error { _, err := h.All(t.Context()); return err },
		func() error { _, err := h.One(t.Context(), row.ID); return err },
		func() error { _, err := h.Free(t.Context(), row.ID, networks.Near{}, 1); return err },
	} {
		faults.Each(t, read)
	}
}
