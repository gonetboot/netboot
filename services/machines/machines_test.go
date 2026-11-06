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

package machines_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/machines"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	change = machines.Change
	card   = machines.Card
	texts  = map[string]string
)

// here is the service with a network, a group whose machines install Debian, and something else
// to boot: Memtest, which installs nothing, and a rescue system that is not finished.
type here struct {
	*machines.Service

	t       *testing.T
	db      *gorm.DB
	log     *logbook.Book
	servers *models.Network
	web     *models.Group
	debian  *models.BootEntry
	memtest *models.BootEntry
	rescue  *models.BootEntry
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))
	doing := states.New(gdb)
	own := func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("10.20.0.5")} }
	answers := seed.Template(t, gdb, "debian-preseed")
	h := &here{
		Service: machines.New(gdb, log, doing, networks.New(gdb, log, doing, own), plan.New(gdb)), t: t, db: gdb, log: book,
		servers: seed.Network(t, gdb, "Servers", "10.20.0.0/24", func(n *models.Network) {
			n.Gateway, n.RangeFrom, n.RangeTo = seed.IP("10.20.0.1"), seed.IP("10.20.0.150"), seed.IP("10.20.0.199")
			n.MTU, n.Domain, n.NameServers = 1500, "example.net", []string{"10.20.0.53"}
		}),
		debian: seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) {
			e.Icon, e.TemplateID, e.Variables = "debian", &answers.ID, texts{"disk": "/dev/sda", "locale": "en_US.UTF-8"}
		}),
		memtest: seed.Entry(t, gdb, "Memtest86+ 7"),
		rescue:  seed.Entry(t, gdb, "Rescue shell", func(e *models.BootEntry) { e.Kernel = "" }),
	}
	h.web = seed.Group(t, gdb, "Web servers", func(g *models.Group) { g.BootEntryID = &h.debian.ID })
	return h
}

// as is somebody who does something.
func (h *here) as(name string) context.Context {
	return actor.With(h.t.Context(), actor.Actor{User: name})
}

func (h *here) added(name string, more change) *machines.One {
	h.t.Helper()
	more.Name = &name
	return h.got(check.Must[*models.Machine](h.t)(h.Add(h.as("alice"), more)).ID)
}

func (h *here) got(id uint64) *machines.One {
	h.t.Helper()
	return check.Must[*machines.One](h.t)(h.Get(h.t.Context(), id))
}

func (h *here) changed(id uint64, to change) *machines.One {
	h.t.Helper()
	return check.Must[*machines.One](h.t)(h.Change(h.as("ben"), id, to))
}

// wrong is what is said of a machine that somebody wants to add.
func (h *here) wrong(name string, more change) map[string]string {
	h.t.Helper()
	more.Name = &name
	_, err := h.Add(h.t.Context(), more)
	return apierr.FieldsOf(err)
}

// are is how the machines are doing.
func (h *here) are() map[string]states.State {
	h.t.Helper()
	all := map[string]states.State{}
	for _, m := range check.Must[*states.Fleet](h.t)(states.New(h.db).All(h.t.Context())).Machines {
		all[m.Name] = m.State
	}
	return all
}

// history is what is written down about a machine, in words.
func (h *here) history(id uint64) []string {
	h.t.Helper()
	var all []models.Event
	check.OK(h.t, h.db.Where("machine_id = ?", id).Order("id").Find(&all).Error)
	words := make([]string, len(all))
	for i, event := range all {
		words[i] = strings.Join(strings.Fields(string(event.Kind)+" "+event.System+" "+event.Person), " ")
	}
	return words
}

// logged is the last line of the log.
func (h *here) logged() string {
	h.t.Helper()
	all, _ := h.log.Lines(logbook.Look{Limit: 1})
	return all[0].Message + ": " + all[0].Details
}

func one(want card) *[]card { return &[]card{want} }

func to(id uint64) **uint64 { return new(&id) }

func TestANewMachineBootsWhatThereIsForIt(t *testing.T) {
	h := start(t)
	off := seed.Group(t, h.db, "Databases", func(g *models.Group) { g.BootEntryID, g.Paused = &h.debian.ID, true })
	for _, c := range []struct {
		name  string
		want  change
		is    states.State
		after []string
	}{
		{"web01", change{GroupID: to(h.web.ID)}, states.Ready, []string{"added alice", "to_install Debian 13 alice"}},
		{"bench01", change{BootEntryID: to(h.memtest.ID)}, states.Ready, []string{"added alice", "to_start Memtest86+ 7 alice"}},
		{"bench02", change{GroupID: to(h.web.ID), BootEntryID: to(h.memtest.ID)}, states.Ready, []string{"added alice", "to_start Memtest86+ 7 alice"}},
		{"spare01", change{}, states.Nothing, []string{"added alice"}},
		{"rescue01", change{BootEntryID: to(h.rescue.ID)}, states.CannotBoot, []string{"added alice", "to_start Rescue shell alice"}},
		{"db01", change{GroupID: to(off.ID)}, states.OwnDisk, []string{"added alice"}}, // and not when that is on again
	} {
		m := h.added(c.name, c.want)
		check.Equal(t, "how "+c.name+" is doing", m.State, c.is)
		check.Equal(t, "what happened to "+c.name, h.history(m.ID), c.after)
	}
	check.OK(t, h.db.Model(off).Update("paused", false).Error)
	check.Equal(t, "once network boot is on for its group", h.are()["db01"], states.OwnDisk)
}

