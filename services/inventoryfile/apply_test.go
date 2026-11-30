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

package inventoryfile_test

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/inventoryfile"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	options  = inventoryfile.Options
	report   = inventoryfile.Report
	template = inventoryfile.Template
	snippet  = inventoryfile.Snippet
)

var (
	starters = sync.OnceValues(library.Load)
	systems  = sync.OnceValues(func() (*catalogue.Catalogue, error) {
		return catalogue.Load(filepath.Join(os.TempDir(), "there-is-no-such-folder"), slog.New(slog.DiscardHandler))
	})
)

// server is one that has been started once, and what applies files to it.
type server struct {
	*inventoryfile.Service
	t  *testing.T
	db *gorm.DB
}

// itself is the address of the server.
const itself = "192.0.2.250"

func start(t *testing.T) *server {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	files := check.Must[*library.Library](t)(starters())
	check.OK(t, templates.New(gdb, testsupport.Logger(), files).Bring(t.Context()))
	own := func() []netip.Addr { return []netip.Addr{seed.IP(itself).Addr} }
	known := check.Must[*catalogue.Catalogue](t)(systems())
	return &server{Service: inventoryfile.New(gdb, testsupport.Logger(), files, known, own), t: t, db: gdb}
}

func (s *server) exported() *file {
	s.t.Helper()
	return check.Must[*file](s.t)(s.Export(s.t.Context()))
}

func (s *server) applied(f *file, o options) *report {
	s.t.Helper()
	r, err := s.Apply(s.t.Context(), f, o)
	if err != nil {
		s.t.Fatalf("this cannot be applied: %v\n%s", err, written(s.t, f))
	}
	return r
}

// refused is why a file cannot be applied, of which nothing may have been done.
func (s *server) refused(f *file, o options) error {
	s.t.Helper()
	was := s.exported()
	_, err := s.Apply(s.t.Context(), f, o)
	if err == nil {
		s.t.Fatalf("this was applied:\n%s", written(s.t, f))
	}
	check.Equal(s.t, "what there is after a file that was refused", written(s.t, s.exported()), written(s.t, was))
	return err
}

// did is the first lines of a report, which say what was done.
func did(r *report) string {
	changes, _, _ := strings.Cut(r.String(), "\n\n")
	return changes
}

// some is as many of these as chance has it, and no more than most.
func some(r *rand.Rand, most int, from ...string) []string {
	r.Shuffle(len(from), func(i, j int) { from[i], from[j] = from[j], from[i] })
	return from[:r.IntN(min(most, len(from))+1)]
}

