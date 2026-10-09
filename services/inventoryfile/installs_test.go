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
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/inventoryfile"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// installer is a boot entry that installs, one that only starts, and one that is not finished.
const installer = `
templates: [{name: Ours, format: preseed, body: "d-i mirror/country string manual\n"}]
boot_entries:
  - {name: Debian, arch: x86_64, method: linux, kernel: /media/debian/linux, template: Ours}
  - {name: Rescue, arch: x86_64, method: linux, kernel: /media/rescue/linux}
  - {name: Unfinished, arch: x86_64, method: linux, template: Ours}
`

// asks is one that installs with the answer file of whoever boots it.
const asks = `boot_entries: [{name: Asks, arch: x86_64, method: linux, kernel: /media/asks/linux, cmdline: "url={{ autoinstall_url }}"}]`

func (s *server) machine(name string) models.Machine {
	s.t.Helper()
	var machine models.Machine
	check.OK(s.t, s.db.Where("name = ?", name).Take(&machine).Error)
	return machine
}

// asked has machines boot what they are set to when they next ask, whatever that is.
func (s *server) asked(names ...string) {
	s.t.Helper()
	check.OK(s.t, s.db.Model(&models.Machine{}).Where("name IN ?", names).Update("next_boot", models.BootSystem).Error)
}

func TestWhatIsAddedInstallsOnlyWhenThatIsAskedFor(t *testing.T) {
	t.Parallel()
	f := read(t, installer+`
groups: [{name: held, boot_entry: Debian, paused: true}, {name: web, boot_entry: Debian}]
machines:
  - {name: installs, boot_entry: Debian, interfaces: [{mac: "52:54:00:00:00:01"}]}
  - {name: by its group, group: web, interfaces: [{mac: "52:54:00:00:00:02"}]}
  - {name: starts, boot_entry: Rescue, interfaces: [{mac: "52:54:00:00:00:03"}]}
  - {name: held, group: held, interfaces: [{mac: "52:54:00:00:00:04"}]}
  - {name: nothing, interfaces: [{mac: "52:54:00:00:00:05"}]}
  - {name: unknown, boot_entry: Debian}
`)
	next := func(s *server) (asked []string) {
		check.OK(t, s.db.Model(&models.Machine{}).Where("next_boot = ?", models.BootSystem).Order("name").Pluck("name", &asked).Error)
		return asked
	}
	all := []string{"by its group", "installs", "starts", "unknown"}

	s := start(t)
	r := s.applied(f, options{})
	check.Equal(t, "who is asked", len(next(s)), 0)
	check.Equal(t, "who is said to go to its own disk", r.OwnDisk, all)
	check.Equal(t, "how many are said to install", len(r.Installs), 0)
	// They are here by now, and stay as they are whatever is asked for.
	r = s.applied(f, options{Install: true})
	check.Equal(t, "what is done and said later", []int{len(next(s)), len(r.Changes), len(r.OwnDisk), len(r.Installs)}, []int{0, 0, 0, 0})

	s = start(t)
	r = s.applied(f, options{Install: true})
	check.Equal(t, "who is asked", next(s), all)
	check.Equal(t, "how many are said to go to their own disks", len(r.OwnDisk), 0)
	check.Equal(t, "who is said to install", r.Installs, []string{"by its group", "installs"})
}

// A machine that was installed since a file was written is not to be installed again.
func TestAMachineThatIsHereGoesOnAsItWas(t *testing.T) {
	t.Parallel()
	s := start(t)
	of := func(comment string) *file {
		return read(t, installer+fmt.Sprintf(`
machines:
  - {name: web01, comment: %[1]s, boot_entry: Debian, interfaces: [{mac: "52:54:00:00:00:01"}]}
  - {name: web02, comment: %[1]s, boot_entry: Debian, interfaces: [{mac: "52:54:00:00:00:02"}]}
`, comment))
	}
	s.applied(of("first"), options{Install: true})
	check.OK(t, s.db.Model(&models.Machine{}).Where("name = ?", "web01").Update("next_boot", models.BootOwnDisk).Error)
	one, two := s.machine("web01"), s.machine("web02")
	for i, o := range []options{{}, {Install: true}, {Prune: true}} {
		comment := fmt.Sprint("time ", i)
		r := s.applied(of(comment), o)
		check.Equal(t, "what is said", did(r), "changed machine web01: comment\nchanged machine web02: comment")
		check.Equal(t, "who is said to install", len(r.Installs), 0)
		for _, was := range []models.Machine{one, two} {
			is := s.machine(was.Name)
			check.Equal(t, "it", []any{is.Comment, is.NextBoot, is.Token}, []any{comment, was.NextBoot, was.Token})
		}
	}
}

