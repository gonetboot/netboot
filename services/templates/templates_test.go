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
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	change  = templates.Change
	file    = templates.Template
	snippet = templates.Snippet
)

// desk is where a test writes files.
type desk struct {
	*templates.Service

	t      *testing.T
	db     *gorm.DB
	log    *logbook.Book
	faults *testsupport.Faults
}

// start begins with no files. What Netboot comes with is there to be put back, if a test says
// what that is.
func start(t *testing.T, shipped ...*library.Library) *desk {
	t.Helper()
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	files := &library.Library{}
	if len(shipped) > 0 {
		files = shipped[0]
	}
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))
	return &desk{Service: templates.New(gdb, log, files), t: t, db: gdb, log: book, faults: testsupport.FaultsIn(t, gdb)}
}

// said is the last line of the log.
func (d *desk) said() string {
	lines, _ := d.log.Lines(logbook.Look{Limit: 1})
	if len(lines) == 0 {
		return ""
	}
	return lines[0].Message + ": " + lines[0].Details
}

// survives does something with the database failing at each statement of it, and then for real.
func survives[T any](d *desk, do func() (T, error)) T {
	d.t.Helper()
	var got T
	d.faults.Each(d.t, func() (err error) {
		got, err = do()
		return err
	})
	return got
}

func (d *desk) got(id uint64) *file {
	d.t.Helper()
	return check.Must[*file](d.t)(d.Get(d.t.Context(), id))
}

func (d *desk) gotSnippet(id uint64) *snippet {
	d.t.Helper()
	return check.Must[*snippet](d.t)(d.GetSnippet(d.t.Context(), id))
}

func TestATemplateIsKeptAsItWasWritten(t *testing.T) {
	d := start(t)
	made := survives(d, func() (*file, error) {
		return d.Add(t.Context(), change{
			Name: new(" Web servers "), Comment: new(" One\r\nTwo "), Format: new(models.FormatKickstart), Body: new("text\r\n  reboot \n\n"),
		})
	})
	check.Equal(t, "its name and what is said of it", []string{made.Name, made.Comment}, []string{"Web servers", "One\nTwo"})
	check.Equal(t, "what is in it, to the byte", made.Body, "text\r\n  reboot \n\n")
	check.Equal(t, "what the log says", d.said(), `a template was added: template="Web servers"`)
	check.Equal(t, "as it is read again", d.got(made.ID).Template, made.Template)
	check.Equal(t, "what it was", []any{made.Starter, made.AsItCame, made.System}, []any{"", false, ""})

	changed := survives(d, func() (*file, error) { return d.Change(t.Context(), made.ID, change{Body: new("")}) })
	check.Equal(t, "nothing else was changed", []any{changed.Name, changed.Comment, changed.Format, changed.Body}, []any{"Web servers", "One\nTwo", models.FormatKickstart, ""})
	check.Equal(t, "when it was made", changed.CreatedAt, made.CreatedAt)
	check.Equal(t, "what the log says then", d.said(), `a template was changed: template="Web servers"`)

	survives(d, func() (any, error) { return nil, d.Delete(t.Context(), made.ID) })
	check.Equal(t, "what the log says at the end", d.said(), `a template was deleted: template="Web servers"`)
	for _, err := range []error{
		d.Delete(t.Context(), made.ID),
		func() error { _, err := d.Get(t.Context(), made.ID); return err }(),
		func() error { _, err := d.Change(t.Context(), made.ID, change{}); return err }(),
		func() error { _, err := d.Draft(t.Context(), made.ID, change{}); return err }(),
	} {
		check.Code(t, err, apierr.CodeNotFound)
		check.Fails(t, err, "This template is not here.")
	}
}