// random is an inventory of things that get in each other's way: there are fewer names,
// addresses and networks than what wants them.
func random(r *rand.Rand) *file {
	f := &file{
		Version: inventoryfile.Version, InstallDefaults: texts{}, Networks: []subnet{}, Snippets: []snippet{}, Templates: []template{},
		BootEntries: []entry{}, Groups: []group{}, Machines: []kit{},
	}
	chance := func(n int) bool { return r.IntN(n) == 0 }
	pick := func(from ...string) string { return from[r.IntN(len(from))] }
	// called is some names, a few of them in capitals. What has one is the same thing as before.
	called := func(most int, from ...string) []string {
		all := some(r, most, from...)
		for i, name := range all {
			if chance(4) {
				all[i] = strings.ToUpper(name)
			}
		}
		return all
	}
	variables := func() texts {
		all := texts{}
		for _, name := range some(r, 2, "colour", "role", "motd") {
			all[name] = pick("", "a", "b\nc")
		}
		if len(all) == 0 {
			return nil
		}
		return all
	}
	if all := variables(); all != nil {
		f.InstallDefaults = all
	}

	// Of these no two overlap that are chosen together, though many do with those of another one.
	nets := [][]string{
		{"198.51.100.0/24", "203.0.113.0/24"}, {"198.51.100.0/25", "198.51.100.128/25"},
		{"203.0.113.0/26", "198.51.100.0/24"}, {"192.0.2.0/24", "203.0.113.0/24"},
	}[r.IntN(4)]
	for i, name := range called(2, "lab", "office", "Lab 2") {
		on := subnet{Name: name, Subnet: nets[i], Comment: pick("", "a comment")}
		if first := netip.MustParsePrefix(nets[i]).Addr().Next(); chance(2) {
			on.Gateway, on.NameServers, on.Domain = first.String(), []string{first.Next().String()}, "lab.example"
			on.RangeFrom, on.RangeTo = first.Next().String(), first.Next().Next().String()
		}
		f.Networks = append(f.Networks, on)
	}

	for _, name := range called(2, "Say hello", "say-more", "network-of-ours") {
		one := snippet{Name: name, Format: models.FormatAny, Body: pick("a\n", "b\n")}
		if len(f.Snippets) > 0 && chance(2) {
			one.Body += `{% include "` + f.Snippets[0].Name + `" %}`
		}
		f.Snippets = append(f.Snippets, one)
	}
	for _, name := range called(3, "Ours", "Theirs", "Another") {
		one := template{Name: name, Format: models.FormatPreseed, Body: pick("one\n", "two\n")}
		if len(f.Snippets) > 0 && chance(2) {
			one.Body += `{% include "` + names.Slug(f.Snippets[0].Name) + `" %}`
		}
		f.Templates = append(f.Templates, one)
	}
	slugs := some(r, 9, "one", "two", "three")
	for _, name := range called(3, "Debian", "Rocky", "Rescue") {
		one := entry{
			Name: name, Slug: names.Slug(name), Icon: "other", Method: models.MethodLinux, Arch: models.ArchX8664, Variables: variables(),
			Kernel: "http://server.example/" + pick("a", "b"),
		}
		if len(slugs) > 0 {
			one.Slug, slugs = slugs[0], slugs[1:]
		}
		// Most boot entries have a starter file, which is not in the file that they are in.
		if chance(3) {
			one.Template = pick("debian-preseed", "ubuntu-autoinstall")
		} else if len(f.Templates) > 0 && chance(2) {
			one.Template = f.Templates[r.IntN(len(f.Templates))].Name
		}
		f.BootEntries = append(f.BootEntries, one)
	}
	boots := func() string {
		if len(f.BootEntries) == 0 || chance(3) {
			return ""
		}
		return f.BootEntries[r.IntN(len(f.BootEntries))].Name
	}
	answers := func() string {
		if len(f.Templates) == 0 || chance(2) {
			return pick("", "", "debian-preseed")
		}
		return f.Templates[r.IntN(len(f.Templates))].Name
	}
	for _, name := range called(2, "web", "db", "Spare") {
		f.Groups = append(f.Groups, group{Name: name, BootEntry: boots(), Template: answers(), Variables: variables(), Paused: chance(3)})
	}

	macs := some(r, 9, "01", "02", "03", "04", "05", "06", "07", "08", "09")
	hosts := some(r, 9, "10", "11", "12", "13", "14", "15", "16", "17", "18")
	for _, name := range called(4, "web01", "web02", "db01", "db02", "spare") {
		one := kit{
			Name: name, Stage: models.StageProduction, BootEntry: boots(), Template: answers(), Variables: variables(), Comment: pick("", "here"),
		}
		if len(f.Groups) > 0 && chance(2) {
			one.Group = f.Groups[r.IntN(len(f.Groups))].Name
		}
		cards := append(some(r, 1, "eno2"), "eno1")
		for _, name := range cards {
			c := card{Name: name, Primary: len(cards) > 1 && name == "eno1"}
			if len(macs) > 0 {
				c.MAC, macs = "52:54:00:00:00:"+macs[0], macs[1:]
			}
			if len(hosts) > 0 {
				// The second half of a network begins at 128.
				net, half := nets[r.IntN(2)], ""
				if strings.HasSuffix(net, "128/25") {
					half = "1"
					hosts[0] = strings.Replace(hosts[0], "1", "3", 1)
				}
				c.Address, hosts = net[:strings.LastIndex(net, ".")+1]+half+hosts[0], hosts[1:]
				c.Fixed = chance(2) && slices.ContainsFunc(f.Networks, func(on subnet) bool { return on.Subnet == net })
			}
			one.Interfaces = append(one.Interfaces, c)
		}
		slices.SortFunc(one.Interfaces, func(a, b card) int { return cmp.Compare(a.Name, b.Name) })
		f.Machines = append(f.Machines, one)
	}

	byName(f.Networks, func(n subnet) string { return n.Name })
	byName(f.Snippets, func(s snippet) string { return s.Name })
	byName(f.Templates, func(t template) string { return t.Name })
	byName(f.BootEntries, func(e entry) string { return e.Name })
	byName(f.Groups, func(g group) string { return g.Name })
	byName(f.Machines, func(m kit) string { return m.Name })
	return f
}

func byName[T any](all []T, name func(T) string) {
	slices.SortFunc(all, func(a, b T) int { return names.Compare(name(a), name(b)) })
}

// Whatever a server had, it has what the file says afterwards, and then there is nothing left
// to change.
func TestAnyInventoryCanBecomeAnyOther(t *testing.T) {
	t.Parallel()
	s := start(t)
	r := rand.New(rand.NewPCG(20001224, 3)) //nolint:gosec // the same each time
	all := options{Prune: true, Install: true}
	was := s.exported()
	for run := range 30 {
		want := random(r)
		dry, err := s.Apply(t.Context(), want, options{Prune: true, Install: true, DryRun: true})
		if err != nil {
			t.Fatalf("run %d: %v\nit was\n%s\nand is to be\n%s", run, err, written(t, was), written(t, want))
		}
		if now := s.exported(); !reflect.DeepEqual(was, now) {
			t.Fatalf("run %d: a dry run changed\n%s\nto\n%s", run, written(t, was), written(t, now))
		}
		done := s.applied(want, all)
		if dry.DryRun = false; !reflect.DeepEqual(dry, done) {
			t.Fatalf("run %d: the dry run said\n%s\nand it did\n%s", run, dry, done)
		}
		is := s.exported()
		if !reflect.DeepEqual(is, want) {
			t.Fatalf("run %d: from\n%s\nit is\n%s\nand was to be\n%s\n%s", run, written(t, was), written(t, is), written(t, want), done)
		}
		if again := s.applied(want, all); again.Changes != nil {
			t.Fatalf("run %d: applied again it did\n%s", run, again)
		}
		was = is
	}
}