func TestWhatWouldHaveAMachineInstallIsRefused(t *testing.T) {
	t.Parallel()
	const (
		card    = `interfaces: [{mac: "52:54:00:00:00:01"}]`
		other   = `{name: db01, interfaces: [{mac: "52:54:00:00:00:02"}]}`
		rescue  = "{name: Rescue, arch: x86_64, method: linux, kernel: /media/rescue/linux"
		another = "{name: Unfinished, arch: x86_64, method: linux, template: Ours"
	)
	for _, way := range []struct{ name, before, after string }{
		{"its group is let go", "groups: [{name: g, boot_entry: Debian, paused: true}]\nmachines: [{name: web01, group: g, " + card + "}]\n",
			"groups: [{name: g, boot_entry: Debian}]\n"},
		{"its group boots something else", "groups: [{name: g, boot_entry: Rescue}]\nmachines: [{name: web01, group: g, " + card + "}]\n",
			"groups: [{name: g, boot_entry: Debian}]\n"},
		{"it leaves a group that is held", "groups: [{name: g, paused: true}]\nmachines: [{name: web01, group: g, boot_entry: Debian, " + card + "}]\n",
			"machines: [{name: web01, boot_entry: Debian, " + card + "}]\n"},
		{"it is put into a group", "groups: [{name: g, boot_entry: Debian}]\nmachines: [{name: web01, " + card + "}]\n",
			"machines: [{name: web01, group: g, " + card + "}]\n"},
		{"it boots something else", "machines: [{name: web01, boot_entry: Rescue, " + card + "}]\n",
			"machines: [{name: web01, boot_entry: Debian, " + card + "}]\n"},
		{"what it boots has an answer file", "machines: [{name: web01, boot_entry: Rescue, " + card + "}]\n",
			"boot_entries: [" + rescue + ", template: Ours}]\n"},
		{"its group has an answer file", "groups: [{name: g, boot_entry: Asks}]\nmachines: [{name: web01, group: g, " + card + "}]\n",
			"groups: [{name: g, boot_entry: Asks, template: Ours}]\n"},
		{"it has an answer file of its own", "machines: [{name: web01, boot_entry: Asks, " + card + "}]\n",
			"machines: [{name: web01, boot_entry: Asks, template: Ours, " + card + "}]\n"},
		{"its group has one that its installer can read by now", "templates: [{name: Theirs, format: kickstart, body: text}]\n" +
			"groups: [{name: g, template: Theirs}]\nmachines: [{name: web01, group: g, boot_entry: Asks, " + card + "}]\n",
			"templates: [{name: Theirs, format: preseed, body: text}]\n"},
		{"what it boots is finished", "machines: [{name: web01, boot_entry: Unfinished, " + card + "}]\n",
			"boot_entries: [" + another + ", kernel: /media/other/linux}]\n"},
		{"it has the MAC that it asks from", "machines: [{name: web01, boot_entry: Debian}]\n",
			"machines: [{name: web01, boot_entry: Debian, " + card + "}]\n"},
		{"it has the MAC of another one", "machines: [{name: web01, boot_entry: Debian, " + card + "}, " + other + "]\n",
			`machines: [{name: db01, interfaces: [{}]}, {name: web01, boot_entry: Debian, interfaces: [` +
				`{name: eth0, mac: "52:54:00:00:00:01", primary: yes}, {name: eth1, mac: "52:54:00:00:00:02"}]}]` + "\n"},
	} {
		t.Run(way.name, func(t *testing.T) {
			t.Parallel()
			s := start(t)
			s.applied(read(t, installer), options{})
			s.applied(read(t, asks), options{})
			s.applied(read(t, way.before), options{})
			s.asked("web01")
			for _, o := range []options{{}, {DryRun: true}} {
				would, _ := errors.AsType[inventoryfile.WouldInstall](s.refused(read(t, way.after), o))
				check.Equal(t, "who would install", would, inventoryfile.WouldInstall{"web01"})
				// How it comes to that is in what would have been done.
				r, _ := s.Apply(t.Context(), read(t, way.after), o)
				check.True(t, "it says what would have been done", r.DryRun && len(r.Changes) > 0)
			}
			check.Equal(t, "who installs", s.applied(read(t, way.after), options{Install: true}).Installs, []string{"web01"})
			check.Equal(t, "who installs that did not", len(s.applied(read(t, way.after), options{}).Installs), 0)
		})
	}
}

