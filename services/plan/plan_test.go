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

package plan_test

import (
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// of is the plan of a machine that has one.
func of(t testing.TB, gdb *gorm.DB, machine *models.Machine) *plan.Plan {
	t.Helper()
	return check.Must[*plan.Plan](t)(plan.New(gdb).Make(t.Context(), plan.For{Machine: machine.ID}))
}

func in(group *models.Group) func(*models.Machine) {
	return func(m *models.Machine) { m.GroupID = &group.ID }
}

func boots(entry *models.BootEntry) func(*models.Machine) {
	return func(m *models.Machine) { m.BootEntryID = &entry.ID }
}

func TestAMachineBootsWhatItNamesOrElseWhatItsGroupDoes(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	answers := seed.Template(t, gdb, "debian-preseed")
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &answers.ID })
	rescue := seed.Entry(t, gdb, "Rescue shell")
	web := seed.Group(t, gdb, "Web servers", func(g *models.Group) { g.BootEntryID = &debian.ID })
	idle := seed.Group(t, gdb, "On the shelf")

	of1 := of(t, gdb, seed.Machine(t, gdb, "web01", in(web)))
	check.Equal(t, "what one of a group boots", of1.Entry.Name, "Debian 13")
	check.Equal(t, "its answer file", of1.Answers.File.Name, "debian-preseed")
	of2 := of(t, gdb, seed.Machine(t, gdb, "web02", in(web), boots(rescue)))
	check.Equal(t, "what one boots that names something else", of2.Entry.Name, "Rescue shell")
	check.True(t, "that has no answer file", !of2.Answers.Installs())

	service := plan.New(gdb)
	for _, machine := range []*models.Machine{seed.Machine(t, gdb, "bench01"), seed.Machine(t, gdb, "bench02", in(idle))} {
		_, err := service.Make(t.Context(), plan.For{Machine: machine.ID})
		check.Code(t, err, apierr.CodeInvalid)
		check.Fails(t, err, machine.Name+" has nothing to boot.")
	}
	_, err := service.Make(t.Context(), plan.For{Machine: 99})
	check.Code(t, err, apierr.CodeNotFound)
}

func TestWhatIsNotSavedYetCanBeLookedAt(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	service := plan.New(gdb)
	answers := seed.Template(t, gdb, "debian-preseed")
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &answers.ID })
	web01 := seed.Machine(t, gdb, "web01", boots(debian))
	draft := &models.BootEntry{Name: "Debian 14", TemplateID: &answers.ID, Template: answers}
	text := &models.Template{Body: "# written a moment ago"}

	made := func(what plan.For) *plan.Plan {
		return check.Must[*plan.Plan](t)(service.Make(t.Context(), what))
	}
	is := func(what string, p *plan.Plan, machine, entry, answers string) {
		t.Helper()
		check.Equal(t, what, []string{p.Machine.Name, p.Entry.Name, p.Answers.File.Name + p.Answers.File.Body}, []string{machine, entry, answers})
	}
	is("an entry for a machine", made(plan.For{Machine: web01.ID, Entry: draft}), "web01", "Debian 14", "debian-preseed"+answers.Body)
	is("an entry for nobody's", made(plan.For{Entry: draft}), "example", "Debian 14", "debian-preseed"+answers.Body)
	is("an answer file for a machine", made(plan.For{Machine: web01.ID, Answers: text}), "web01", "Debian 13", text.Body)
	is("an answer file for nobody's", made(plan.For{Answers: text}), "example", "Example", text.Body)
	is("both", made(plan.For{Entry: draft, Answers: text}), "example", "Debian 14", text.Body)
	seed.Entry(t, gdb, "Debian 12", func(e *models.BootEntry) { e.TemplateID = &answers.ID })
	is("one that is used, for nobody's", made(plan.For{Answers: answers}), "example", "Debian 13", answers.Name+answers.Body)

	// Reading a file does no harm to a machine that would not be sent any.
	bench := seed.Machine(t, gdb, "bench01")
	is("an answer file for one with nothing to boot", made(plan.For{Machine: bench.ID, Answers: text}), "bench01", "Example", text.Body)

	gone := &models.Template{ID: 99}
	_, err := service.Make(t.Context(), plan.For{Entry: &models.BootEntry{TemplateID: &gone.ID, Template: gone}})
	check.Code(t, err, apierr.CodeNotFound)
	_, err = service.Make(t.Context(), plan.For{})
	check.Code(t, err, apierr.CodeInvalid)
}