// There are two inventories in testdata, with something awkward in every corner. Whatever is in
// one is another way in the other.
func TestEverythingGoesFromOneServerToAnother(t *testing.T) {
	t.Parallel()
	one, other := kept(t, "one.yaml"), kept(t, "other.yaml")
	s := start(t)
	for _, text := range []string{one, other, one} {
		dry := check.Must[*report](t)(s.Apply(t.Context(), parsed(t, text), options{DryRun: true, Prune: true, Install: true}))
		done := s.applied(parsed(t, text), options{Prune: true, Install: true})
		dry.DryRun = false
		check.Equal(t, "what a dry run said", dry.String(), done.String())
		check.Equal(t, "what is here", written(t, s.exported()), text)
	}
}

func kept(t *testing.T, name string) string {
	t.Helper()
	return string(check.Must[[]byte](t)(os.ReadFile(filepath.Join("testdata", name))))
}

func parsed(t *testing.T, text string) *file {
	t.Helper()
	return check.Must[*file](t)(inventoryfile.Read(strings.NewReader(text)))
}

// What a file does not carry over would go unnoticed if the two said the same of it.
func TestTheTwoInventoriesDifferInEverything(t *testing.T) {
	t.Parallel()
	differs := map[string]bool{}
	var compare func(a, b reflect.Value)
	compare = func(a, b reflect.Value) {
		for field, x := range a.Fields() {
			name, y := a.Type().Name()+"."+field.Name, b.FieldByIndex(field.Index)
			if x.Kind() != reflect.Slice || x.Type().Elem().Kind() != reflect.Struct {
				both := x.Kind() == reflect.Bool || !x.IsZero() && !y.IsZero()
				differs[name] = differs[name] || both && !reflect.DeepEqual(x.Interface(), y.Interface())
				continue
			}
			for _, this := range x.Seq2() {
				for _, that := range y.Seq2() {
					if slug := func(v reflect.Value) string { return names.Slug(v.FieldByName("Name").String()) }; slug(this) == slug(that) {
						differs[name] = true
						compare(this, that)
					}
				}
			}
		}
	}
	compare(reflect.ValueOf(*parsed(t, kept(t, "one.yaml"))), reflect.ValueOf(*parsed(t, kept(t, "other.yaml"))))
	delete(differs, "File.Version")
	delete(differs, "Interface.Name") // which is what an interface is known by
	check.True(t, "there are fields", len(differs) > 50)
	for name, so := range differs {
		check.True(t, name+" is another one in each", so)
	}
}

// What a server has and a file does not is lost on the way to another server. So each column is
// in a file by the name that the API has for it, or here among those that say something of one
// server only.
func TestEveryColumnIsInAFileOrLeftOutOnPurpose(t *testing.T) {
	t.Parallel()
	for _, of := range []struct {
		row, file any
		left      string
	}{
		{models.Network{}, subnet{}, ""},
		{models.Snippet{}, snippet{}, "starter"},
		{models.Template{}, template{}, "starter"},
		{models.BootEntry{}, entry{}, ""},
		{models.Group{}, group{}, ""},
		{models.Machine{}, kit{}, "next_boot token bootloader_at last_boot_at"},
		{models.Interface{}, card{}, "machine_id"},
	} {
		in := strings.Fields("id created_at updated_at " + of.left)
		for field := range reflect.TypeOf(of.file).Fields() {
			in = append(in, field.Tag.Get("yaml"))
		}
		for field := range reflect.TypeOf(of.row).Fields() {
			column, _, _ := strings.Cut(strings.TrimPrefix(field.Tag.Get("gorm"), "column:"), ";")
			if strings.HasPrefix(column, "foreignKey:") {
				continue // It is something else, which has an ID in another column.
			}
			column = strings.TrimSuffix(strings.TrimPrefix(column, "is_"), "_id")
			check.True(t, fmt.Sprintf("%T has %s, and a file does", of.row, column), slices.Contains(in, column) || slices.Contains(in, column+"_id"))
		}
	}
}

// Every server has the starter files, so only those are in a file that somebody has changed.
func TestStarterFilesAreLeftOutUntilTheyAreChanged(t *testing.T) {
	t.Parallel()
	s := start(t)
	f := s.exported()
	check.Equal(t, "the files of a new server", []int{len(f.Templates), len(f.Snippets)}, []int{0, 0})
	check.True(t, "it says that there are none", f.Templates != nil && f.Snippets != nil)

	// What uses one says which.
	files := check.Must[*library.Library](t)(starters())
	for _, starter := range files.Starters {
		f.BootEntries = append(f.BootEntries, entry{Name: "With " + starter.Name, Arch: models.ArchX8664, Method: models.MethodImage, Template: starter.Name})
	}
	s.applied(f, options{})
	for i, one := range s.exported().BootEntries {
		check.Equal(t, "what "+one.Name+" uses", "With "+one.Template, s.exported().BootEntries[i].Name)
	}

	change := func(row any, name, column, value string) {
		check.OK(t, s.db.Model(row).Where("name = ?", name).Update(column, value).Error)
	}
	body, name, comment := files.Starters[0].Name, files.Starters[1].Name, files.Snippets[0].Name
	change(&models.Template{}, body, "body", "mine\n")
	change(&models.Template{}, name, "name", strings.ToUpper(name))
	change(&models.Snippet{}, comment, "comment", "mine")
	f = s.exported()
	check.Equal(t, "the files that were changed", []int{len(f.Templates), len(f.Snippets)}, []int{2, 1})

	// On another server they are the starter files there, and not some more.
	other := start(t)
	r := other.applied(f, options{Prune: true})
	check.Equal(t, "what was done", []int{len(r.Changes), r.Same}, []int{3 + len(files.Starters), 0})
	check.Equal(t, "what is there", written(t, other.exported()), written(t, f))

	// A file that has none of them says nothing about them. They stay, and that is said.
	f.Templates, f.Snippets = []template{}, []snippet{}
	r = other.applied(f, options{Prune: true})
	check.Equal(t, "what was done", []int{len(r.Changes), r.Same}, []int{0, len(files.Starters)})
	check.Equal(t, "what is said of them", r.Starters, []string{"snippet " + comment, "template " + body, "template " + strings.ToUpper(name)})
}