func TestAMachineIsKeptAsItWasMeant(t *testing.T) {
	h := start(t)
	web := h.added(" web01 ", change{
		Comment: new(" Rack A,\r\nunit 21 "), Stage: new(models.StageStaging), Hostname: new(" www.example.org "), GroupID: to(h.web.ID),
		Cmdline: new(" console=ttyS0,115200 \\\n quiet "), Variables: &texts{"disk": "nvme0n1", "timezone": " Etc/UTC "},
		Cards: &[]card{
			{
				Name: " eno1 ", MAC: "5254.004a.100B", Address: " 10.20.0.21 ", Fixed: true, Gateway: "10.20.0.254", MTU: 9000, VLAN: 20,
				DNSName: "web01-front.example.org", IPv6Address: "2001:DB8::21", IPv6Gateway: "fe80::1", Primary: true,
			},
			{Name: "eno2", MAC: "52-54-00-4A-10-0C", Address: "192.0.2.21"},
		},
	})
	row := web.Plan.Machine
	check.Equal(t, "what is kept", []any{row.Name, row.Comment, row.Stage, row.Hostname, row.Cmdline, row.Variables},
		[]any{"web01", "Rack A,\nunit 21", models.StageStaging, "www.example.org", "console=ttyS0,115200 quiet", texts{"disk": "/dev/nvme0n1", "timezone": "Etc/UTC"}})
	for i := range row.Interfaces {
		row.Interfaces[i].ID = 0
	}
	check.Equal(t, "its interfaces", row.Interfaces, []models.Interface{
		{
			MachineID: web.ID, Name: "eno1", MAC: "52:54:00:4a:10:0b", Address: seed.IP("10.20.0.21"), Fixed: true, Gateway: seed.IP("10.20.0.254"),
			MTU: 9000, VLAN: 20, DNSName: "web01-front.example.org", IPv6Address: seed.IP("2001:db8::21"), IPv6Prefix: 64, IPv6Gateway: seed.IP("fe80::1"),
			Primary: true,
		},
		{MachineID: web.ID, Name: "eno2", MAC: "52:54:00:4a:10:0c", Address: seed.IP("192.0.2.21")},
	})
	check.Equal(t, "what is written down of it", h.logged(), "machines were added: machines=web01")

	// What nobody speaks of stays.
	before := row.CreatedAt.Add(-time.Hour)
	check.OK(t, h.db.Model(&models.Machine{}).Where("id = ?", web.ID).UpdateColumn("updated_at", before).Error)
	got := h.changed(web.ID, change{Comment: new("")}).Plan.Machine
	check.Equal(t, "what is another now", got.Comment, "")
	check.Equal(t, "what stayed", []any{got.Name, got.Stage, got.Hostname, *got.GroupID, got.Cmdline, got.Variables, len(got.Interfaces)},
		[]any{row.Name, row.Stage, row.Hostname, h.web.ID, row.Cmdline, row.Variables, 2})
	check.True(t, "it says when it was changed, and when it was made", got.UpdatedAt.After(before) && got.CreatedAt.Equal(row.CreatedAt))
	check.Equal(t, "what is written down of it", h.logged(), "a machine was changed: machine=web01")

	// But for the interfaces, which are said all of them together.
	got = h.changed(web.ID, change{
		Hostname: new(""), GroupID: new((*uint64)(nil)), BootEntryID: to(h.memtest.ID), Stage: new(models.StageRetired),
		Cards: one(card{Name: "eno2", MAC: "52:54:00:4a:10:0c"}),
	}).Plan.Machine
	check.True(t, "it is in no group, and boots something of its own", got.Group == nil && got.BootEntry.Name == "Memtest86+ 7")
	check.Equal(t, "and has one interface", []any{len(got.Interfaces), got.Interfaces[0].MAC, got.Interfaces[0].Primary, got.Interfaces[0].Address.IsValid()},
		[]any{1, models.MAC("52:54:00:4a:10:0c"), true, false})
}

func TestAMachineNeedsNoMoreThanAName(t *testing.T) {
	h := start(t)
	for _, name := range []string{"web01", "web02"} { // each with an interface that is not there yet
		row := h.added(name, change{}).Plan.Machine
		check.Equal(t, "what it is there for", row.Stage, models.StageProduction)
		check.Equal(t, "its interface", []any{row.Interfaces[0].Name, row.Interfaces[0].MAC, row.Interfaces[0].Primary}, []any{"eth0", models.MAC(""), true})
		check.True(t, "nobody can guess its token", len(row.Token) > 20)
	}
	check.Equal(t, "how many there are", len(h.are()), 2)
}

func TestWhatIsWrongWithAMachineIsSaidAllAtOnce(t *testing.T) {
	h := start(t)
	wrong := h.wrong(" ", change{
		Comment: new("a\x00b"), Stage: new(models.Stage("spare")), Hostname: new("web_01"), GroupID: to(404), BootEntryID: to(404),
		Cmdline: new(strings.Repeat("a", 2049)), Variables: &texts{"firmware": "legacy"},
		Cards: &[]card{
			{MAC: "52:54:00:4a:10", Address: "10.20.0", Gateway: "gateway", MTU: 67, VLAN: 4095, DNSName: "web 01", IPv6Address: "10.20.0.1", IPv6Gateway: "x", Primary: true},
			{Name: strings.Repeat("e", 65), MAC: "nonsense", Address: "2001:db8::1", Fixed: true, IPv6Gateway: "fe80::1", VLAN: -1, MTU: 65536, Primary: true},
			{Name: "eno\x001", MAC: "52:54:00:4a:10:0b:0c:0d:0e", Address: "127.0.0.1", IPv6Address: "2001:db8::21", IPv6Prefix: 129},
			{Name: "eno4", Fixed: true, Gateway: "10.20.0.1", IPv6Address: "fe80::1"},
			{Name: "eno5", Address: "10.21.0.7", Fixed: true},
			{Name: "eno6", Address: "10.20.0.255", Gateway: "10.20.1.1"},
		},
	})
	for field, why := range map[string]string{
		"name": "It needs a name.", "comment": "cannot be seen", "stage": "A stage is one of", "hostname": "letters, digits and hyphens",
		"group_id": "This group is not here.", "boot_entry_id": "This boot entry is not here.", "cmdline": "2048 characters",
		"variables": "firmware is uefi or bios.",

		"interfaces.0.name": "It needs a name", "interfaces.0.mac": "A MAC has six parts, and this has five.",
		"interfaces.0.address": "four numbers up to 255", "interfaces.0.gateway": "four numbers up to 255",
		"interfaces.0.mtu": "from 68 to 65535", "interfaces.0.vlan": "from 1 to 4094", "interfaces.0.dns_name": "a name in DNS",
		"interfaces.0.ipv6_address": "2001:db8::21", "interfaces.0.ipv6_gateway": "2001:db8::21",

		"interfaces.1.name": "64 characters", "interfaces.1.mac": "six pairs", "interfaces.1.address": "four numbers up to 255",
		"interfaces.1.ipv6_gateway": "no IPv6 address that this goes with", "interfaces.1.vlan": "from 1 to 4094",
		"interfaces.1.mtu": "from 68 to 65535", "interfaces.1.primary": "Only one of them",

		"interfaces.2.name": "cannot be seen", "interfaces.2.mac": "six pairs", "interfaces.2.address": "No machine can have this address.",
		"interfaces.2.ipv6_prefix": "from 1 to 128",

		"interfaces.3.address": "has to be said", "interfaces.3.ipv6_address": "2001:db8::21",
		"interfaces.4.address": "Add the network first.",
		"interfaces.5.address": "This is the broadcast address of Servers.", "interfaces.5.gateway": "from 10.20.0.1 to 10.20.0.254",
	} {
		if !strings.Contains(wrong[field], why) {
			t.Errorf("%s should say %q, and says %q", field, why, wrong[field])
		}
		delete(wrong, field)
	}
	check.Equal(t, "nothing else", wrong, texts{})
	check.Equal(t, "and nothing was kept", h.are(), map[string]states.State{})
}