// What is chosen for a group or a machine is looked at with what those boot.
func TestAnAnswerFileByItselfIsForWhatItWasChosenFor(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	service := plan.New(gdb)
	is := func(file *models.Template) string {
		t.Helper()
		return check.Must[*plan.Plan](t)(service.Make(t.Context(), plan.For{Answers: file})).Entry.Name
	}
	debian, rocky, ubuntu := seed.Entry(t, gdb, "Debian 13"), seed.Entry(t, gdb, "Rocky 10"), seed.Entry(t, gdb, "Ubuntu 26.04")
	webs, own, both := seed.Template(t, gdb, "web-preseed"), seed.Template(t, gdb, "web01-preseed"), seed.Template(t, gdb, "of-both")
	idle := seed.Group(t, gdb, "On the shelf", func(g *models.Group) { g.TemplateID = &webs.ID })
	check.Equal(t, "one of a group that boots nothing", is(webs), "Example")
	web := seed.Group(t, gdb, "Web servers", func(g *models.Group) { g.BootEntryID, g.TemplateID = &debian.ID, &webs.ID })
	check.Equal(t, "one of a group", is(webs), "Debian 13")
	seed.Machine(t, gdb, "web01", in(web), func(m *models.Machine) { m.TemplateID = &own.ID })
	check.Equal(t, "one of a machine that boots what its group does", is(own), "Debian 13")
	seed.Machine(t, gdb, "bench01", in(idle), boots(rocky), func(m *models.Machine) { m.TemplateID = &both.ID })
	check.Equal(t, "one of a machine that boots something of its own", is(both), "Rocky 10")
	check.OK(t, gdb.Model(ubuntu).UpdateColumn("template_id", both.ID).Error)
	check.Equal(t, "one that an entry comes with", is(both), "Ubuntu 26.04")
}

func TestTheNearestToTheMachineHasTheLastWord(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	_ = check.Must[map[string]string](t)(defaults.New(gdb, testsupport.Logger()).Change(t.Context(), map[string]*string{"a": new("server"), "b": new("server"), "c": new("server"), "d": new("server")}))
	entry := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) {
		e.Variables = map[string]string{"b": "entry", "c": "entry", "d": "entry"}
	})
	group := seed.Group(t, gdb, "Web servers", func(g *models.Group) {
		g.Variables = map[string]string{"c": "group", "d": "group"}
	})
	p := of(t, gdb, seed.Machine(t, gdb, "web01", in(group), boots(entry), func(m *models.Machine) {
		m.Variables = map[string]string{"d": "", "e": "machine"}
	}))
	check.Equal(t, "the variables", p.Variables, map[string]variables.Value{
		"a": {Value: "server", From: variables.FromServer},
		"b": {Value: "entry", From: variables.FromBootEntry},
		"c": {Value: "group", From: variables.FromGroup},
		"d": {Value: "", From: variables.FromMachine},
		"e": {Value: "machine", From: variables.FromMachine},
	})
	// A kernel mostly goes by the last of two that contradict each other.
}