// Not even the time changes at which something was last changed.
func TestApplyingWhatIsHereWritesNothing(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(parsed(t, kept(t, "one.yaml")), options{Install: true})
	rows := func() (all []string) {
		for _, table := range []string{"networks", "snippets", "templates", "boot_entries", "machine_groups", "machines", "interfaces", "events", "settings"} {
			var rows []map[string]any
			check.OK(t, s.db.Table(table).Find(&rows).Error)
			for _, row := range rows {
				all = append(all, fmt.Sprint(table, row))
			}
		}
		slices.Sort(all)
		return all
	}
	was := rows()

	// The same in other words is the same.
	loosely := s.exported()
	loosely.Networks[0].Subnet = " 198.51.100.7/25"
	loosely.Networks[0].NameServers = append(loosely.Networks[0].NameServers, "")
	loosely.Snippets[0].Comment += "\n"
	loosely.Templates[0].Name += " "
	loosely.BootEntries[2].Slug = ""
	loosely.BootEntries[2].Image = "/not/of/this/method"
	loosely.BootEntries[3].Script += "\r\n"
	loosely.Groups[1].Cmdline += " "
	loosely.Groups[1].BootEntry = "debian 13"
	loosely.Machines[1].Group = "HELD"
	loosely.Machines[1].Interfaces[0].Name = ""
	loosely.Machines[2].Interfaces[0].MAC = "5254.0012.3456"
	loosely.Machines[2].Interfaces[0].Address = "::ffff:198.51.100.21"
	slices.Reverse(loosely.Machines[2].Interfaces)
	loosely.Machines[0].Interfaces = nil
	loosely.Machines[0].Stage = ""
	for _, f := range []*file{s.exported(), loosely} {
		for _, o := range []options{{}, {Prune: true}, {Install: true}, {DryRun: true}} {
			r := s.applied(f, o)
			check.Equal(t, "what was done, and how many are the same", []int{len(r.Changes), r.Same}, []int{0, 16})
		}
	}
	check.Equal(t, "the rows", rows(), was)
}

func TestAFileWrittenByHandSettles(t *testing.T) {
	t.Parallel()
	s := start(t)
	f := read(t, `
networks:
  - {name: " lab ", subnet: 198.51.100.7/24, gateway: 198.51.100.1 , name_servers: ["", 198.51.100.53]}
boot_entries:
  - {name: Debian 13, arch: x86_64, method: linux, kernel: /media/debian/linux}
groups:
  - {name: web, boot_entry: debian-13, variables: {}, cmdline: " quiet "}
machines:
  - name: web01
    group: WEB
    interfaces:
      - {name: " eth1", mac: 52-54-00-AA-BB-CC, address: "::ffff:198.51.100.8", primary: yes}
      - {name: eth0, mac: 525400aabbcd, ipv6_address: "2001:DB8:0::1"}
  - name: web02
  - name: web03
    interfaces: [{address: 198.51.100.9}]
`)
	s.applied(f, options{})
	check.Equal(t, "how much is done a second time", len(s.applied(f, options{Prune: true}).Changes), 0)
	want := read(t, `
install_defaults: {}
snippets: []
templates: []
networks:
  - {name: lab, subnet: 198.51.100.0/24, gateway: 198.51.100.1, name_servers: [198.51.100.53]}
boot_entries:
  - {name: Debian 13, slug: debian-13, icon: other, arch: x86_64, method: linux, kernel: /media/debian/linux}
groups:
  - {name: web, boot_entry: Debian 13, cmdline: quiet}
machines:
  - name: web01
    group: web
    stage: production
    interfaces:
      - {name: eth0, mac: "52:54:00:aa:bb:cd", ipv6_address: "2001:db8::1", ipv6_prefix: 64}
      - {name: eth1, mac: "52:54:00:aa:bb:cc", address: 198.51.100.8, primary: true}
  - name: web02
    stage: production
    interfaces: [{name: eth0}]
  - name: web03
    stage: production
    interfaces: [{name: eth0, address: 198.51.100.9}]
`)
	check.Equal(t, "what is here", written(t, s.exported()), written(t, want))
}

func TestMachinesCanHaveEachOthersAddresses(t *testing.T) {
	t.Parallel()
	s := start(t)
	of := func(a, b string) *file {
		return read(t, fmt.Sprintf(`
machines:
  - {name: web01, interfaces: [{name: eth0, mac: "52:54:00:00:00:%[1]s", address: 198.51.100.%[1]s, ipv6_address: "2001:db8::%[1]s"}]}
  - {name: web02, interfaces: [{name: eth0, mac: "52:54:00:00:00:%[2]s", address: 198.51.100.%[2]s, ipv6_address: "2001:db8::%[2]s"}]}
`, a, b))
	}
	s.applied(of("11", "12"), options{})
	check.Equal(t, "what was done", did(s.applied(of("12", "11"), options{})),
		`changed machine web01: interfaces.eth0.mac, interfaces.eth0.address, interfaces.eth0.ipv6_address
changed machine web02: interfaces.eth0.mac, interfaces.eth0.address, interfaces.eth0.ipv6_address`)
}