func TestAMachineThatInstallsAnywayCanBeChanged(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(read(t, installer+`machines: [{name: web01, boot_entry: Debian, interfaces: [{mac: "52:54:00:00:00:01"}]}]`), options{})
	s.asked("web01")
	s.applied(read(t, `
boot_entries: [{name: Rocky, arch: x86_64, method: linux, kernel: /media/rocky/vmlinuz, template: Ours}]
machines:
  - {name: WEB01, boot_entry: Rocky, interfaces: [{name: eth0, mac: "52:54:00:00:00:01", primary: yes}, {name: eth1, mac: "52:54:00:00:00:03"}]}
`), options{})
	check.Equal(t, "what it boots next", s.machine("WEB01").NextBoot, models.BootSystem)
}

// Otherwise it would begin by itself as soon as somebody finds something else for it.
func TestAMachineWithNothingToBootGoesToItsOwnDisk(t *testing.T) {
	t.Parallel()
	s := start(t)
	const web01 = `machines: [{name: web01, boot_entry: Debian, interfaces: [{mac: "52:54:00:00:00:01"}]}]`
	s.applied(read(t, installer+web01), options{Install: true})
	check.Equal(t, "what it boots next", s.machine("web01").NextBoot, models.BootSystem)
	s.applied(read(t, "machines: [{name: web01}]"), options{})
	check.Equal(t, "what it boots next", s.machine("web01").NextBoot, models.BootOwnDisk)
	s.applied(read(t, web01), options{})
	check.Equal(t, "what it boots next", s.machine("web01").NextBoot, models.BootOwnDisk)

	// The same by its group, which can be all that is in the file.
	s = start(t)
	s.applied(read(t, installer+`
groups: [{name: web, boot_entry: Debian}]
machines: [{name: web01, group: web, interfaces: [{mac: "52:54:00:00:00:01"}]}]`), options{Install: true})
	s.applied(read(t, "groups: [{name: web}]"), options{})
	check.Equal(t, "what it boots next, without anything for its group", s.machine("web01").NextBoot, models.BootOwnDisk)
}

// What is said to install has to be what does. So machines of every kind are changed into every
// other kind, and asked before and after.
// What a machine boots can be another group's in the end, and nothing at all on the way there.
func TestAMachineThatWaitsGoesOnWaitingWhereverItIsPut(t *testing.T) {
	t.Parallel()
	const card = `interfaces: [{mac: "52:54:00:00:00:01"}]`
	s := start(t)
	s.applied(read(t, installer+`
groups: [{name: old, boot_entry: Debian}, {name: new, boot_entry: Rescue}]
machines: [{name: web01, group: old, `+card+`}]
`), options{Install: true})
	s.applied(read(t, `
groups: [{name: old}, {name: new, boot_entry: Debian}]
machines: [{name: web01, group: new, `+card+`}]
`), options{})
	check.Equal(t, "what it boots next", s.machine("web01").NextBoot, models.BootSystem)
}