func TestWhatIsWrongWithAFileIsSaidAtItsField(t *testing.T) {
	d := start(t)
	seed.Template(t, d.db, "debian-preseed")
	seed.Snippet(t, d.db, "find-disk")
	seed.Snippet(t, d.db, "…")
	good := func(more change) change {
		if more.Name == nil {
			more.Name = new("new")
		}
		if more.Format == nil {
			more.Format = new(models.FormatOther)
		}
		return more
	}
	type wrong struct {
		what        change
		field, word string
	}
	for _, c := range []wrong{
		{change{Name: new(" ")}, "name", "It needs a name."},
		{change{Comment: new("a\x07b")}, "comment", "cannot be seen"},
		{change{Format: new(models.Format("yaml"))}, "format", "There is no such format. It can be one of "},
		{change{Body: new(strings.Repeat("ä", models.BodySize/2) + "a")}, "body", "A file may be 1 MB at most."},
		{change{Body: new("a\nb\x00c")}, "body", "This is not text."},
	} {
		_, err := d.Add(t.Context(), good(c.what))
		check.Field(t, err, c.field, c.word)
		_, err = d.AddSnippet(t.Context(), good(c.what))
		check.Field(t, err, c.field, c.word)
	}
	for _, c := range []wrong{
		{change{Name: new("Debian-Preseed")}, "name", "There is a template called debian-preseed already."},
		{change{Name: new("debian preseed")}, "name", "There is a template called debian-preseed already, and their pages would have the same address."},
		{change{Format: new(models.FormatAny)}, "format", "preseed, kickstart, cloud-init, autoyast, unattend, ignition, other."},
	} {
		_, err := d.Add(t.Context(), good(c.what))
		check.Field(t, err, c.field, c.word)
	}
	for name, why := range map[string]string{
		"FIND-DISK": "There is a snippet called find-disk already.", "Find disk": "already, and their pages would have the same address.",
		"find disk é": "There is a snippet called find-disk already, and files could mean either.",
	} {
		_, err := d.AddSnippet(t.Context(), good(change{Name: &name}))
		check.Field(t, err, "name", why)
	}
	for _, name := range []string{`my "best"`, `a\b`} {
		_, err := d.AddSnippet(t.Context(), good(change{Name: &name}))
		check.Field(t, err, "name", "because a file has the name in quotes")
	}

	_, err := d.Add(t.Context(), change{Name: new(""), Format: new(models.Format("")), Body: new("\x00")})
	check.Equal(t, "how much is wrong at once", len(apierr.FieldsOf(err)), 3)

	// None of these is one of those.
	for _, name := range []string{"debian preseed é", `my "best"`, "—"} {
		check.Must[*file](t)(d.Add(t.Context(), good(change{Name: &name, Body: new(strings.Repeat("a", models.BodySize))})))
	}
	for _, name := range []string{"find-disks", "find_disk", "debian-preseed"} {
		check.Must[*snippet](t)(d.AddSnippet(t.Context(), good(change{Name: &name, Format: new(models.FormatAny)})))
	}
}

func TestNobodyWritesOverWhatSomebodyElseHasSaved(t *testing.T) {
	d := start(t)
	row := seed.Template(t, d.db, "debian")
	opened := templates.Version(d.got(row.ID).Template)
	save := func(version string, to change) error {
		to.Version = version
		_, err := d.Change(t.Context(), row.ID, to)
		return err
	}

	check.OK(t, save(opened, change{Body: new("mine\n")}))
	err := save(opened, change{Body: new("theirs\n")})
	check.Code(t, err, apierr.CodeConflict)
	check.Fails(t, err, "This template has been saved since you opened it.")
	check.Equal(t, "what is here", d.got(row.ID).Body, "mine\n")

	// Whoever has seen what is here now may say that theirs goes over it.
	check.OK(t, save(templates.Version(d.got(row.ID).Template), change{Body: new("theirs\n")}))
	check.OK(t, save("", change{Body: new("a script's\n")}))
	check.Equal(t, "what is here then", d.got(row.ID).Body, "a script's\n")

	// Each of these is something that somebody else has not seen.
	for what, to := range map[string]change{"name": {Name: new("Debian 13")}, "comment": {Comment: new("New")}, "format": {Format: new(models.FormatOther)}} {
		before := templates.Version(d.got(row.ID).Template)
		check.OK(t, save(before, to))
		check.True(t, "another "+what+" is another version", templates.Version(d.got(row.ID).Template) != before)
		check.Code(t, save(before, change{}), apierr.CodeConflict)
	}

	piece := seed.Snippet(t, d.db, "motd")
	_, err = d.ChangeSnippet(t.Context(), piece.ID, change{Version: opened})
	check.Fails(t, err, "This snippet has been saved since you opened it.")
}

