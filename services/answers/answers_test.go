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

package answers_test

import (
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func TestTheNearestToTheMachineAnswers(t *testing.T) {
	t.Parallel()
	file := func(name string, format models.Format) *models.Template {
		return &models.Template{Name: name, Format: format}
	}
	usual, webs, own := file("usual", models.FormatPreseed), file("webs", models.FormatPreseed), file("own", models.FormatPreseed)
	rhel, byHand := file("rhel", models.FormatKickstart), file("by-hand", models.FormatOther)

	const handed = "auto=true url={{ autoinstall_url }}"
	entry := func(id uint64, name, cmdline string, file *models.Template) *models.BootEntry {
		return &models.BootEntry{ID: id, Name: name, Method: models.MethodLinux, Cmdline: cmdline, Template: file}
	}
	debian, older := entry(1, "Debian 13", handed, usual), entry(2, "Debian 12", handed, nil)
	rocky, memtest := entry(3, "Rocky 10", "inst.ks={{ autoinstall_url }}", rhel), entry(4, "Memtest86+", "", nil)
	alpine := entry(5, "Alpine", "apkovl={{ autoinstall_url }}/netboot.apkovl.tar.gz", byHand)
	unknown := entry(6, "Something else", "answers={{ autoinstall_url }}", nil)
	windows := &models.BootEntry{ID: 7, Name: "Windows Server 2025", Method: models.MethodWindows}

	for what, c := range map[string]struct {
		boots, groups  *models.BootEntry // what the machine boots, and what its group does
		group, machine *models.Template  // what each of them has
		want           string
		from           variables.Source
		wrong          string
	}{
		"nothing to boot":                                {nil, nil, webs, own, "", "", ""},
		"the entry's own":                                {debian, debian, nil, nil, "usual", variables.FromBootEntry, ""},
		"no file anywhere":                               {older, older, nil, nil, "", "", ""},
		"the group's before the entry's":                 {debian, debian, webs, nil, "webs", variables.FromGroup, ""},
		"the group's where the entry has none":           {older, older, webs, nil, "webs", variables.FromGroup, ""},
		"the machine's before the entry's":               {debian, nil, nil, own, "own", variables.FromMachine, ""},
		"the machine's before the group's":               {debian, debian, webs, own, "own", variables.FromMachine, ""},
		"the machine's where nobody else has one":        {older, older, nil, own, "own", variables.FromMachine, ""},
		"the group's for another one of its kind":        {older, debian, webs, nil, "webs", variables.FromGroup, ""},
		"not the group's for another installer":          {rocky, debian, webs, nil, "rhel", variables.FromBootEntry, ""},
		"not the group's for an installer of its own":    {alpine, debian, webs, nil, "by-hand", variables.FromBootEntry, ""},
		"the group's of a kind that nobody knows":        {rocky, debian, byHand, nil, "by-hand", variables.FromGroup, ""},
		"the group's where nobody knows what it reads":   {unknown, debian, webs, nil, "webs", variables.FromGroup, ""},
		"the group's of a group that boots nothing":      {debian, nil, webs, nil, "webs", variables.FromGroup, ""},
		"not that for another installer":                 {rocky, nil, webs, nil, "rhel", variables.FromBootEntry, ""},
		"none for what makes nothing of it":              {memtest, memtest, webs, own, "", "", ""},
		"the group's that its own entry cannot read":     {rocky, rocky, webs, nil, "webs", variables.FromGroup, "webs is a preseed file, and Rocky 10 reads a Kickstart file."},
		"the machine's that its entry cannot read":       {debian, debian, webs, rhel, "rhel", variables.FromMachine, "rhel is a Kickstart file, and Debian 13 reads a preseed file."},
		"one for Windows that it cannot read":            {windows, nil, nil, own, "own", variables.FromMachine, "own is a preseed file, and Windows Server 2025 reads an unattend.xml."},
		"one of a kind that nobody knows, for Windows":   {windows, nil, nil, byHand, "by-hand", variables.FromMachine, ""},
		"one for an installer that nobody knows, either": {alpine, nil, nil, own, "own", variables.FromMachine, ""},
	} {
		m := &models.Machine{Name: "web01", Template: c.machine}
		if c.groups != nil || c.group != nil {
			m.Group = &models.Group{Name: "Web servers", BootEntry: c.groups, Template: c.group}
			if c.groups != nil {
				m.Group.BootEntryID = &c.groups.ID
			}
		}
		got, name, why := answers.For(m, c.boots), "", ""
		if got.File != nil {
			name = got.File.Name
		}
		if got.Wrong != nil {
			why = apierr.Message(got.Wrong)
		}
		check.Equal(t, what, []any{name, got.From, why, got.Installs()}, []any{c.want, c.from, c.wrong, c.want != ""})
	}
}

// What hands over the address can be on the command line of a group or a machine as well.
func TestAnInstallerIsHandedItsAnswersByWhoeverAddsToItsCommandLine(t *testing.T) {
	t.Parallel()
	own := &models.Template{Name: "own", Format: models.FormatPreseed}
	const hands = "url={{ autoinstall_url }}"
	linux, script := &models.BootEntry{ID: 1, Method: models.MethodLinux}, &models.BootEntry{ID: 2, Method: models.MethodScript}
	for what, c := range map[string]struct {
		machine models.Machine
		boots   *models.BootEntry
		want    bool
	}{
		"nobody":                    {models.Machine{Template: own}, linux, false},
		"the machine":               {models.Machine{Template: own, Cmdline: hands}, linux, true},
		"its group":                 {models.Machine{Template: own, Group: &models.Group{Cmdline: hands}}, linux, true},
		"a machine, to a script":    {models.Machine{Template: own, Cmdline: hands}, script, false}, // which gets no command line
		"what a script says itself": {models.Machine{Template: own}, &models.BootEntry{Method: models.MethodScript, Script: "#!ipxe\nkernel http://server.example/linux " + hands}, true},
	} {
		check.Equal(t, what, answers.For(&c.machine, c.boots).Installs(), c.want)
	}
}

// The word that hands the address over says what comes after it. That has to be so for all that the
// catalogue has, or a file would be refused that the installer does read.
func TestEachSystemReadsWhatItsStarterFileIsWrittenIn(t *testing.T) {
	t.Parallel()
	formats := map[string]models.Format{}
	for _, file := range check.Must[*library.Library](t)(library.Load()).Starters {
		formats[file.Name] = file.Format
	}
	tried := map[models.Format]int{}
	for _, system := range check.Must[*catalogue.Catalogue](t)(catalogue.Load(t.TempDir(), testsupport.Logger())).Systems() {
		for _, release := range system.Releases {
			for _, arch := range release.Arches {
				for _, boot := range []catalogue.Boot{release.Boot(arch), release.FromImage(arch, "root=live:/x")} {
					entry := &models.BootEntry{Method: models.MethodLinux, Cmdline: boot.Cmdline}
					if boot.Template == "windows-unattend" {
						entry.Method = models.MethodWindows
					}
					want, installs := formats[boot.Template]
					if want == models.FormatOther {
						want = "" // which is what nobody can say
					}
					format, takes := answers.Reads(entry)
					check.Equal(t, release.Label+", started with "+boot.Cmdline, []any{format, takes}, []any{want, installs})
					tried[want]++
				}
			}
		}
	}
	check.True(t, "there were some of each", tried[models.FormatPreseed] > 3 && tried[models.FormatKickstart] > 20 && tried[models.FormatCloudInit] > 3 && tried[models.FormatUnattend] > 3 && tried[""] > 3)
}

func TestWhatAnInstallerReadsIsSaidByTheWordThatHandsItOver(t *testing.T) {
	t.Parallel()
	for told, want := range map[string]models.Format{
		"preseed/url={{ autoinstall_url }}":                            models.FormatPreseed,
		"ks={{autoinstall_url}}":                                       models.FormatKickstart,
		"quiet inst.ks={{ autoinstall_url | trim }} inst.text":         models.FormatKickstart,
		"cloud-config-url={{ autoinstall_url }}/user-data":             models.FormatCloudInit,
		"ds=nocloud;s={{ autoinstall_url }}/":                          models.FormatCloudInit,
		"autoyast={{ autoinstall_url }}":                               models.FormatAutoYaST,
		"autoyast2={{ autoinstall_url }}":                              models.FormatAutoYaST,
		"ignition.config.url={{ autoinstall_url }}":                    models.FormatIgnition,
		"coreos.inst.ignition_url={{ autoinstall_url }}":               models.FormatIgnition,
		"script={{ autoinstall_url }}":                                 "",
		"url={{ repo_url }} answers={{ autoinstall_url }}":             "",
		"{% if autoinstall_url %}url={{ autoinstall_url }}{% endif %}": models.FormatPreseed,
	} {
		format, takes := answers.Reads(&models.BootEntry{Method: models.MethodLinux, Cmdline: told})
		check.Equal(t, told, []any{format, takes}, []any{want, true})
	}

	// Where no word says so, the file that it comes with does.
	comes := &models.BootEntry{Method: models.MethodScript, Script: "#!ipxe\nchain http://server.example/", Template: &models.Template{Format: models.FormatIgnition}}
	format, takes := answers.Reads(comes)
	check.Equal(t, "one that comes with a file", []any{format, takes}, []any{models.FormatIgnition, true})
	for _, none := range []string{"", "auto=true url=http://server.example/preseed.cfg", "netboot={{ report_url }}"} {
		format, takes := answers.Reads(&models.BootEntry{Method: models.MethodLinux, Cmdline: none})
		check.Equal(t, none+", which hands nothing over", []any{format, takes}, []any{models.Format(""), false})
	}
}

func TestAMachineBringsAlongAllThatThisGoesBy(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	made := func(name string) *models.Template {
		return seed.Template(t, gdb, name, func(f *models.Template) { f.Body = "a file can be long" })
	}
	usual, webs, own, other := made("usual"), made("webs"), made("own"), made("another")
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &usual.ID })
	older := seed.Entry(t, gdb, "Debian 12", func(e *models.BootEntry) { e.TemplateID = &other.ID })
	web := seed.Group(t, gdb, "Web servers", func(g *models.Group) { g.BootEntryID, g.TemplateID = &debian.ID, &webs.ID })
	seed.Machine(t, gdb, "web01", func(m *models.Machine) { m.GroupID, m.BootEntryID, m.TemplateID = &web.ID, &older.ID, &own.ID })

	var m models.Machine
	check.OK(t, answers.With(gdb).Take(&m).Error)
	check.Equal(t, "the files", []string{m.Group.BootEntry.Template.Name, m.Group.Template.Name, m.BootEntry.Template.Name, m.Template.Name},
		[]string{"usual", "webs", "another", "own"})
	check.Equal(t, "in short", *m.Template, models.Template{ID: own.ID, Name: "own", Format: models.FormatPreseed})
}