func TestOneOfTheInterfacesIsThePrimaryOne(t *testing.T) {
	h := start(t)
	two := func(first, second bool) change {
		return change{Cards: &[]card{{Name: "eno1", Primary: first}, {Name: "eno2", Primary: second}}}
	}
	check.Contains(t, h.wrong("web01", two(false, false))["interfaces"], "Say which of them is the primary one")
	check.Equal(t, "with two of them", h.wrong("web01", two(true, true)), texts{"interfaces.1.primary": "Only one of them can be the primary one."})
	web := h.added("web01", two(false, true))
	check.Equal(t, "which one it is", web.Plan.Primary().Name, "eno2")
	_, err := h.Change(t.Context(), web.ID, change{Cards: &[]card{}})
	check.Field(t, err, "interfaces", "A machine has one at least.")
	check.Equal(t, "a new one without any", h.wrong("web02", change{Cards: &[]card{}}), texts{"interfaces": "A machine has one at least."})
	_, err = h.Change(t.Context(), web.ID, change{Cards: one(card{})})
	check.Field(t, err, "interfaces.0.name", "It needs a name")
	check.Equal(t, "it is the only one where there is one", h.changed(web.ID, change{Cards: one(card{Name: "eno1"})}).Plan.Primary().Name, "eno1")
}

func TestNoTwoMachinesHaveTheSame(t *testing.T) {
	h := start(t)
	web := h.added("Web Server 01", change{
		GroupID: to(h.web.ID), Cards: one(card{Name: "eno1", MAC: "52:54:00:4a:10:0b", Address: "10.20.0.21", IPv6Address: "2001:db8::21"}),
	})
	h.added("web02", change{Hostname: new("Front.example.net"), Cards: one(card{Address: "10.20.0.22", MAC: "52:54:00:4a:10:0c"})})
	seed.Lease(t, h.db, h.servers, "10.20.0.160", "9c:6b:00:1e:42:a7")
	full := seed.Network(t, h.db, "Uplink", "10.30.0.0/30", func(n *models.Network) { n.Gateway = seed.IP("10.30.0.1") })
	seed.Machine(t, h.db, "router", seed.On("eno1", "02:00:00:00:00:01", "10.30.0.2"))

	for _, c := range []struct {
		name  string
		want  change
		wrong texts
	}{
		{"WEB SERVER 01", change{}, texts{"name": "Web Server 01 is already a machine, in Web servers."}},
		{"Web02", change{}, texts{"name": "web02 is already a machine."}},
		{"web-server-01", change{Hostname: new("web01")}, texts{
			"name": "Web Server 01 is already a machine, in Web servers, and their pages would have the same address.",
		}},
		{"web_server_01", change{}, texts{
			"name": "Web Server 01 calls itself web-server-01 already. This one needs another name, or a hostname of its own.",
		}},
		{"web03", change{Hostname: new("WEB-server-01")}, texts{"hostname": "Web Server 01 has this one."}},
		{"front.example.net", change{}, texts{
			"name": "web02 calls itself front.example.net already. This one needs another name, or a hostname of its own.",
		}},
		{"日本語", change{}, texts{"name": "No hostname can be made of this. It takes letters from a to z or digits, or a hostname of its own."}},
		{strings.Repeat("a.", 127) + "b", change{}, texts{"name": "No hostname can be made of this. It takes letters from a to z or digits, or a hostname of its own."}},
		{"web03", change{Cards: one(card{MAC: "5254.004A.100B"})}, texts{"interfaces.0.mac": "Web Server 01 has this one."}},
		{"web03", change{Cards: one(card{Address: "10.20.0.21"})}, texts{"interfaces.0.address": "Web Server 01 has this one. The next free one is 10.20.0.23."}},
		{"web03", change{Cards: one(card{Address: "10.20.0.0"})}, texts{"interfaces.0.address": "This is the network address of Servers. The next free one is 10.20.0.2."}},
		{"web03", change{Cards: one(card{Address: "10.20.0.1"})}, texts{"interfaces.0.address": "This is the gateway of Servers. The next free one is 10.20.0.2."}},
		{"web03", change{Cards: one(card{Address: "10.20.0.5"})}, texts{"interfaces.0.address": "Netboot itself has this one. The next free one is 10.20.0.6."}},
		{"web03", change{Cards: one(card{Address: "10.30.0.2"})}, texts{"interfaces.0.address": "router has this one."}},
		{"web03", change{Cards: one(card{IPv6Address: "2001:db8::21"})}, texts{"interfaces.0.ipv6_address": "Web Server 01 has this one."}},
		{"web03", change{Cards: &[]card{
			{Name: "eno1", MAC: "52:54:00:4a:10:0d", Address: "10.20.0.23", IPv6Address: "2001:db8::23", Primary: true},
			{Name: "eno1", MAC: "52:54:00:4a:10:0d", Address: "10.20.0.23", IPv6Address: "2001:db8:0::23"},
		}}, texts{
			"interfaces.1.name": "Another interface of this machine is called eno1.", "interfaces.1.mac": "Another interface of this machine has this one.",
			"interfaces.1.address": "Another interface of this machine has this one.", "interfaces.1.ipv6_address": "Another interface of this machine has this one.",
		}},
	} {
		check.Equal(t, "what is said of "+c.name, h.wrong(c.name, c.want), c.wrong)
	}
	check.True(t, "the last one is full", full.ID > 0)

	// On no network it is still somebody's.
	h.added("lab01", change{Cards: one(card{Address: "192.0.2.9"})})
	check.Equal(t, "an address that is on none", h.wrong("lab02", change{Cards: one(card{Address: "192.0.2.9"})}), texts{"interfaces.0.address": "lab01 has this one."})

	// What only looks like it, or belongs to nobody for good, is free to have.
	h.added("web03", change{Hostname: new("web03"), Cards: one(card{Address: "10.20.0.160"})})
	h.added("日本語", change{Hostname: new("nihongo")})
	// Nobody is given the address of a name server, but one can be a machine of ours.
	h.added("dns", change{Cards: one(card{Address: "10.20.0.53"})})

	// To save a machine as it is takes nothing from anybody.
	h.changed(web.ID, change{
		Name: new("web server 01"), Hostname: new("web-server-01"), Cards: one(card{Name: "eno1", MAC: "52:54:00:4a:10:0b", Address: "10.20.0.21", IPv6Address: "2001:db8::21"}),
	})
	_, err := h.Change(t.Context(), web.ID, change{Name: new("web02")})
	check.Field(t, err, "name", "web02 is already a machine.")

	// A gateway that is a machine of ours stays one.
	router := h.added("router02", change{Cards: one(card{Address: "10.20.0.30"})})
	check.OK(t, h.db.Model(h.servers).Update("gateway", seed.IP("10.20.0.30")).Error)
	h.changed(router.ID, change{Cards: one(card{Name: "eno1", Address: "10.20.0.30"})})
}

