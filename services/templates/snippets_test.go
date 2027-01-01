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

package templates_test

import (
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func TestASnippetIsFoundByItsName(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	for name, body := range map[string]string{"find-disk": "exactly", "Find Disk": "as a slug", "Disk Layout": "layout", "über": "ueber", "…": "dots"} {
		check.OK(t, gdb.Create(&models.Snippet{Name: name, Format: models.FormatAny, Body: body}).Error)
	}
	service := templates.New(gdb, testsupport.Logger(), &library.Library{})
	faults := testsupport.FaultsIn(t, gdb)
	for name, want := range map[string]string{
		"find-disk": "exactly", "Find Disk": "as a slug", "disk-layout": "layout", "disk layout": "layout", "über": "ueber", "…": "dots",
	} {
		faults.Each(t, func() error {
			got, err := service.Snippet(t.Context(), name)
			if err == nil {
				check.Equal(t, name, got, want)
			}
			return err
		})
	}
	for _, name := range []string{"disk", "", "—"} { // Another one whose name comes to nothing is not this one.
		_, err := service.Snippet(t.Context(), name)
		check.Code(t, err, apierr.CodeNotFound)
		check.Fails(t, err, "There is no snippet called “"+name+"”.")
	}
}

func TestASnippetSaysWhatIncludesIt(t *testing.T) {
	d := start(t, &library.Library{Starters: []library.File{{Name: "arch", Format: models.FormatOther, System: "arch", Text: "{% include \"find-disk\" %}\n"}}})
	check.OK(t, d.Bring(t.Context()))
	disk := survives(d, func() (*snippet, error) {
		return d.AddSnippet(t.Context(), change{Name: new("Find disk"), Format: new(models.FormatAny), Body: new("lsblk\n")})
	})
	check.Equal(t, "what the log says", d.said(), `a snippet was added: snippet="Find disk"`)
	check.Equal(t, "who has waited for it", len(disk.IncludedBy), 1)

	body := func(text string) func(*models.Template) {
		return func(f *models.Template) { f.Body = text }
	}
	preseed := seed.Template(t, d.db, "debian-10", body("{% include 'Find disk' %}\n{% include \"find-disk\" ignore missing %}\n"))
	seed.Template(t, d.db, "debian-9", body("{% if uefi %}{% include 'FIND DISK' %}{% endif %}"))
	seed.Template(t, d.db, "of others", body("{% include 'motd' %} {# {% include 'find-disk' %} #}{% raw %}{% include 'find-disk' %}{% endraw %} %include find-disk"))
	seed.Snippet(t, d.db, "partitions", func(s *models.Snippet) { s.Body, s.Format = "{% include 'find-disk' %}", models.FormatPreseed })
	seed.Template(t, d.db, "by way of another", body("{% include 'partitions' %}"))
	entry := seed.Entry(t, d.db, "Rescue", func(e *models.BootEntry) {
		e.Icon, e.Cmdline, e.Script = "rescue", "{% include 'find-disk' %}", "{% include 'find-disk' %}"
	})
	seed.Entry(t, d.db, "Debian", func(e *models.BootEntry) { e.Icon, e.TemplateID = "debian", &preseed.ID })
	seed.Group(t, d.db, "Web servers", func(g *models.Group) { g.Cmdline = "disk={% include 'find-disk' %}" })
	seed.Machine(t, d.db, "web01", func(m *models.Machine) { m.Cmdline = "disk={% include 'find-disk' %}" })

	got := survives(d, func() (*snippet, error) { return d.GetSnippet(t.Context(), disk.ID) })
	var by []string
	for _, one := range got.IncludedBy {
		by = append(by, fmt.Sprintf("%s %s %s %s", one.Kind, one.Name, one.Format, one.System))
	}
	check.Equal(t, "who includes it", by, []string{
		"template arch other arch", "template debian-9 preseed ", "template debian-10 preseed debian", "snippet partitions preseed ",
		"boot_entry Rescue  rescue", "group Web servers  ", "machine web01  ",
	})
	check.Equal(t, "which one the entry is", got.IncludedBy[4].ID, entry.ID)

	all := survives(d, func() ([]snippet, error) { return d.Snippets(t.Context()) })
	check.Equal(t, "how many there are", len(all), 2)
	check.Equal(t, "what a list says of it", []any{all[0].Name, all[0].Body, len(all[0].IncludedBy)}, []any{"Find disk", "", len(by)})

	err := d.DeleteSnippet(t.Context(), disk.ID)
	check.Code(t, err, apierr.CodeInUse)
	check.Fails(t, err, "arch, debian-9, debian-10 and 4 more still need it.")
}

func TestASnippetThatIsIncludedKeepsANameItIsFoundBy(t *testing.T) {
	d := start(t)
	disk := seed.Snippet(t, d.db, "find-disk")
	file := seed.Template(t, d.db, "debian", func(f *models.Template) { f.Body = "{% include 'find-disk' %}" })
	rename := func(to string) error {
		_, err := d.ChangeSnippet(t.Context(), disk.ID, change{Name: &to})
		return err
	}
	check.OK(t, rename("Find disk"))
	check.Field(t, rename("Disks"), "name", "It is included as Find disk by debian, which would not find it any more. Change that there first.")
	check.OK(t, rename("find-disk!"))

	check.OK(t, d.db.Model(file).Update("body", "{% include 'Find disk' %}{% include 'find-disk' %}").Error)
	check.OK(t, rename("Find-Disk"))
	check.Field(t, rename("—"), "name", "by debian,")
	check.OK(t, d.db.Model(file).Update("body", "").Error)
	survives(d, func() (any, error) { return nil, rename("—") })
	check.Equal(t, "what the log says", d.said(), "a snippet was changed: snippet=—")

	// A name that comes to nothing is found by itself alone.
	check.OK(t, d.db.Model(file).Update("body", "{% include '—' %}").Error)
	check.Field(t, rename("–"), "name", "It is included as — by debian")
	check.Fails(t, d.DeleteSnippet(t.Context(), disk.ID), "debian still needs it.")
	check.OK(t, d.db.Delete(file).Error)
	survives(d, func() (any, error) { return nil, d.DeleteSnippet(t.Context(), disk.ID) })
	check.Equal(t, "what the log says then", d.said(), "a snippet was deleted: snippet=—")
	check.Code(t, d.DeleteSnippet(t.Context(), disk.ID), apierr.CodeNotFound)
	_, err := d.GetSnippet(t.Context(), disk.ID)
	check.Fails(t, err, "This snippet is not here.")
}

func TestADraftOfASnippetIsCheckedAndNotSaved(t *testing.T) {
	d := start(t)
	disk := seed.Snippet(t, d.db, "find-disk")
	seed.Template(t, d.db, "debian", func(f *models.Template) { f.Body = "{% include 'find-disk' %}" })
	draft := survives(d, func() (*snippet, error) {
		return d.DraftSnippet(t.Context(), disk.ID, change{Name: new(" Find disk"), Body: new("other\n")})
	})
	check.Equal(t, "what it would be", []string{draft.Name, draft.Body}, []string{"Find disk", "other\n"})
	is := d.gotSnippet(disk.ID)
	check.Equal(t, "what it is", []string{is.Name, is.Body}, []string{disk.Name, disk.Body})
	_, err := d.DraftSnippet(t.Context(), disk.ID, change{Name: new("Disks")})
	check.Field(t, err, "name", "It is included as find-disk by debian")
}

func TestWhatWindowsPERunsIsNeededByEveryWindows(t *testing.T) {
	d := start(t)
	runs := seed.Snippet(t, d.db, library.WindowsInstall)
	answers := seed.Template(t, d.db, "windows-unattend", func(f *models.Template) { f.Format = models.FormatUnattend })
	windows := func(e *models.BootEntry) { e.Method, e.Icon = models.MethodWindows, "windows" }
	seed.Entry(t, d.db, "Windows by hand", windows)
	check.OK(t, d.DeleteSnippet(t.Context(), runs.ID))

	runs = seed.Snippet(t, d.db, library.WindowsInstall)
	seed.Entry(t, d.db, "Windows 11", windows, func(e *models.BootEntry) { e.TemplateID = &answers.ID })
	got := d.gotSnippet(runs.ID)
	check.Equal(t, "that is what it is for", got.ForWindows, true)
	check.Equal(t, "who needs it", []string{got.IncludedBy[0].Name, got.IncludedBy[0].System}, []string{"Windows 11", "windows"})
	check.Fails(t, d.DeleteSnippet(t.Context(), runs.ID), "Windows 11 still needs it.")
	_, err := d.ChangeSnippet(t.Context(), runs.ID, change{Name: new("setup")})
	check.Field(t, err, "name", "by Windows 11,")
	check.Equal(t, "another one is for no Windows", d.gotSnippet(seed.Snippet(t, d.db, "motd").ID).ForWindows, false)
}

// What installs a Windows can also be the answer file of a group, or of one machine.
func TestWhatWindowsPERunsIsNeededForThoseWithAnswersOfTheirOwn(t *testing.T) {
	d := start(t)
	runs := seed.Snippet(t, d.db, library.WindowsInstall)
	answers := seed.Template(t, d.db, "windows-unattend", func(f *models.Template) { f.Format = models.FormatUnattend })
	entry := func(name string) *models.BootEntry {
		return seed.Entry(t, d.db, name, func(e *models.BootEntry) { e.Method = models.MethodWindows })
	}
	entry("Windows 7")
	by, has := func(e *models.BootEntry) func(*models.Machine) {
		return func(m *models.Machine) { m.BootEntryID = &e.ID }
	}, func(m *models.Machine) { m.TemplateID = &answers.ID }
	desks := seed.Group(t, d.db, "Desks", func(g *models.Group) { g.BootEntryID, g.TemplateID = &entry("Windows 8").ID, &answers.ID })
	bare := seed.Group(t, d.db, "Bare", func(g *models.Group) { g.BootEntryID = &entry("Windows 9").ID })
	seed.Machine(t, d.db, "of the group's", by(entry("Windows 10")), func(m *models.Machine) { m.GroupID = &desks.ID })
	seed.Machine(t, d.db, "of its own", by(entry("Windows 11")), has)
	seed.Machine(t, d.db, "of its own, by its group", has, func(m *models.Machine) { m.GroupID = &bare.ID })
	seed.Machine(t, d.db, "of nobody's", by(entry("Windows 12")))
	var needs []string
	for _, one := range d.gotSnippet(runs.ID).IncludedBy {
		needs = append(needs, one.Name)
	}
	check.Equal(t, "who needs it", needs, []string{"Windows 8", "Windows 9", "Windows 10", "Windows 11"})
}