func TestANetworkMovesWithWhatIsOnIt(t *testing.T) {
	t.Parallel()
	s := start(t)
	of := func(net string) *file {
		return read(t, fmt.Sprintf(`
networks: [{name: lab, subnet: %[1]s.0/24, gateway: %[1]s.1}]
machines: [{name: web01, interfaces: [{name: eth0, address: %[1]s.7, fixed: true}]}]
`, net))
	}
	s.applied(of("198.51.100"), options{})
	check.Equal(t, "what was done", did(s.applied(of("203.0.113"), options{})),
		"changed network lab: subnet, gateway\nchanged machine web01: interfaces.eth0.address")

	// By itself it would leave them behind, which it does not do on its own page either.
	f := of("198.51.100")
	f.Machines = nil
	check.Fails(t, s.refused(f, options{Prune: true}), "network lab, subnet: This would leave web01 off the network.")
	f.Networks = []subnet{}
	check.Fails(t, s.refused(f, options{Prune: true}), "network lab: lab still has web01 on it.")
}

func TestNetworksCanChangePlaces(t *testing.T) {
	t.Parallel()
	s := start(t)
	of := func(a, b, c string) *file {
		return read(t, fmt.Sprintf(`
networks:
  - {name: a, subnet: %[1]s.0/24, gateway: %[1]s.1, range_from: %[1]s.5, range_to: %[1]s.9}
  - {name: b, subnet: %[2]s.0/24}
  - {name: c, subnet: %[3]s.0/24}
`, a, b, c))
	}
	s.applied(of("192.0.2", "198.51.100", "203.0.113"), options{})
	check.Equal(t, "what was done", did(s.applied(of("198.51.100", "203.0.113", "192.0.2"), options{})),
		"changed network a: subnet, gateway, range_from, range_to\nchanged network b: subnet\nchanged network c: subnet")

	// Not with a machine on one that nothing is said about.
	s.applied(read(t, "machines: [{name: web01, interfaces: [{name: eth0, address: 192.0.2.7}]}]\n"), options{})
	check.Fails(t, s.refused(of("203.0.113", "192.0.2", "198.51.100"), options{}), "network c, subnet: This would leave web01 off the network.")
}

// An address that is not fixed can be on no network at all, if that is what the file says.
func TestAMachineCanStayWhereItsNetworkWas(t *testing.T) {
	t.Parallel()
	s := start(t)
	of := func(networks string) *file {
		return read(t, "networks: "+networks+"\nmachines: [{name: web01, interfaces: [{name: eth0, address: 198.51.100.7}]}]\n")
	}
	s.applied(of("[{name: lab, subnet: 198.51.100.0/24}]"), options{})
	check.Equal(t, "what was done", did(s.applied(of("[{name: lab, subnet: 203.0.113.0/24}]"), options{})), "changed network lab: subnet")
	s.applied(of("[{name: lab, subnet: 198.51.100.0/24}]"), options{})
	check.Equal(t, "what was done", did(s.applied(of("[]"), options{Prune: true})), "removed network lab")
	check.Equal(t, "its address", s.exported().Machines[0].Interfaces[0].Address, "198.51.100.7")
}

// Somebody has an address of it that no file knows about, and would lose that to somebody else.
func TestANetworkThatGrowsKeepsWhatItHasGivenOut(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(read(t, "networks: [{name: a, subnet: 198.51.100.0/25}, {name: b, subnet: 198.51.100.128/25}]\n"), options{})
	var a models.Network
	check.OK(t, s.db.Where("name = ?", "a").Take(&a).Error)
	seed.Lease(t, s.db, &a, "198.51.100.40", "52:54:00:00:00:40")
	check.Equal(t, "what was done", did(s.applied(read(t, "networks: [{name: a, subnet: 198.51.100.0/24}, {name: b, subnet: 203.0.113.0/24}]\n"), options{})),
		"changed network a: subnet\nchanged network b: subnet")
	var leases int64
	check.OK(t, s.db.Model(&models.Lease{}).Count(&leases).Error)
	check.Equal(t, "how many leases there are", leases, int64(1))
}

// A machine makes room for whatever the file has where it was.
func TestAGatewayCanGetTheAddressOfAMachine(t *testing.T) {
	t.Parallel()
	s := start(t)
	of := func(gateway, web01 string) *file {
		return read(t, fmt.Sprintf(`
networks: [{name: lab, subnet: 198.51.100.0/24, gateway: 198.51.100.%s}]
machines: [{name: web01, interfaces: [{name: eth0, address: 198.51.100.%s}]}]
`, gateway, web01))
	}
	s.applied(of("1", "7"), options{})
	check.Equal(t, "what was done", did(s.applied(of("7", "1"), options{})),
		"changed network lab: gateway\nchanged machine web01: interfaces.eth0.address")
}