func TestAFileThatIsNotHereCannotBeChosen(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	file := seed.Template(t, gdb, "debian-preseed")
	is := func(id *uint64) (*models.Template, apierr.Fields) {
		wrong := apierr.Fields{}
		return check.Must[*models.Template](t)(answers.Check(gdb, wrong, id)), wrong
	}
	got, wrong := is(&file.ID)
	check.Equal(t, "one that is here", []any{got.Name, len(wrong)}, []any{"debian-preseed", 0})
	got, wrong = is(nil)
	check.True(t, "none", got == nil && len(wrong) == 0)
	got, wrong = is(new(file.ID + 1))
	check.True(t, "one that is not here", got == nil)
	check.Field(t, wrong.Err(), "template_id", "This answer file is not here.")

	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		_, err := answers.Check(gdb, apierr.Fields{}, &file.ID)
		return err
	})
}

// A script can be long, and a list has many of them.
func TestAListReadsNoMoreOfAScriptThanItGoesBy(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	const hands = "#!ipxe\nkernel http://server.example/linux url={{ autoinstall_url }}\nboot"
	for name, script := range map[string]string{"hands one over": hands, "does not": "#!ipxe\nshell", "has none": ""} {
		seed.Entry(t, gdb, name, func(e *models.BootEntry) { e.Method, e.Script = models.MethodScript, script })
	}
	var rows []models.BootEntry
	check.OK(t, gdb.Select("name", answers.ScriptColumn).Order("name").Find(&rows).Error)
	got := map[string]string{}
	for _, row := range rows {
		got[row.Name] = row.Script
	}
	check.Equal(t, "what is read", got, map[string]string{"hands one over": hands, "does not": "#", "has none": ""})
}