func TestWhatIsSaidToInstallIsWhatMachinesAreTold(t *testing.T) {
	t.Parallel()
	const groups = `
groups:
  - {name: installs, boot_entry: %s}
  - {name: held, boot_entry: Debian, paused: %s}
  - {name: starts, boot_entry: Rescue, paused: %s}
  - {name: answers, boot_entry: Asks, template: Ours}
`
	s := start(t)
	s.applied(read(t, asks), options{})
	s.applied(read(t, installer+fmt.Sprintf(groups, "Debian", "true", "false")), options{})
	kinds := []kit{{}, {BootEntry: "Debian"}, {BootEntry: "Rescue"}, {Group: "installs"}, {Group: "held"}, {Group: "starts"},
		{Group: "held", BootEntry: "Debian"}, {Group: "starts", BootEntry: "Debian"}, {Group: "installs", BootEntry: "Unfinished"},
		{Group: "answers"}, {BootEntry: "Asks"}, {BootEntry: "Asks", Template: "Ours"}, {Group: "answers", BootEntry: "Rescue", Template: "Ours"}}
	was, is := &file{Version: 1}, &file{Version: 1}
	var asked, answered []string
	for _, before := range kinds {
		for _, after := range kinds {
			for way := range 4 {
				n := len(was.Machines)
				before.Name, before.Interfaces = fmt.Sprint("m", n), []card{{MAC: fmt.Sprintf("52:54:00:00:%02x:%02x", n>>8, n&0xff)}}
				after.Name, after.Interfaces = before.Name, before.Interfaces
				was.Machines, is.Machines = append(was.Machines, before), append(is.Machines, after)
				if way&1 != 0 {
					asked = append(asked, before.Name)
				}
				if way&2 != 0 {
					answered = append(answered, before.Name)
				}
			}
		}
	}
	s.applied(was, options{})
	s.asked(asked...)
	var all []models.Machine
	check.OK(t, s.db.Preload("Group.BootEntry").Preload("BootEntry").Find(&all).Error)
	var going []models.Install // whose installers have begun, and have not said that they are done
	for _, machine := range all {
		if slices.Contains(answered, machine.Name) {
			going = append(going, models.Install{MachineID: &machine.ID, System: "Debian", StartedAt: db.Now(), AnsweredAt: new(db.Now())})
		}
	}
	check.OK(t, s.db.CreateInBatches(going, 100).Error)

	boots := installs.New(s.db, testsupport.Logger())
	install := func() map[string]bool {
		check.OK(t, answers.With(s.db).Find(&all).Error)
		do := map[string]bool{}
		for _, machine := range all {
			told := check.Must[installs.Told](t)(boots.Boot(t.Context(), installs.Request{Machine: machine.ID, Look: true}, func() (string, error) { return "#!ipxe", nil }))
			do[machine.Name] = told.Script != "" && answers.For(&machine, machine.Boots()).Installs()
		}
		return do
	}
	before := install()
	for _, f := range []*file{
		is,
		read(t, fmt.Sprintf(groups, "Rescue", "false", "true")),
		read(t, `boot_entries: [{name: Rescue, arch: x86_64, method: linux, kernel: /a, template: Ours}, {name: Debian, arch: x86_64, method: linux, kernel: /a}]`),
		read(t, fmt.Sprintf(groups, "Debian", "true", "false")),
	} {
		would, _ := errors.AsType[inventoryfile.WouldInstall](s.refused(f, options{}))
		said := s.applied(f, options{Install: true}).Installs
		check.Equal(t, "who was said to install, and who is", []string(would), said)
		after := install()
		var begin []string
		for name, does := range after {
			if does && !before[name] {
				begin = append(begin, name)
			}
		}
		byName(begin, func(name string) string { return name })
		check.True(t, "some do that did not", len(begin) > 0 && len(begin) < len(all))
		check.Equal(t, "who does", said, begin)
		before = after
	}
}

// Boot entries go to another server, and the files that they boot do not.
func TestWhatIsNotHereToBootIsSaid(t *testing.T) {
	t.Parallel()
	s := start(t)
	check.OK(t, s.db.Create(&models.Media{Name: "Debian", Slug: "debian", Files: 2, State: models.MediaReady, StartedAt: db.Now()}).Error)
	r := s.applied(read(t, installer+"  - {name: Rescue 2, arch: x86_64, method: iso, image: /media/rescue/image.iso}\n"), options{})
	check.Equal(t, "what is missing", r.Missing, []media.Missing{{Slug: "rescue", Entries: []string{"Rescue", "Rescue 2"}}})
	// Of those in the file only, because the others are no other way for it.
	r = s.applied(read(t, "boot_entries: [{name: Rescue, arch: x86_64, method: linux, kernel: /media/rescue/linux}]"), options{})
	check.Equal(t, "what is missing", r.Missing, []media.Missing{{Slug: "rescue", Entries: []string{"Rescue"}}})
	check.Equal(t, "how much is missing for a file without any", len(s.applied(read(t, "machines: []"), options{}).Missing), 0)
}