// It is the same thing with another name, with whatever else is known of it here.
func TestAThingIsKnownByMoreThanItsName(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(read(t, `
networks: [{name: lab, subnet: 198.51.100.0/24}]
boot_entries: [{name: Debian, slug: debian-13, arch: x86_64, method: iso}]
groups: [{name: web servers}]
machines: [{name: web 01, group: web servers, boot_entry: Debian}]
`), options{})
	is := func() []any {
		var net models.Network
		var boots models.BootEntry
		var in models.Group
		var machine models.Machine
		check.OK(t, s.db.Take(&net).Error)
		check.OK(t, s.db.Take(&boots).Error)
		check.OK(t, s.db.Take(&in).Error)
		check.OK(t, s.db.Take(&machine).Error)
		return []any{net.ID, boots.ID, in.ID, machine.ID, machine.Token}
	}
	was := is()
	r := s.applied(read(t, `
networks: [{name: Office, subnet: 198.51.100.9/24}]
boot_entries: [{name: Debian 13, slug: debian-13, arch: x86_64, method: iso}]
groups: [{name: Web Servers}]
machines: [{name: Web-01, group: Web Servers, boot_entry: Debian 13}]
`), options{Prune: true})
	check.Equal(t, "what was done", did(r), `changed network Office, which was lab: name
changed boot entry Debian 13, which was Debian: name
changed group Web Servers, which was web servers: name
changed machine Web-01, which was web 01: name`)
	check.Equal(t, "which they are", is(), was)
}

// Which of two is meant is not guessed.
func TestWhatCouldBeEitherIsNeither(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(read(t, "groups: [{name: Büro 1}, {name: Bäro 1}]\n"), options{})
	check.Fails(t, s.refused(read(t, "machines: [{name: a, group: b ro 1}]\n"), options{}), "machine a, group: There is no group called b ro 1.")
	check.Equal(t, "what was done", did(s.applied(read(t, "groups: [{name: b ro 1}]\n"), options{})), "added group b ro 1")
}

func TestOnlyWhatAFileIsAboutIsRemoved(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(parsed(t, kept(t, "one.yaml")), options{Install: true})
	want := s.exported()
	parts := "networks: []\ngroups: []\nmachines: []\nsnippets:\n"
	r := s.applied(read(t, parts), options{})
	check.Equal(t, "how much was done without being asked", len(r.Changes), 0)
	check.Equal(t, "what is said to be here", len(r.Left), 7)
	check.Equal(t, "what is here", written(t, s.exported()), written(t, want))

	check.Equal(t, "what was done", did(s.applied(read(t, parts), options{Prune: true})), `removed network Lab: 2nd floor
removed network Storage
removed group Held
removed group Web servers
removed machine 0755
removed machine db01
removed machine web 01`)
	want.Networks, want.Groups, want.Machines = []subnet{}, []group{}, []kit{}
	check.Equal(t, "what is here", written(t, s.exported()), written(t, want))

	s.applied(read(t, "install_defaults: {}\ntemplates: []\nsnippets: []\nboot_entries: []\n"), options{Prune: true})
	want.InstallDefaults, want.BootEntries, want.Templates, want.Snippets = texts{}, []entry{}, []template{}, []snippet{}
	check.Equal(t, "what is here", written(t, s.exported()), written(t, want))
	var starters int64
	check.OK(t, s.db.Model(&models.Template{}).Count(&starters).Error)
	check.True(t, "the starter files are here still", starters > 5)
}

func TestWhatIsInUseIsNotRemoved(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(parsed(t, kept(t, "one.yaml")), options{Install: true})
	for parts, want := range map[string]string{
		"groups: []\n":       "group Web servers: web 01 is still in it.",
		"boot_entries: []\n": "boot entry Debian 13: It is still set for the group Web servers and the machine web 01.",
		"templates: []\n":    "template Ours: It is still chosen for the boot entry Debian 13, the group Web servers and the machine web 01.",
		"snippets: []\n":     "snippet Say hello: Ours still needs it.",
		"networks: []\n":     "network Lab: 2nd floor: Lab: 2nd floor still has web 01 on it.",
	} {
		check.Fails(t, s.refused(read(t, parts), options{Prune: true}), want)
	}
}