func TestTheNextFreeAddressIsGivenWhenAMachineIsSaved(t *testing.T) {
	h := start(t)
	next := card{NextFreeOn: h.servers.ID}
	address := func(m *machines.One) string { return m.Address.String() }
	check.Equal(t, "the first one of all", address(h.added("web01", change{GroupID: to(h.web.ID), Cards: one(next)})), "10.20.0.2")
	h.added("web02", change{GroupID: to(h.web.ID), Cards: one(card{Address: "10.20.0.40"})})
	check.Equal(t, "after those of its group", address(h.added("web03", change{GroupID: to(h.web.ID), Cards: one(next)})), "10.20.0.41")
	check.Equal(t, "without a group", address(h.added("bench01", change{Cards: one(next)})), "10.20.0.3")
	check.Equal(t, "after another one", address(h.added("copy01", change{
		GroupID: to(h.web.ID), Cards: one(card{NextFreeOn: h.servers.ID, NextFreeAfter: "10.20.0.2"}),
	})), "10.20.0.4")
	set := h.added("fixed01", change{Cards: one(card{NextFreeOn: h.servers.ID, Fixed: true, Gateway: "10.20.0.1"})})
	check.Equal(t, "it may be fixed", []any{address(set), set.Plan.Machine.Interfaces[0].Fixed}, []any{"10.20.0.6", true})

	small := seed.Network(t, h.db, "Uplink", "10.30.0.0/30", func(n *models.Network) { n.Gateway = seed.IP("10.30.0.1") })
	moved := h.changed(set.ID, change{Cards: one(card{Name: "eno1", NextFreeOn: small.ID})})
	check.Equal(t, "and one can move on to another network", address(moved), "10.30.0.2")

	for _, c := range []struct {
		want  card
		wrong texts
	}{
		{card{NextFreeOn: small.ID}, texts{"interfaces.0.address": "Uplink has no address left that is free."}},
		{card{NextFreeOn: 404}, texts{"interfaces.0.next_free_on": "This network is not here."}},
		{card{NextFreeOn: h.servers.ID, NextFreeAfter: "x"}, texts{"interfaces.0.next_free_after": "An address is four numbers up to 255, such as 10.20.0.21."}},
		{card{NextFreeOn: h.servers.ID, Address: "10.20.0.77"}, texts{"interfaces.0.address": "It has either this one or the next free one."}},
		{card{NextFreeOn: h.servers.ID, Gateway: "10.30.0.1"}, texts{"interfaces.0.gateway": "On 10.20.0.0/24 this can be an address from 10.20.0.1 to 10.20.0.254."}},
	} {
		check.Equal(t, "what is said", h.wrong("web04", change{Cards: one(c.want)}), c.wrong)
	}
}

func TestTwoAtOnceGetTwoAddresses(t *testing.T) {
	h := start(t)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			_, err := h.Add(t.Context(), change{Name: new(fmt.Sprint("web0", i)), Cards: one(card{NextFreeOn: h.servers.ID})})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	all, _, err := h.All(t.Context())
	check.OK(t, err)
	got := map[models.IP]bool{}
	for _, m := range all {
		got[m.Address] = true
	}
	check.Equal(t, "how many addresses there are", len(got), 6)
}

func TestSeveralAreAddedAllOrNone(t *testing.T) {
	h := start(t)
	h.added("web01", change{GroupID: to(h.web.ID), Cards: one(card{MAC: "52:54:00:4a:10:01", Address: "10.20.0.21"})})
	named := func(name string, want card) change {
		return change{Name: &name, GroupID: to(h.web.ID), Cards: one(want)}
	}

	_, err := h.AddAll(t.Context(), []change{
		named("web02", card{MAC: "52:54:00:4a:10:02", NextFreeOn: h.servers.ID}),
		named("web02", card{MAC: "52:54:00:4a:10:03"}),
		named("web03", card{MAC: "52:54:00:4a:10:02"}),
		named("WEB01", card{MAC: "52:54:00:4a:10", Address: "10.20.0.21"}),
		named("web04", card{MAC: "52:54:00:4a:10:04"}),
		{Name: new("Web 05"), Cards: one(card{MAC: "52:54:00:4a:10:05"})},
		{Name: new("web-05"), Hostname: new("web05"), Cards: one(card{MAC: "52:54:00:4a:10:06"})},
	})
	check.Equal(t, "what is wrong, each at its place", apierr.FieldsOf(err), texts{
		"machines.1.name":                 "web02 is in this list twice.",
		"machines.2.interfaces.0.mac":     "web02 has this one.",
		"machines.3.name":                 "web01 is already a machine, in Web servers.",
		"machines.3.interfaces.0.mac":     "A MAC has six parts, and this has five.",
		"machines.3.interfaces.0.address": "web01 has this one. The next free one is 10.20.0.22.",
		"machines.6.name":                 "Web 05 is in this list too, and their pages would have the same address.",
	})
	check.Equal(t, "nobody was added", len(h.are()), 1)

	// Whoever names an address has it, also when others before them take whatever is free.
	added, err := h.AddAll(h.as("alice"), []change{
		named("web10", card{MAC: "52:54:00:4a:10:10", NextFreeOn: h.servers.ID}),
		named("web9", card{MAC: "52:54:00:4a:10:09", NextFreeOn: h.servers.ID}),
		named("web11", card{MAC: "52:54:00:4a:10:11", Address: "10.20.0.22"}),
	})
	check.OK(t, err)
	got := texts{}
	for _, m := range added {
		got[m.Name] = m.Interfaces[0].Address.String()
		check.Equal(t, "how "+m.Name+" is doing", h.are()[m.Name], states.Ready)
		check.Equal(t, "what happened to it", h.history(m.ID), []string{"added alice", "to_install Debian 13 alice"})
	}
	check.Equal(t, "which address each has", got, texts{"web10": "10.20.0.23", "web9": "10.20.0.24", "web11": "10.20.0.22"})
	check.Equal(t, "what is written down of it", h.logged(), `machines were added: machines="web9, web10 and web11"`)

	_, err = h.AddAll(t.Context(), nil)
	check.Field(t, err, "machines", "There is no machine here to add.")
	_, err = h.AddAll(t.Context(), make([]change, 1001))
	check.Field(t, err, "machines", "1000 machines can be added at a time.")
}