func TestACardHasWhatItsNetworkSaysWhereItSaysNothing(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	seed.Network(t, gdb, "Servers", "10.20.0.0/24", func(n *models.Network) {
		n.Gateway, n.NameServers, n.Domain = seed.IP("10.20.0.1"), []string{"10.20.0.53", "10.20.0.54"}, "example.net"
	})
	seed.Network(t, gdb, "Storage", "10.20.8.0/22", func(n *models.Network) { n.MTU = 9000 })
	entry := seed.Entry(t, gdb, "Debian 13")
	p := of(t, gdb, seed.Machine(t, gdb, "ceph04", boots(entry), seed.On("eno1", "52:54:00:4a:10:01", "10.20.0.14"),
		seed.On("eno3", "52:54:00:4a:10:03", "10.20.8.14"), seed.On("eno2", "52:54:00:4a:10:02", ""),
		func(m *models.Machine) {
			m.Interfaces = append(m.Interfaces, models.Interface{Name: "eno4", Address: seed.IP("10.20.8.15"), Gateway: seed.IP("10.20.8.2"), MTU: 1400})
		}))
	type card struct {
		name, network, gateway string
		mtu                    int
	}
	var cards []card
	for _, c := range p.Cards {
		is := card{name: c.Name, gateway: c.Gateway.String(), mtu: c.MTU}
		if c.Network != nil {
			is.network = c.Network.Name
		}
		cards = append(cards, is)
	}
	check.Equal(t, "the cards", cards, []card{
		{"eno1", "Servers", "10.20.0.1", 0}, {"eno2", "", "", 0}, {"eno3", "Storage", "", 9000}, {"eno4", "Storage", "10.20.8.2", 1400},
	})
	check.Equal(t, "the one it boots over", p.Primary().Name, "eno1")
	check.True(t, "all addresses are on a network", p.Unplaced() == nil)
}

func TestOneOfTheCardsIsPrimary(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	entry := seed.Entry(t, gdb, "Debian 13")
	none := func(m *models.Machine) {
		for i := range m.Interfaces {
			m.Interfaces[i].Primary = false
		}
	}
	p := of(t, gdb, seed.Machine(t, gdb, "web01", boots(entry), seed.On("eno10", "52:54:00:4a:10:10", ""), seed.On("eno2", "52:54:00:4a:10:02", ""), none))
	check.Equal(t, "the one it boots over", p.Primary().Name, "eno2")
	check.True(t, "a machine without a card has none", of(t, gdb, seed.Machine(t, gdb, "web02", boots(entry))).Primary() == nil)
}

func TestAnAddressThatNoNetworkHasIsFound(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	seed.Network(t, gdb, "Servers", "10.20.0.0/24")
	entry := seed.Entry(t, gdb, "Debian 13")
	fixed := func(m *models.Machine) { m.Interfaces[0].Fixed = true }
	for name, is := range map[string]struct {
		unplaced string
		changes  []func(*models.Machine)
	}{
		"has none":            {"", nil},
		"asks for it":         {"", []func(*models.Machine){seed.On("eno1", "", "10.9.0.1")}},
		"sets it itself":      {"eno1", []func(*models.Machine){seed.On("eno1", "", "10.9.0.2"), fixed}},
		"sets it, on one":     {"", []func(*models.Machine){seed.On("eno1", "", "10.20.0.2"), fixed}},
		"has a second card":   {"eno2", []func(*models.Machine){seed.On("eno1", "", ""), seed.On("eno2", "", "10.9.0.3")}},
		"has a second on one": {"", []func(*models.Machine){seed.On("eno1", "", ""), seed.On("eno2", "", "10.20.0.3")}},
	} {
		unplaced := ""
		if card := of(t, gdb, seed.Machine(t, gdb, name, append(is.changes, boots(entry))...)).Unplaced(); card != nil {
			unplaced = card.Name
		}
		check.Equal(t, "the card without a network of one that "+name, unplaced, is.unplaced)
	}
}

func TestAFaultOfTheDatabaseIsNoPlan(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	answers := seed.Template(t, gdb, "debian-preseed")
	entry := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &answers.ID })
	group := seed.Group(t, gdb, "Web servers", func(g *models.Group) { g.BootEntryID = &entry.ID })
	web01 := seed.Machine(t, gdb, "web01", in(group), seed.On("eno1", "52:54:00:4a:10:01", "10.20.0.21"))
	service := plan.New(gdb)
	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		_, err := service.Make(t.Context(), plan.For{Machine: web01.ID})
		return err
	})
}