func TestOfThoseThatSaveAtOnceOneDoes(t *testing.T) {
	d := start(t)
	row := seed.Template(t, d.db, "debian")
	opened := templates.Version(d.got(row.ID).Template)
	var all sync.WaitGroup
	failed := make([]error, 4)
	for n := range failed {
		all.Go(func() {
			_, failed[n] = d.Change(t.Context(), row.ID, change{Body: new(strings.Repeat("a", n+1)), Version: opened})
		})
	}
	all.Wait()
	saved := 0
	for _, err := range failed {
		if err == nil {
			saved++
		} else {
			check.Code(t, err, apierr.CodeConflict)
		}
	}
	check.Equal(t, "how many were saved", saved, 1)
}

func TestAListShowsHowEachFileBeginsAndWhoUsesIt(t *testing.T) {
	d := start(t, &library.Library{Starters: []library.File{
		{Name: "arch", Format: models.FormatOther, System: "arch", Text: "#!/bin/sh\r\n# It installs Arch.\n\necho arch\r\n# {{ disk }}\n"},
		{Name: "debian", Format: models.FormatPreseed, System: "debian", Text: "d-i\n"},
		{Name: "rhel", Format: models.FormatKickstart, System: "rhel", Text: "text\n"},
	}})
	check.OK(t, d.Bring(t.Context()))
	check.OK(t, d.db.Model(&models.Template{}).Where("name = ?", "rhel").Updates(map[string]any{"name": "Servers", "body": "text\nreboot\n"}).Error)
	long := strings.Repeat("ä", 200) + "\n\n" + strings.Repeat("line\n", 40)
	mine := seed.Template(t, d.db, "answers-9", func(f *models.Template) { f.Body, f.Format = long, models.FormatOther })
	seed.Template(t, d.db, "answers-10", func(f *models.Template) { f.Body, f.Format = "", models.FormatKickstart })
	seed.Template(t, d.db, "answers-11", func(f *models.Template) { f.Body = "" })
	using := func(id uint64, icon string) func(*models.BootEntry) {
		return func(e *models.BootEntry) { e.TemplateID, e.Icon = &id, icon }
	}
	all := survives(d, func() ([]file, error) { return d.List(t.Context()) })
	id := map[string]uint64{}
	for _, one := range all {
		id[one.Name] = one.ID
	}
	seed.Entry(t, d.db, "Proxmox 9", using(mine.ID, "proxmox"))
	seed.Entry(t, d.db, "Proxmox 10", using(mine.ID, "other"))
	rocky := seed.Entry(t, d.db, "Rocky 9", using(id["Servers"], "rocky"))
	seed.Entry(t, d.db, "Something", using(id["debian"], "other"))
	seed.Entry(t, d.db, "Memtest")
	bench := seed.Group(t, d.db, "Bench", func(g *models.Group) { g.BootEntryID = &rocky.ID })
	seed.Group(t, d.db, "Rack 10", func(g *models.Group) { g.TemplateID = new(id["answers-10"]) })
	seed.Group(t, d.db, "Rack 9", func(g *models.Group) { g.TemplateID = new(id["answers-10"]) })
	for _, name := range []string{"bench10", "bench9"} {
		seed.Machine(t, d.db, name, func(m *models.Machine) { m.GroupID, m.TemplateID = &bench.ID, new(id["answers-10"]) })
	}
	seed.Machine(t, d.db, "bench11", func(m *models.Machine) { m.GroupID, m.TemplateID = &bench.ID, new(id["answers-11"]) })

	type seen struct {
		Beginning, System string
		AsItCame          bool
		Uses              []string
	}
	got := map[string]seen{}
	var order []string
	for _, one := range check.Must[[]file](t)(d.List(t.Context())) {
		var by []string
		for _, entry := range one.Entries {
			by = append(by, entry.Name+" "+entry.Icon)
		}
		for _, group := range one.Groups {
			by = append(by, group.Name)
		}
		for _, machine := range one.Machines {
			by = append(by, machine.Name)
		}
		order = append(order, one.Name)
		got[one.Name] = seen{one.Body, one.System, one.AsItCame, by}
		check.Equal(t, one.Name+" by itself is used by the same", d.got(one.ID).Uses, one.Uses)
	}
	check.Equal(t, "in which order they come", order, []string{"answers-9", "answers-10", "answers-11", "arch", "debian", "Servers"})
	check.Equal(t, "what is seen of each", got, map[string]seen{
		"answers-9":  {strings.Repeat("ä", 80) + "\n\n" + strings.TrimSpace(strings.Repeat("line\n", 12)), "proxmox", false, []string{"Proxmox 9 proxmox", "Proxmox 10 other"}},
		"answers-10": {"", "rocky", false, []string{"Rack 9", "Rack 10", "bench9", "bench10"}},
		"answers-11": {"", "", false, []string{"bench11"}}, // Rocky's installer cannot read a preseed.
		"arch":       {"echo arch\n# {{ disk }}\n", "arch", true, nil},
		"debian":     {"d-i\n", "debian", true, []string{"Something other"}},
		"Servers":    {"text\nreboot\n", "rocky", false, []string{"Rocky 9 rocky"}},
	})
	check.Equal(t, "all of what is in one", d.got(mine.ID).Body, long)
}