// rows is all machines with their interfaces, as they are kept.
func (h *here) rows() []models.Machine {
	h.t.Helper()
	var all []models.Machine
	check.OK(h.t, h.db.Preload("Interfaces").Order("id").Find(&all).Error)
	return all
}

func TestItCountsHowMachinesAreInTheEnd(t *testing.T) {
	h := start(t)
	with := func(mac, address string) *[]card {
		return one(card{Name: "eno1", MAC: "52:54:00:4a:10:" + mac, Address: "10.20.0." + address, Fixed: true})
	}
	first := check.Must[[]models.Machine](t)(h.Put(h.as("alice"), []machines.Wanted{
		{Name: new("web01"), GroupID: to(h.web.ID), Cards: with("01", "21")},
		{Name: new("web02"), Cards: with("02", "22")},
		{Name: new("web03"), Cards: &[]card{{Name: "eno1", Primary: true}, {Name: "eno2"}}},
		{Name: new("web04"), Cards: with("04", "24")},
	}))
	check.Equal(t, "what is given back", first, h.rows())
	check.Equal(t, "what happened", h.history(first[0].ID), []string{"added alice"})
	check.Equal(t, "how one is doing that has something to boot", h.are()["web01"], states.OwnDisk)
	check.Equal(t, "what is written down of it", h.logged(), `machines were added or changed: machines="web01, web02, web03 and web04"`)

	long := db.Now().Add(-time.Hour)
	check.OK(t, h.db.Model(&models.Machine{}).Where("id > 0").UpdateColumns(map[string]any{"next_boot": models.BootSystem, "updated_at": long}).Error)
	check.OK(t, h.db.Create(&models.Stranger{MAC: "52:54:00:4a:10:05", FirstAt: long, LastAt: long}).Error)
	second := []machines.Wanted{
		{ID: first[0].ID, GroupID: new((*uint64)(nil)), Cards: with("02", "22")},
		{ID: first[1].ID, Name: new("Web 02"), BootEntryID: to(h.debian.ID), Cards: with("01", "21")},
		{ID: first[2].ID, Comment: new(" "), Cards: &[]card{{Name: " eno2"}, {Name: "eno1", Primary: true}}},
		{ID: first[3].ID, Cards: with("05", "24")},
		{Name: new("web05"), Cards: with("04", "25")},
	}
	kept := check.Must[[]models.Machine](t)(h.Put(h.as("ben"), second))
	check.Equal(t, "what is given back", kept, h.rows())
	for i, want := range []string{
		"web01 52:54:00:4a:10:02 10.20.0.22 system written", "Web 02 52:54:00:4a:10:01 10.20.0.21 system written",
		"web03   system", "web04 52:54:00:4a:10:05 10.20.0.24 system written", "web05 52:54:00:4a:10:04 10.20.0.25 own_disk written",
	} {
		card, written := kept[i].Interfaces[0], ""
		if !kept[i].UpdatedAt.Equal(long) {
			written = " written"
		}
		check.Equal(t, "one of them", fmt.Sprint(kept[i].Name, " ", card.MAC, " ", card.Address, " ", kept[i].NextBoot, written), want)
	}
	check.Equal(t, "what it was given instead of its group's", *kept[1].BootEntryID, h.debian.ID)
	check.Equal(t, "what happened to one that was here", h.history(first[0].ID), []string{"added alice"})
	check.Equal(t, "who asked and is not here", h.db.Take(&models.Stranger{}).Error, gorm.ErrRecordNotFound)
	check.Equal(t, "what is written down of it", h.logged(), `machines were added or changed: machines="Web 02, web01, web04 and web05"`)

	lines, _ := h.log.Lines(logbook.Look{Limit: 10})
	check.Equal(t, "what is given back of what is so already", check.Must[[]models.Machine](t)(h.Put(t.Context(), second[:4])), kept[:4])
	check.Equal(t, "with nothing to change", h.rows(), kept)
	again, _ := h.log.Lines(logbook.Look{Limit: 10})
	check.Equal(t, "what is written down of nothing", again, lines)
}

func TestWhatIsWrongWithSeveralIsSaidOfEach(t *testing.T) {
	h := start(t)
	web := h.added("web01", change{Cards: one(card{Name: "eno1", MAC: "52:54:00:4a:10:01", Address: "10.20.0.21"})})
	db1 := h.added("db01", change{Cards: one(card{Name: "eno1", MAC: "52:54:00:4a:10:02", Address: "10.20.0.22"})})
	was := h.rows()
	_, err := h.Put(t.Context(), []machines.Wanted{
		{Name: new("web02"), Cards: one(card{MAC: "52:54:00:4a:10:01", Address: "10.20.0.22"})},
		{ID: web.ID, Comment: new("It keeps its interfaces.")},
		{ID: db1.ID, Name: new("Web02"), Cards: &[]card{}},
	})
	check.Equal(t, "what is wrong, each at its place", apierr.FieldsOf(err), texts{
		"machines.0.interfaces.0.mac": "web01 has this one.",
		"machines.2.name":             "web02 is in this list twice.",
		"machines.2.interfaces":       "A machine has one at least.",
	})
	_, err = h.Put(t.Context(), []machines.Wanted{{ID: web.ID}, {ID: 404}})
	check.Code(t, err, apierr.CodeNotFound)
	check.Equal(t, "what is here", h.rows(), was)
}