func TestAllThatIsWrongIsSaidAtOnce(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(read(t, `
networks: [{name: here, subnet: 192.0.2.0/24, gateway: 192.0.2.1}]
machines: [{name: old, interfaces: [{mac: "52:54:00:00:00:09"}]}]
`), options{})
	for _, of := range []struct{ parts, want string }{
		{`
networks: [{name: a, subnet: 198.51.100.0/24}, {name: b, subnet: 198.51.100.128/25, mtu: 1}, {name: c, subnet: x}, {subnet: 203.0.113.0/24}]
snippets: [{name: a, format: none}]
templates: [{name: "a\e", format: any}]
boot_entries: [{name: a, slug: A, arch: x86_64, method: ipxe, script: exit, template: none}, {name: b}]
groups: [{name: a, boot_entry: none, variables: {1: a}}]
install_defaults: {disk: a b, "1": b}
`, `network b, mtu: An MTU is from 68 to 65535. Without one, machines are told none.
network b, subnet: This overlaps a, which is 198.51.100.0/24. No address can be on two networks.
network c, subnet: Write the first address and the size of the whole, such as 10.20.0.0/24.
network without a name, name: It needs a name.
snippet a, format: There is no such format. It can be one of any, preseed, kickstart, cloud-init, autoyast, unattend, ignition, other.
template "a\x1b", format: There is no such format. It can be one of preseed, kickstart, cloud-init, autoyast, unattend, ignition, other.
template "a\x1b", name: This has a character in it that cannot be seen.
boot entry a, template: There is no template called none.
boot entry a, script: It has to begin with #!ipxe, or iPXE does not take it for a script.
boot entry a, slug: This takes small letters, digits, dots, hyphens and underscores, such as a.
boot entry b, arch: This has to be x86_64, aarch64, i386 or arm.
boot entry b, method: This has to be linux, wimboot, iso or ipxe.
group a, boot_entry: There is no boot entry called none.
group a, variables: “1” can’t be the name of a variable. It takes letters, digits and underscores, and a letter first.
install defaults, 1: “1” can’t be the name of a variable. It takes letters, digits and underscores, and a letter first.
install defaults, disk: disk is the name of a disk, such as /dev/sda or one under /dev/disk/by-id.`},
		// What is said of a thing is not said again of whatever names it.
		{`
templates: [{name: a, format: none}]
boot_entries: [{name: a, template: a, arch: x86_64, method: iso}, {name: b, arch: vax, method: iso}]
groups: [{name: a, boot_entry: B, cmdline: "a\nb\e"}]
machines: [{name: a, group: A, boot_entry: b}, {name: b, group: a, boot_entry: c}]
`, `template a, format: There is no such format. It can be one of preseed, kickstart, cloud-init, autoyast, unattend, ignition, other.
boot entry b, arch: This has to be x86_64, aarch64, i386 or arm.
group a, cmdline: This has a character in it that cannot be seen.
machine b, boot_entry: There is no boot entry called c.`},
		{`
machines:
  - {name: a, interfaces: [{name: eth0, mac: "1", vlan: 9999}, {address: 1.2.3}]}
  - {name: b, stage: none, interfaces: []}
  - {name: c, interfaces: [{address: 198.51.100.7}]}
  - {name: d, interfaces: [{address: 198.51.100.7, mac: "52:54:00:00:00:09"}]}
  - {name: e, interfaces: [{address: 198.51.100.8, fixed: yes}]}
  - {name: router, interfaces: [{address: 192.0.2.1}]}
  - {name: itself, interfaces: [{address: 192.0.2.250}]}
  - {name: E}
`, `machine a, interfaces: Say which of them is the primary one, that it boots over.
machine a, interfaces.2.address: An address is four numbers up to 255, such as 10.20.0.21.
machine a, interfaces.2.name: It needs a name, which is what the installed system calls it, such as eno1.
machine a, interfaces.eth0.mac: A MAC is six pairs of digits and letters from a to f, such as 52:54:00:4a:10:0b.
machine a, interfaces.eth0.vlan: A VLAN is from 1 to 4094. Without one it is on none.
machine b, interfaces: A machine has one at least.
machine b, stage: A stage is one of development, testing, staging, production and retired.
machine d, interfaces.1.address: c has this one.
machine d, interfaces.1.mac: old has this one.
machine e, interfaces.1.address: No network here has this address, so nobody knows its netmask. Add the network first.
machine router, interfaces.1.address: This is the gateway of here. The next free one is 192.0.2.2.
machine itself, interfaces.1.address: Netboot itself has this one. The next free one is 192.0.2.251.
machine E, name: e is in this list twice.`},
		// Where a network was refused, nothing is said about addresses that would be on it.
		{`
networks: [{name: a, subnet: 198.51.100.0/24, mtu: 1}]
machines: [{name: a, comment: "\e", interfaces: [{address: 198.51.100.7, fixed: yes, ipv6_address: none}]}]
`, `network a, mtu: An MTU is from 68 to 65535. Without one, machines are told none.
machine a, comment: This has a character in it that cannot be seen.
machine a, interfaces.1.ipv6_address: This is no IPv6 address of a machine, such as 2001:db8::21.`},
	} {
		wrong, _ := errors.AsType[inventoryfile.Problems](s.refused(read(t, of.parts), options{}))
		check.Equal(t, "what is wrong", strings.Join(wrong, "\n"), of.want)
	}
}

func TestWhoDidItIsWrittenDown(t *testing.T) {
	t.Parallel()
	s := start(t)
	var log bytes.Buffer
	files, known := check.Must[*library.Library](t)(starters()), check.Must[*catalogue.Catalogue](t)(systems())
	own := func() []netip.Addr { return nil }
	s.Service = inventoryfile.New(s.db, slog.New(actor.Named(slog.NewTextHandler(&log, nil))), files, known, own)
	ctx := actor.With(t.Context(), actor.Actor{User: "somebody"})
	f := read(t, installer+"machines: [{name: web01, boot_entry: Debian}, {name: web02}]")
	check.Must[*report](t)(s.Apply(ctx, f, options{DryRun: true}))
	check.Equal(t, "what is in the log after a dry run", log.String(), "")
	check.Must[*report](t)(s.Apply(ctx, f, options{Install: true}))
	_, line, _ := strings.Cut(log.String(), " ")
	check.Equal(t, "what is in the log", line, `level=INFO msg="an inventory file was applied" added=6 changed=0 removed=0 by=somebody`+"\n")
	check.Must[*report](t)(s.Apply(ctx, f, options{}))
	check.Equal(t, "how many lines there are when nothing was done", strings.Count(log.String(), "\n"), 1)

	var events []models.Event
	check.OK(t, s.db.Preload("Machine").Order("id").Find(&events).Error)
	var history []string
	for _, event := range events {
		history = append(history, event.Machine.Name+" "+string(event.Kind)+" by "+event.Person)
	}
	check.Equal(t, "the history", history, []string{"web01 added by somebody", "web02 added by somebody", "web01 to_install by somebody"})
}

