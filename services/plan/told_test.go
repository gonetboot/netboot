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
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func TestWhatEachMachineHasOfWhatAFileAsksFor(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	const proxy = "http://proxy.example:3128"
	_ = check.Must[map[string]string](t)(defaults.New(gdb, testsupport.Logger()).Change(t.Context(), map[string]*string{"timezone": new("UTC"), "proxy": new(proxy)}))
	seed.Network(t, gdb, "Servers", "10.20.0.0/24", func(n *models.Network) {
		n.Gateway, n.NameServers = seed.IP("10.20.0.1"), []string{"10.20.0.53", "10.20.0.54"}
	})
	answers, others := seed.Template(t, gdb, "debian-preseed"), seed.Template(t, gdb, "ours")
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) {
		e.TemplateID, e.Variables = &answers.ID, map[string]string{"filesystem": "xfs"}
	})
	web := seed.Group(t, gdb, "Web servers", func(g *models.Group) {
		g.BootEntryID, g.Variables = &debian.ID, map[string]string{"timezone": "Europe/Berlin"}
	})
	seed.Machine(t, gdb, "web10", in(web), seed.On("eno1", "", "10.20.0.10"))
	seed.Machine(t, gdb, "web2", in(web), func(m *models.Machine) { m.Variables = map[string]string{"timezone": "Asia/Tokyo", "proxy": ""} })
	seed.Machine(t, gdb, "bench", boots(debian))
	seed.Machine(t, gdb, "else", in(web), func(m *models.Machine) { m.TemplateID = &others.ID })
	seed.Machine(t, gdb, "idle")

	all := check.Must[map[string][]plan.Told](t)(plan.New(gdb).Told(t.Context(), answers.ID))
	check.Equal(t, "the time zone", all["timezone"], []plan.Told{
		{Value: "UTC", From: variables.FromServer, Machines: []string{"bench"}},
		{Value: "Asia/Tokyo", From: variables.FromMachine, Machines: []string{"web2"}},
		{Value: "Europe/Berlin", From: variables.FromGroup, Of: "Web servers", Machines: []string{"web10"}},
	})
	check.Equal(t, "the proxy, which one goes without", all["proxy"], []plan.Told{
		{Value: proxy, From: variables.FromServer, Machines: []string{"bench", "web10"}}, {From: variables.FromMachine, Machines: []string{"web2"}},
	})
	check.Equal(t, "the file system", all["filesystem"], []plan.Told{{Value: "xfs", From: variables.FromBootEntry, Of: "Debian 13", Machines: []string{"bench", "web2", "web10"}}})
	check.Equal(t, "their names", all["hostname"][2], plan.Told{Value: "web10", From: plan.FromNetboot, Machines: []string{"web10"}})
	check.Equal(t, "an address", all["primary.ip_address"], []plan.Told{{Value: "10.20.0.10", From: plan.FromNetboot, Machines: []string{"web10"}}})
	check.Equal(t, "name servers", all["name_servers"], []plan.Told{{Value: "10.20.0.53 10.20.0.54", From: plan.FromNetboot, Machines: []string{"web10"}}})
	check.Equal(t, "what none has", all["disk"], []plan.Told(nil))
	check.Equal(t, "of a file that nothing gets", len(check.Must[map[string][]plan.Told](t)(plan.New(gdb).Told(t.Context(), 99))), 0)
}

// A page has no room for the addresses of a thousand machines, but who of them has a time zone of
// its own has to be right.
func TestOfManyMachinesOnlyWhatIsSetIsToldOfAll(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	answers := seed.Template(t, gdb, "debian-preseed")
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.TemplateID, e.Variables = &answers.ID, map[string]string{"locale": "C"} })
	for i := range 25 {
		seed.Machine(t, gdb, fmt.Sprintf("web%02d", i), boots(debian))
	}
	all := check.Must[map[string][]plan.Told](t)(plan.New(gdb).Told(t.Context(), answers.ID))
	check.Equal(t, "who has a language", len(all["locale"][0].Machines), 25)
	check.Equal(t, "whose names are told", len(all["hostname"]), 20)

	faults := testsupport.FaultsIn(t, gdb)
	faults.Each(t, func() error {
		_, err := plan.New(gdb).Told(t.Context(), answers.ID)
		return err
	})
}