func TestAnAddressIsGivenUpSoThatItsNetworkCanGo(t *testing.T) {
	h := start(t)
	web := h.added("web01", change{Cards: &[]card{
		{Name: "eno1", Address: "10.20.0.21", Fixed: true, Primary: true}, {Name: "eno2", Address: "10.20.0.22"},
	}})
	check.OK(t, h.Vacate(t.Context(), web.Plan.Machine.Interfaces[0].ID))
	cards := h.rows()[0].Interfaces
	check.Equal(t, "the addresses that are left", []string{cards[0].Address.String(), cards[1].Address.String()}, []string{"", "10.20.0.22"})
	check.OK(t, h.Vacate(t.Context()))
}

// The first machine of all is what this is about: before that MySQL has no row to hold on to.
func TestAMachineIsNotAddedToANetworkThatIsJustGoing(t *testing.T) {
	h := start(t)
	said := make(chan error, 1)
	check.OK(t, h.db.Transaction(func(tx *gorm.DB) error {
		check.OK(t, db.Alone(tx, "machines", "networks"))
		check.OK(t, tx.Delete(h.servers).Error)
		go func() {
			_, err := h.Add(t.Context(), change{Name: new("web01"), Cards: one(card{Address: "10.20.0.21", Fixed: true})})
			said <- err
		}()
		time.Sleep(50 * time.Millisecond) // which is enough for whoever does not wait
		return nil
	}))
	check.Code(t, <-said, apierr.CodeInvalid)
	check.Equal(t, "how many machines there are", len(h.rows()), 0)
}

func TestAMachineThatAskedToBootIsOffTheListOnceItIsAdded(t *testing.T) {
	h := start(t)
	for i := range 4 {
		mac := models.MAC(fmt.Sprintf("9c:6b:00:1e:42:a%d", i))
		check.OK(t, h.db.Create(&models.Stranger{MAC: mac, Times: 1, FirstAt: db.Now(), LastAt: db.Now()}).Error)
	}
	left := func() []string {
		var macs []string
		check.OK(t, h.db.Model(&models.Stranger{}).Order("mac").Pluck("mac", &macs).Error)
		return macs
	}
	web := h.added("web01", change{Cards: &[]card{{Name: "eno1", MAC: "9c-6b-00-1e-42-a0", Primary: true}, {Name: "eno2", MAC: "9c6b001e42a2"}}})
	check.Equal(t, "who is left", left(), []string{"9c:6b:00:1e:42:a1", "9c:6b:00:1e:42:a3"})
	h.changed(web.ID, change{Cards: one(card{Name: "eno1", MAC: "9c:6b:00:1e:42:a3"})})
	check.Equal(t, "who is left after one was given another card", left(), []string{"9c:6b:00:1e:42:a1"})
}

func TestToBootSomethingElseIsNotToBeAskedForIt(t *testing.T) {
	h := start(t)
	installed := func(name string) *machines.One {
		m := h.added(name, change{GroupID: to(h.web.ID)})
		row := m.Plan.Machine
		check.OK(t, h.db.Model(&row).UpdateColumn("next_boot", models.BootOwnDisk).Error)
		seed.Install(t, h.db, &row, h.debian, func(i *models.Install) { i.Outcome, i.EndedAt = models.OutcomeFinished, new(db.Now()) })
		return m
	}
	other := seed.Entry(t, h.db, "Rocky Linux 9", func(e *models.BootEntry) { e.TemplateID = h.debian.TemplateID })

	web := installed("web01")
	check.Equal(t, "it stays installed", h.changed(web.ID, change{BootEntryID: to(other.ID)}).State, states.Installed)
	check.Equal(t, "what happened", h.history(web.ID), []string{"added alice", "to_install Debian 13 alice"})

	// Whoever chooses something for one that had nothing wants it to boot that.
	spare := h.added("spare01", change{})
	check.Equal(t, "it installs when it next boots", h.changed(spare.ID, change{BootEntryID: to(h.debian.ID)}).State, states.Ready)
	check.Equal(t, "what happened", h.history(spare.ID), []string{"added alice", "to_install Debian 13 ben"})
	check.Equal(t, "it goes on to wait for another system", h.changed(spare.ID, change{BootEntryID: to(other.ID)}).State, states.Ready)
	check.Equal(t, "there is nothing to wait for any more", h.changed(spare.ID, change{BootEntryID: new((*uint64)(nil))}).State, states.Nothing)
	check.Equal(t, "to be in a group is no wish to be wiped", h.changed(spare.ID, change{GroupID: to(h.web.ID)}).State, states.OwnDisk)

	// One that waits to start what installs nothing has a disk that somebody may want to keep.
	bench := h.added("bench01", change{BootEntryID: to(h.memtest.ID)})
	check.Equal(t, "it waits", bench.State, states.Ready)
	check.Equal(t, "and does not install in place of that", h.changed(bench.ID, change{BootEntryID: to(h.debian.ID)}).State, states.OwnDisk)
	check.Equal(t, "what happened", h.history(bench.ID), []string{"added alice", "to_start Memtest86+ 7 alice", "own_disk ben"})

	// Nobody is asked whose group is off.
	off := seed.Group(t, h.db, "Databases", func(g *models.Group) { g.Paused = true })
	quiet := h.added("db01", change{GroupID: to(off.ID)})
	check.Equal(t, "nor when something is chosen", h.changed(quiet.ID, change{BootEntryID: to(h.debian.ID)}).State, states.OwnDisk)
	check.Equal(t, "what happened", h.history(quiet.ID), []string{"added alice"})
}

