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

package search_test

import (
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/search"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type finder struct {
	*search.Service
	t *testing.T
}

func start(t *testing.T) (*gorm.DB, finder) {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	files := &library.Library{Starters: []library.File{{Name: "debian-preseed", System: "debian"}}}
	return gdb, finder{search.New(gdb, states.New(gdb), templates.New(gdb, testsupport.Logger(), files)), t}
}

func (f finder) find(text string) *search.Everything {
	f.t.Helper()
	return check.Must[*search.Everything](f.t)(f.For(f.t.Context(), text))
}

// machines is the names of those that are found, with what is said of each.
func (f finder) machines(text string) []string {
	f.t.Helper()
	var all []string
	for _, m := range f.find(text).Machines.First {
		all = append(all, m.Name+" "+string(m.MAC)+" "+m.Address)
	}
	return all
}

// card gives a machine a card after those that it has.
func card(mac models.MAC, address, ipv6 string) func(*models.Machine) {
	return func(m *models.Machine) {
		one := models.Interface{Name: "eno" + string(rune('1'+len(m.Interfaces))), MAC: mac, Primary: len(m.Interfaces) == 0}
		if address != "" {
			one.Address = seed.IP(address)
		}
		if ipv6 != "" {
			one.IPv6Address = seed.IP(ipv6)
		}
		m.Interfaces = append(m.Interfaces, one)
	}
}

func TestAMachineIsFoundByItsNameItsMACOrItsAddress(t *testing.T) {
	t.Parallel()
	gdb, f := start(t)
	seed.Machine(t, gdb, "web01", card("9c:6b:00:1e:42:a7", "10.20.0.21", ""), card("9c:6b:00:1e:42:a8", "10.30.0.21", "fd00:20::21"))
	seed.Machine(t, gdb, "web02", card("9c:6b:00:1e:42:b1", "10.20.0.2", ""))
	seed.Machine(t, gdb, "db01", card("52:54:00:db:01:10", "", ""))
	seed.Machine(t, gdb, "Büro", card("", "", ""))

	for _, c := range []struct {
		text string
		want []string
	}{
		{"web", []string{"web01  10.20.0.21", "web02  10.20.0.2"}},
		{" WEB02 ", []string{"web02  10.20.0.2"}},
		{"büro", []string{"Büro  "}},
		{"b0", []string{"db01  ", "web01  10.20.0.21", "web02  10.20.0.2"}},

		// However a MAC is written, that is what is said of it.
		{"9c:6b:00:1e:42:a7", []string{"web01 9c:6b:00:1e:42:a7 10.20.0.21"}},
		{"9C-6B-00-1E-42-A8", []string{"web01 9c:6b:00:1e:42:a8 10.30.0.21"}},
		{"9c6b.001e.42b1", []string{"web02 9c:6b:00:1e:42:b1 10.20.0.2"}},
		{"9c6b001e42b1", []string{"web02 9c:6b:00:1e:42:b1 10.20.0.2"}},
		{"001e42b", []string{"web02 9c:6b:00:1e:42:b1 10.20.0.2"}},
		{":42:b", []string{"web02 9c:6b:00:1e:42:b1 10.20.0.2"}},
		{"e42b", nil}, // which begins in the middle of a pair
		{"db01", []string{"db01  "}},
		{"5254", []string{"db01 52:54:00:db:01:10 "}},

		// The one that has the whole address comes before those that only begin like it.
		{"10.20.0.2", []string{"web02  10.20.0.2", "web01  10.20.0.21"}},
		{"10.30", []string{"web01  10.30.0.21"}},
		{"fd00:20::21", []string{"web01  fd00:20::21"}},
		{"FD00", []string{"web01  fd00:20::21"}},

		{"", nil},
		{"  ", nil},
		{":", nil}, // which is in every MAC
		{"1", []string{"db01  ", "web01  10.20.0.21"}},
		{"nobody", nil},
		{"%", nil},
	} {
		check.Equal(t, "what "+c.text+" finds", f.machines(c.text), c.want)
	}
}

func TestWhatFitsBestComesFirst(t *testing.T) {
	t.Parallel()
	gdb, f := start(t)
	for _, name := range []string{"node", "k8s-node2", "node10", "node9", "node1", "k8s-node1", "node2"} {
		seed.Group(t, gdb, name)
	}
	seed.Group(t, gdb, "Storage", func(g *models.Group) { g.Description = "Every node in rack 3" })
	found := f.find("Node").Groups
	check.Equal(t, "how many there are", found.Count, 8)
	var all []string
	for _, g := range found.First {
		all = append(all, g.Name)
	}
	check.Equal(t, "the first of them", all, []string{"node", "node1", "node2", "node9", "node10"})
	check.Equal(t, "by what is said about it", f.find("rack 3").Groups.First[0].Name, "Storage")
}

func TestEverythingElseIsFoundByItsName(t *testing.T) {
	t.Parallel()
	gdb, f := start(t)
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.Slug = "trixie" })
	group := seed.Group(t, gdb, "Debian servers")
	seed.Machine(t, gdb, "web01", func(m *models.Machine) { m.GroupID, m.BootEntryID = &group.ID, &debian.ID })
	seed.Machine(t, gdb, "web02")
	seed.Network(t, gdb, "Debian lab", "10.20.0.0/24")
	seed.Network(t, gdb, "Office", "10.30.0.0/16")
	seed.Template(t, gdb, "debian-small")
	seed.Snippet(t, gdb, "debian-disk")

	found := f.find("debian")
	check.Equal(t, "machines", found.Machines.Count, 0)
	check.Equal(t, "groups", found.Groups.First[0].Name, "Debian servers")
	check.Equal(t, "who is in it", len(found.Groups.First[0].Machines), 1)
	check.Equal(t, "networks", found.Networks.First[0].Name, "Debian lab")
	check.Equal(t, "boot entries", found.BootEntries.First[0].Name, "Debian 13")
	check.Equal(t, "templates", found.Templates.First[0].Name, "debian-small")
	check.Equal(t, "snippets", found.Snippets.First[0].Name, "debian-disk")

	check.Equal(t, "an entry by what it is called in its addresses", f.find("trixie").BootEntries.Count, 1)
	check.Equal(t, "a network by a part of it", f.find("10.30.0").Networks.First[0].Name, "Office")
	check.Equal(t, "a network by an address in it that nobody has", f.find("10.30.7.7").Networks.First[0].Name, "Office")
	check.Equal(t, "and only that one", f.find("10.30.7.7").Networks.Count, 1)
}

func TestATemplateIsFoundWithWhoseInstallerReadsIt(t *testing.T) {
	t.Parallel()
	gdb, f := start(t)
	seed.Template(t, gdb, "answers-1", func(m *models.Template) { m.Starter = "debian-preseed" })
	used := seed.Template(t, gdb, "answers-2")
	seed.Entry(t, gdb, "Rocky Linux 9", func(e *models.BootEntry) { e.Icon, e.TemplateID = "rocky", &used.ID })
	seed.Template(t, gdb, "answers-3")
	var all []string
	for _, one := range f.find("answers").Templates.First {
		all = append(all, one.Name+" "+one.System)
	}
	check.Equal(t, "the templates", all, []string{"answers-1 debian", "answers-2 rocky", "answers-3 "})
}

func TestAFaultOfTheDatabaseIsSaid(t *testing.T) {
	t.Parallel()
	gdb, f := start(t)
	seed.Group(t, gdb, "Web servers")
	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		_, err := f.For(t.Context(), "web")
		return err
	})
}