func TestAFileIsShownFromWhereItSaysSomething(t *testing.T) {
	d := start(t)
	for body, want := range map[string]string{
		"#cloud-config\n# Ubuntu.\nautoinstall:\n  # One.\n":                "autoinstall:\n  # One.\n",
		"<?xml version=\"1.0\"?>\n<!--\n  Windows.\n\n-->\n{% set a = 1 %}": "{% set a = 1 %}",
		"{# A\nremark #}\n\n  text\n":                                       "  text\n",
		"# Nothing but\n# a remark":                                         "# Nothing but\n# a remark",
		"#":                                                                 "#",
		"<!-- without an end\ntext\n":                                       "<!-- without an end\ntext\n",
		"":                                                                  "",
	} {
		check.OK(t, d.db.Delete(&models.Template{}, "1 = 1").Error)
		seed.Template(t, d.db, "one", func(f *models.Template) { f.Body = body })
		check.Equal(t, fmt.Sprintf("the beginning of %.20q", body), check.Must[[]file](t)(d.List(t.Context()))[0].Body, want)
	}
}

func TestATemplateThatIsUsedStays(t *testing.T) {
	d := start(t)
	row := seed.Template(t, d.db, "debian")
	first := seed.Entry(t, d.db, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &row.ID })
	err := d.Delete(t.Context(), row.ID)
	check.Code(t, err, apierr.CodeInUse)
	check.Fails(t, err, "It is still chosen for the boot entry Debian 13. Choose another one there first.")
	second := seed.Entry(t, d.db, "Debian 12", func(e *models.BootEntry) { e.TemplateID = &row.ID })
	web := seed.Group(t, d.db, "Web servers", func(g *models.Group) { g.TemplateID = &row.ID })
	web01 := seed.Machine(t, d.db, "web01", func(m *models.Machine) { m.TemplateID = &row.ID })
	check.Fails(t, d.Delete(t.Context(), row.ID),
		"It is still chosen for the boot entries Debian 12 and Debian 13, the group Web servers and the machine web01. Choose another one there first.")

	check.OK(t, d.db.Delete([]*models.BootEntry{first, second}).Error)
	check.Fails(t, d.Delete(t.Context(), row.ID), "It is still chosen for the group Web servers and the machine web01.")
	check.OK(t, d.db.Delete(web).Error)
	check.Fails(t, d.Delete(t.Context(), row.ID), "It is still chosen for the machine web01.")
	check.OK(t, d.db.Delete(web01).Error)
	check.OK(t, d.Delete(t.Context(), row.ID))
}