func TestAMachineHasAnAnswerFileOfItsOwn(t *testing.T) {
	h := start(t)
	webs, own := seed.Template(t, h.db, "web-preseed"), seed.Template(t, h.db, "web01-preseed")
	check.OK(t, h.db.Model(h.web).UpdateColumn("template_id", webs.ID).Error)
	web01 := h.added("web01", change{GroupID: to(h.web.ID), TemplateID: to(own.ID)})
	is := func(id uint64) []any {
		t.Helper()
		m := h.got(id)
		return []any{m.Template.Name, m.Template.From, m.Plan.Answers.File.Name}
	}
	check.Equal(t, "the one that it was made with", is(web01.ID), []any{"web01-preseed", variables.FromMachine, "web01-preseed"})
	h.changed(web01.ID, change{Comment: new("in rack 7")})
	check.Equal(t, "it stays", is(web01.ID)[0], "web01-preseed")
	h.changed(web01.ID, change{TemplateID: new((*uint64)(nil))})
	check.Equal(t, "its group's", is(web01.ID), []any{"web-preseed", variables.FromGroup, "web-preseed"})
	h.changed(web01.ID, change{GroupID: new((*uint64)(nil)), BootEntryID: to(h.debian.ID)})
	check.Equal(t, "what the entry comes with", is(web01.ID), []any{"debian-preseed", variables.FromBootEntry, "debian-preseed"})

	check.Equal(t, "one that is not here", h.wrong("web02", change{TemplateID: to(99)}), map[string]string{"template_id": "This answer file is not here."})
	all, groups, err := h.All(t.Context())
	check.OK(t, err)
	check.Equal(t, "what the lists say", []string{all[0].Template.Name, groups[0].Template.Name}, []string{"debian-preseed", "web-preseed"})
}

// Whoever has a machine start something once has not said that it may lose what is on its disk.
func TestNoMachineInstallsBecauseItIsGivenAnAnswerFile(t *testing.T) {
	h := start(t)
	asks := seed.Entry(t, h.db, "Debian 12", func(e *models.BootEntry) { e.Cmdline = "url={{ autoinstall_url }}" })
	bench := h.added("bench01", change{BootEntryID: to(asks.ID)})
	check.Equal(t, "it waits to start", []any{bench.State, bench.Installs}, []any{states.Ready, false})
	set := func(file *uint64) []any {
		t.Helper()
		m := h.changed(bench.ID, change{TemplateID: &file})
		return []any{m.State, m.Installs}
	}
	check.Equal(t, "and does not install in place of that", set(h.debian.TemplateID), []any{states.OwnDisk, true})
	check.Equal(t, "what happened", h.history(bench.ID), []string{"added alice", "to_start Debian 12 alice", "own_disk ben"})

	// A new one is asked to install, as it was added with all that this takes.
	fresh := h.added("bench02", change{BootEntryID: to(asks.ID), TemplateID: to(*h.debian.TemplateID)})
	check.Equal(t, "one that is new", []any{fresh.State, fresh.Installs, h.history(fresh.ID)}, []any{states.Ready, true, []string{"added alice", "to_install Debian 12 alice"}})
	other := seed.Template(t, h.db, "bench-preseed")
	check.Equal(t, "it goes on to wait with another file", h.changed(fresh.ID, change{TemplateID: to(other.ID)}).State, states.Ready)
}

func TestSeveralAreSetToBootSomethingElse(t *testing.T) {
	h := start(t)
	var ids []uint64
	for _, name := range []string{"web01", "web02", "web10"} {
		ids = append(ids, h.added(name, change{GroupID: to(h.web.ID)}).ID)
	}
	bench := h.added("bench01", change{BootEntryID: to(h.memtest.ID)})
	spare := h.added("spare01", change{})

	check.OK(t, h.SetEntry(h.as("ben"), &h.memtest.ID, append(ids, ids[0])...))
	all, _, err := h.All(t.Context())
	check.OK(t, err)
	for _, m := range all {
		if slices.Contains(ids, m.ID) {
			check.Equal(t, "what "+m.Name+" boots, and when", []any{m.System, m.State}, []any{"Memtest86+ 7", states.Ready})
		}
	}
	check.Equal(t, "what is written down of it", h.logged(), `machines were changed: machines="web01, web02 and web10" boot_entry="Memtest86+ 7"`)

	check.OK(t, h.SetEntry(h.as("ben"), nil, ids...))
	check.OK(t, h.SetEntry(h.as("ben"), &h.debian.ID, bench.ID, spare.ID))
	check.Equal(t, "nobody installs who was not asked to", h.are(), map[string]states.State{
		"web01": states.OwnDisk, "web02": states.OwnDisk, "web10": states.OwnDisk, "bench01": states.OwnDisk, "spare01": states.OwnDisk,
	})

	databases := seed.Group(t, h.db, "Databases")
	check.OK(t, h.SetGroup(h.as("ben"), &databases.ID, ids...))
	check.Contains(t, h.logged(), "group=Databases")
	check.Equal(t, "in a group that boots nothing", h.are()["web01"], states.Nothing)
	check.OK(t, h.SetGroup(h.as("ben"), nil, ids[0]))
	check.True(t, "one of them is in none", h.got(ids[0]).GroupID == nil)
	check.Equal(t, "the others stay", len(h.got(ids[1]).Others), 1)

	// It is done to all of them, or to none.
	for _, err := range []error{
		h.SetEntry(t.Context(), &h.debian.ID, ids[1], 4711), h.SetGroup(t.Context(), &h.web.ID, ids[1], 4711), h.Delete(t.Context(), ids[1], 4711),
	} {
		check.Code(t, err, apierr.CodeNotFound)
		check.Equal(t, "what is said", err.Error(), "One of these machines is not here any more.")
	}
	check.Field(t, h.SetEntry(t.Context(), new(uint64(404)), ids...), "boot_entry_id", "This boot entry is not here.")
	check.Field(t, h.SetGroup(t.Context(), new(uint64(404)), ids...), "group_id", "This group is not here.")
	web02 := h.got(ids[1])
	check.Equal(t, "it is as it was", []any{*web02.GroupID, web02.BootEntryID == nil}, []any{databases.ID, true})
}