func TestAnExportSaysWhatWentWrong(t *testing.T) {
	t.Parallel()
	s := start(t)
	testsupport.FaultsIn(t, s.db).Each(t, func() error { _, err := s.Export(t.Context()); return err })
}

// Whatever goes wrong half of the way leaves nothing behind.
func TestAFileIsAppliedWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	all := []struct{ what, parts string }{ // each upon what those before it have left
		{"what is new", "networks: [{name: a, subnet: 192.0.2.0/24}, {name: b, subnet: 198.51.100.0/24}]\n" +
			"machines: [{name: web01, interfaces: [{address: 192.0.2.7}]}, {name: web02, interfaces: [{address: 192.0.2.8}]}]"},
		{"networks that change places", "networks: [{name: a, subnet: 198.51.100.0/24}, {name: b, subnet: 192.0.2.0/24}]\n" +
			"machines: [{name: web01, interfaces: [{address: 192.0.2.8}]}]"},
		{"what installs", installer},
		{"entries that change places, while the third goes", "boot_entries: [{name: Debian, slug: rescue, arch: x86_64, method: iso}, " +
			"{name: Rescue, slug: debian, arch: x86_64, method: iso}]"},
		{"a machine in a group", "groups: [{name: web, boot_entry: Debian}]\nmachines: [{name: web03, group: web}]"},
		{"files", "snippets: [{name: a, format: any}]\ntemplates: [{name: b, format: other}, {name: OURS, format: other}]\ninstall_defaults: {a: b}"},
		{"no machines", "networks: []\ngroups: []\nmachines: []\ninstall_defaults: {b: a}"},
		{"nothing to boot", "boot_entries: []\ntemplates: []\nsnippets: []"},
	}
	for i, one := range all {
		t.Run(one.what, func(t *testing.T) {
			t.Parallel()
			s, o := start(t), options{Prune: true, Install: true}
			for _, before := range all[:i] {
				s.applied(read(t, before.parts), o)
			}
			f, was, faults := read(t, one.parts), written(t, s.exported()), testsupport.FaultsIn(t, s.db)
			faults.At(20)
			_, err := s.Apply(t.Context(), f, o)
			check.True(t, "it failed", faults.Off() && errors.Is(err, testsupport.ErrDatabase))
			check.Equal(t, "what is here after a failure", written(t, s.exported()), was)

			// Another transaction can be in the way at any time, and then all of it is done again.
			want := check.Must[*report](t)(s.Apply(t.Context(), f, options{DryRun: true, Prune: true, Install: true}))
			for _, n := range []int{1, 10, 25, 40} {
				faults.Again(n)
				again := check.Must[*report](t)(s.Apply(t.Context(), f, options{DryRun: true, Prune: true, Install: true}))
				faults.Off()
				check.Equal(t, "what is said when it had to be done again", again.String(), want.String())
			}
			faults.Each(t, func() error { _, err := s.Apply(t.Context(), f, o); return err })
		})
	}
}

// Two people can do this at once, and others save something on a page meanwhile. Each of them
// waits for the others, and what is here in the end is all of what the last one wants.
func TestSeveralCanWriteAtOnce(t *testing.T) {
	t.Parallel()
	s := start(t)
	files := []*file{parsed(t, kept(t, "one.yaml")), parsed(t, kept(t, "other.yaml"))}
	s.applied(files[0], options{Install: true})
	on := networks.New(s.db, testsupport.Logger(), states.New(s.db), func() []netip.Addr { return nil })
	var work sync.WaitGroup
	for n := range 2 {
		work.Go(func() {
			for i := range 6 {
				_, err := s.Apply(t.Context(), files[(n+i)%2], options{Prune: true, Install: true})
				check.OK(t, err)
			}
		})
	}
	work.Go(func() {
		for i := range 12 {
			var row models.Network
			check.OK(t, s.db.Where("name = ?", "Storage").Take(&row).Error)
			_, err := on.Change(t.Context(), row.ID, networks.Change{Comment: new(fmt.Sprint("saved ", i))})
			check.OK(t, err)
		}
	})
	work.Go(func() {
		write := func(fn func(tx *gorm.DB) error) error { return db.InTx(t.Context(), s.db, fn) }
		if s.db.Name() == db.SQLite { // This is as another program does it, which only the file itself can keep waiting.
			write = func(fn func(tx *gorm.DB) error) error { return s.db.Transaction(fn) }
		}
		for range 12 {
			check.OK(t, write(func(tx *gorm.DB) error {
				return tx.Model(&models.Machine{}).Where("name = ?", "db01").UpdateColumn("last_boot_at", db.Now()).Error
			}))
		}
	})
	work.Wait()
	is := s.exported()
	is.Networks[1].Comment = ""
	check.True(t, "it is one of the two", slices.Contains([]string{kept(t, "one.yaml"), kept(t, "other.yaml")}, written(t, is)))
}