func TestADraftIsCheckedAndNotSaved(t *testing.T) {
	d := start(t)
	row := seed.Template(t, d.db, "debian")
	draft := survives(d, func() (*file, error) { return d.Draft(t.Context(), row.ID, change{Body: new("other\n")}) })
	check.Equal(t, "what it would be", []string{draft.Name, draft.Body}, []string{"debian", "other\n"})
	check.Equal(t, "what it is", d.got(row.ID).Body, row.Body)
	_, err := d.Draft(t.Context(), row.ID, change{Body: new("\x00")})
	check.Field(t, err, "body", "This is not text.")
}

// Whoever has a machine start something once has not said that it may lose what is on its disk. That
// a file can be read by its installer from now on is no reason either.
func TestNoMachineInstallsBecauseAFileIsInAnotherFormat(t *testing.T) {
	d := start(t)
	webs := seed.Template(t, d.db, "web-answers", func(f *models.Template) { f.Format = models.FormatKickstart })
	rocky := seed.Entry(t, d.db, "Rocky 10", func(e *models.BootEntry) { e.Cmdline = "inst.ks={{ autoinstall_url }}" })
	debian := seed.Entry(t, d.db, "Debian 13", func(e *models.BootEntry) { e.Cmdline = "url={{ autoinstall_url }}" })
	web := seed.Group(t, d.db, "Web servers", func(g *models.Group) { g.BootEntryID, g.TemplateID = &rocky.ID, &webs.ID })
	web01 := seed.Machine(t, d.db, "web01", func(m *models.Machine) { m.GroupID, m.BootEntryID = &web.ID, &debian.ID })
	after := func(do func() (*file, error)) models.NextBoot {
		t.Helper()
		check.OK(t, d.db.Model(web01).UpdateColumn("next_boot", models.BootSystem).Error)
		_ = check.Must[*file](t)(do())
		var is models.Machine
		check.OK(t, d.db.Take(&is, web01.ID).Error)
		return is.NextBoot
	}
	check.Equal(t, "with another text", after(func() (*file, error) { return d.Change(t.Context(), webs.ID, change{Body: new("text\n")}) }), models.BootSystem)
	check.Equal(t, "in a format that it cannot read either",
		after(func() (*file, error) {
			return d.Change(t.Context(), webs.ID, change{Format: new(models.FormatAutoYaST)})
		}), models.BootSystem)
	check.Equal(t, "in one that it can",
		after(func() (*file, error) {
			return d.Change(t.Context(), webs.ID, change{Format: new(models.FormatPreseed)})
		}), models.BootOwnDisk)
	check.Equal(t, "once it was to install anyway",
		after(func() (*file, error) { return d.Change(t.Context(), webs.ID, change{Format: new(models.FormatOther)}) }), models.BootSystem)

	_ = check.Must[*file](t)(d.Change(t.Context(), webs.ID, change{Format: new(models.FormatKickstart)}))
	check.Equal(t, "by whoever sees to that",
		after(func() (*file, error) { return d.Put(t.Context(), webs.ID, change{Format: new(models.FormatPreseed)}) }), models.BootSystem)
	d.faults.Each(t, func() error {
		_, err := d.Change(t.Context(), webs.ID, change{Format: new(models.FormatPreseed)})
		return err
	})
}