func TestADeletedMachineIsForgottenButHowLongItTookIsNot(t *testing.T) {
	h := start(t)
	web := h.added("web01", change{GroupID: to(h.web.ID), Cards: one(card{MAC: "52:54:00:4a:10:0b", Address: "10.20.0.21"})})
	other := h.added("web02", change{GroupID: to(h.web.ID)})
	seed.Install(t, h.db, &web.Plan.Machine, h.debian, func(i *models.Install) {
		i.StartedAt, i.Outcome, i.EndedAt = db.Now().Add(-7*time.Minute), models.OutcomeFinished, new(db.Now())
	})
	check.OK(t, h.Delete(t.Context(), web.ID))
	check.Equal(t, "what is written down of it", h.logged(), "machines were deleted: machines=web01")
	check.Equal(t, "who is left", slices.Collect(maps.Keys(h.are())), []string{"web02"})
	check.Equal(t, "what happened to it", h.history(web.ID), []string{})
	check.Equal(t, "how long the next one takes", *h.got(other.ID).UsualMinutes, 7)
	h.added("web01", change{Cards: one(card{MAC: "52:54:00:4a:10:0b", Address: "10.20.0.21"})}) // all of it is free again
	_, err := h.Get(t.Context(), web.ID)
	check.Code(t, err, apierr.CodeNotFound)
	check.Code(t, h.Delete(t.Context(), web.ID), apierr.CodeNotFound)
	_, err = h.Change(t.Context(), web.ID, change{})
	check.Code(t, err, apierr.CodeNotFound)
}

func TestWhatThereIsToSayOfAMachine(t *testing.T) {
	h := start(t)
	web := h.added("web01", change{
		GroupID: to(h.web.ID), Variables: &texts{"locale": "de_DE.UTF-8"},
		Cards: &[]card{{Name: "eno2", MAC: "52:54:00:4a:10:0c", Primary: true, Address: "10.20.0.21"}, {Name: "eno1", MAC: "52:54:00:4a:10:0b"}},
	})
	h.added("web02", change{GroupID: to(h.web.ID)})
	h.added("bench01", change{})
	first := seed.Install(t, h.db, &web.Plan.Machine, h.debian, func(i *models.Install) { i.Outcome, i.EndedAt = models.OutcomeReplaced, new(db.Now()) })
	last := seed.Install(t, h.db, &web.Plan.Machine, h.debian)
	check.True(t, "it had two installs", first.ID < last.ID)

	got := h.got(web.ID)
	check.Equal(t, "how it is doing", got.State, states.Booting)
	check.Equal(t, "where it is", []any{got.MAC, got.Address}, []any{models.MAC("52:54:00:4a:10:0c"), seed.IP("10.20.0.21")})
	check.Equal(t, "its last install", got.Last.ID, last.ID)
	check.Equal(t, "who else is in its group", []string{got.Others[0].Name}, []string{"web02"})
	check.Equal(t, "what its answer file is told, and by whom", got.Plan.Variables, map[string]variables.Value{
		"disk":   {Value: "/dev/sda", From: variables.FromBootEntry},
		"locale": {Value: "de_DE.UTF-8", From: variables.FromMachine},
	})

	all, groups, err := h.All(t.Context())
	check.OK(t, err)
	check.Equal(t, "how many there are", len(all), 3)
	check.Equal(t, "one of the list", []any{all[1].Name, all[1].MAC, all[1].Address, all[1].State}, []any{"web01", got.MAC, got.Address, got.State})
	check.Equal(t, "its group", []any{groups[0].Name, groups[0].BootEntry.Name, groups[0].BootEntry.Icon}, []any{"Web servers", "Debian 13", "debian"})
	bench := h.got(all[0].ID)
	check.Equal(t, "one that has nothing to boot", []any{bench.State, bench.Last == nil, len(bench.Others)}, []any{states.Nothing, true, 0})
}

func TestAFaultOfTheDatabaseIsSaidAndLeavesNothingHalfDone(t *testing.T) {
	h := start(t)
	faults := testsupport.FaultsIn(t, h.db)
	var web *models.Machine
	faults.Each(t, func() (err error) {
		web, err = h.Add(t.Context(), change{Name: new("web01"), GroupID: to(h.web.ID), Cards: one(card{MAC: "52:54:00:4a:10:0b", NextFreeOn: h.servers.ID})})
		return err
	})
	var some []models.Machine
	faults.Each(t, func() (err error) {
		some, err = h.AddAll(t.Context(), []change{{Name: new("web02")}, {Name: new("web03"), BootEntryID: to(h.memtest.ID)}})
		return err
	})
	check.Equal(t, "it was done once", len(h.are()), 3)
	for _, do := range []func() error{
		func() error {
			_, err := h.Change(t.Context(), web.ID, change{Name: new("web04"), Cards: one(card{Name: "eno1", MAC: "52:54:00:4a:10:0c"})})
			return err
		},
		func() error {
			_, err := h.Change(t.Context(), some[0].ID, change{BootEntryID: to(h.debian.ID)})
			return err
		},
		func() error { return h.SetEntry(t.Context(), &h.debian.ID, web.ID, some[1].ID) },
		func() error { return h.SetGroup(t.Context(), nil, web.ID) },
		func() error { _, _, err := h.All(t.Context()); return err },
		func() error { return h.Delete(t.Context(), web.ID, some[0].ID) },
	} {
		faults.Each(t, do)
	}
	check.Equal(t, "who is left", h.are(), map[string]states.State{"web03": states.OwnDisk})

	faults.Each(t, func() error { return h.Vacate(t.Context(), some[1].Interfaces[0].ID) })
	faults.Each(t, func() error {
		_, err := h.Put(t.Context(), []machines.Wanted{
			{ID: some[1].ID, Name: new("Web 03"), Cards: one(card{Name: "eno2"})}, {Name: new("web05")},
		})
		return err
	})
	check.Equal(t, "who is here", h.are(), map[string]states.State{"Web 03": states.OwnDisk, "web05": states.Nothing})
}

// A transaction that another one was in the way of is done all over again.
func TestWhatIsDoneTwiceIsThereOnce(t *testing.T) {
	h := start(t)
	faults := testsupport.FaultsIn(t, h.db)
	added := 0
	for n, failed := 1, true; failed; n++ {
		faults.Again(n)
		rows := check.Must[[]models.Machine](t)(h.AddAll(t.Context(), []change{
			{Name: new(fmt.Sprint("web", n)), GroupID: to(h.web.ID)}, {Name: new(fmt.Sprint("db", n)), Cards: one(card{NextFreeOn: h.servers.ID})},
		}))
		added += len(rows)
		failed = faults.Off()
	}
	check.Equal(t, "how many there are", len(h.are()), added)
	check.True(t, "that was often", added > 20)
}
