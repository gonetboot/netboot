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

package entries_test

import (
	"io"
	"log/slog"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	change = entries.Change
	texts  = map[string]string
)

type here struct {
	*entries.Service

	t   *testing.T
	db  *gorm.DB
	log *logbook.Book
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))
	return &here{Service: entries.New(gdb, log, states.New(gdb)), t: t, db: gdb, log: book}
}

// add makes an entry of a method, with whatever else a test says of it.
func (h *here) add(name string, method models.Method, more change) (*entries.Entry, error) {
	more.Name, more.Method = &name, &method
	if more.Arch == nil {
		more.Arch = new(models.ArchX8664)
	}
	return h.Add(h.t.Context(), more)
}

func (h *here) added(name string, method models.Method, more change) *entries.Entry {
	h.t.Helper()
	return check.Must[*entries.Entry](h.t)(h.add(name, method, more))
}

func (h *here) changed(id uint64, to change) *entries.Entry {
	h.t.Helper()
	return check.Must[*entries.Entry](h.t)(h.Change(h.t.Context(), id, to))
}

// loads is what an entry has machines load.
type loads struct {
	Kernel      string
	Initrds     []string
	Shim        string
	Cmdline     string
	Files       texts
	WimbootArgs string
	Image       string
	Script      string
}

func loadsOf(e *entries.Entry) loads {
	return loads{e.Kernel, e.Initrds, e.Shim, e.Cmdline, e.Files, e.WimbootArgs, e.Image, e.Script}
}

func TestAnEntryHasOnlyWhatItsMethodUses(t *testing.T) {
	h := start(t)
	windows := texts{"bootmgr": "/w/bootmgr", "bcd": "/w/bcd", "boot.sdi": "/w/boot.sdi", "boot.wim": "/w/boot.wim", "winpeshl.ini": "/w/winpeshl.ini"}
	all := change{
		Kernel: new("/media/vmlinuz"), Initrds: &[]string{"/media/amd-ucode.img", "https://example.net/initrd.gz"},
		Shim: new(" /media/shim.efi "), Cmdline: new("auto=true"),
		Files: &windows, WimbootArgs: new("pause gui"),
		Image: new("tftp://10.20.0.5/memtest.iso"), Script: new("#!ipxe\nshell"),
	}
	want := map[models.Method]loads{
		models.MethodLinux: {
			Kernel: "/media/vmlinuz", Initrds: []string{"/media/amd-ucode.img", "https://example.net/initrd.gz"},
			Shim: "/media/shim.efi", Cmdline: "auto=true", Files: texts{},
		},
		models.MethodWindows: {Initrds: []string{}, Files: windows, WimbootArgs: "pause gui"},
		models.MethodImage:   {Initrds: []string{}, Files: texts{}, Image: "tftp://10.20.0.5/memtest.iso"},
		models.MethodScript:  {Initrds: []string{}, Files: texts{}, Script: "#!ipxe\nshell"},
	}
	for _, method := range models.Methods {
		made := h.added("As "+string(method), method, all)
		check.Equal(t, "what is there of "+made.Name, loadsOf(made), want[method])
		check.Equal(t, "what it lacks", made.Lacks(), []string(nil))
	}

	// Of what it was before, nothing stays, and nothing of it comes back.
	was := h.added("Rescue", models.MethodLinux, all)
	got := h.changed(was.ID, change{Method: new(models.MethodImage)})
	check.Equal(t, "what is left of it", loadsOf(got), loads{Initrds: []string{}, Files: texts{}})
	got = h.changed(was.ID, change{Method: new(models.MethodLinux)})
	check.Equal(t, "what came back", loadsOf(got), loads{Initrds: []string{}, Files: texts{}})
}

func TestAnEntryIsKeptAsItWasMeant(t *testing.T) {
	h := start(t)
	debian := h.added(" Debian 13 ", models.MethodLinux, change{
		Description: new(" One\r\nTwo "), Icon: new("debian"), Kernel: new(" /media/vmlinuz "), Initrds: &[]string{" /a.img ", "", "/b.img"},
		Cmdline: new("quiet \\\n  splash"), Variables: &texts{"disk": "sda", "packages": " htop "},
	})
	check.Equal(t, "its name, what it is for, and its icon", []string{debian.Name, debian.Description, debian.Icon}, []string{"Debian 13", "One\nTwo", "debian"})
	check.Equal(t, "what it loads", loadsOf(debian), loads{
		Kernel: "/media/vmlinuz", Initrds: []string{"/a.img", "/b.img"}, Cmdline: "quiet splash", Files: texts{},
	})
	check.Equal(t, "its variables", debian.Variables, texts{"disk": "/dev/sda", "packages": "htop"})
	check.Equal(t, "as it is read again", check.Must[*entries.Entry](t)(h.Get(t.Context(), debian.ID)).BootEntry, debian.BootEntry)

	windows := h.added("Windows", models.MethodWindows, change{Files: &texts{"BCD": " /w/BCD ", " Boot.wim ": "/w/boot.wim", "wimboot": "/w/wimboot", "bootmgr": " ", "": ""}})
	check.Equal(t, "its files, by the names that are looked for", windows.Files, texts{"bcd": "/w/BCD", "boot.wim": "/w/boot.wim", "wimboot": "/w/wimboot"})
	check.Equal(t, "without an icon", windows.Icon, "other")

	script := h.added("Own", models.MethodScript, change{Script: new("#!ipxe \r\n# Größe\r\n\techo ${net0/mac}\r\n\r\n")})
	check.Equal(t, "the script", script.Script, "#!ipxe \n# Größe\n\techo ${net0/mac}")

	// What nobody spoke of stays.
	before := debian.CreatedAt.Add(-time.Hour)
	check.OK(t, h.db.Model(&models.BootEntry{}).Where("id = ?", debian.ID).UpdateColumn("updated_at", before).Error)
	got := h.changed(debian.ID, change{Description: new("")})
	check.Equal(t, "what was taken away", got.Description, "")
	check.Equal(t, "what stayed", []any{got.Name, got.Icon, loadsOf(got), got.Variables}, []any{debian.Name, debian.Icon, loadsOf(debian), debian.Variables})
	check.True(t, "it says when it was changed, and when it was made", got.UpdatedAt.After(before) && got.CreatedAt.Equal(debian.CreatedAt))
}

func TestAnEntryCanBeKeptBeforeItIsFinished(t *testing.T) {
	h := start(t)
	for method, lacks := range map[models.Method][]string{
		models.MethodLinux: {"kernel"}, models.MethodWindows: {"bootmgr", "bcd", "boot.sdi", "boot.wim"},
		models.MethodImage: {"image"}, models.MethodScript: {"script"},
	} {
		check.Equal(t, string(method), h.added("As "+string(method), method, change{}).Lacks(), lacks)
	}
	begun := h.added("Begun", models.MethodScript, change{Script: new("#!ipxe\n\n")})
	check.Equal(t, "with nothing but the first line of a script", begun.Lacks(), []string{"script"})

	got := h.changed(begun.ID, change{Script: new("#!ipxe\nshell")})
	check.Equal(t, "once it is written", got.Lacks(), []string(nil))
	for _, each := range check.Must[[]entries.Entry](t)(h.List(t.Context())) {
		check.Equal(t, each.Name+" is finished", each.Lacks() == nil, each.Name == "Begun")
	}
}

func TestWhatIsThereHasToBeRight(t *testing.T) {
	h := start(t)
	long := strings.Repeat("a", 1990)
	var many []string
	lots := texts{}
	for i := range 34 {
		at := "/" + long + strings.Repeat("b", i/10) + string(rune('0'+i%10))
		many = append(many, at)
		lots["file"+at[len(at)-5:]] = at
	}
	linux, windows, image, script := models.MethodLinux, models.MethodWindows, models.MethodImage, models.MethodScript
	for _, each := range []struct {
		method     models.Method
		say        change
		field, why string
	}{
		{"pxelinux", change{}, "method", "linux, wimboot, iso or ipxe"},
		{linux, change{Arch: new(models.Arch("m68k"))}, "arch", "x86_64, aarch64, i386 or arm"},
		{linux, change{Icon: new("beos")}, "icon", "There is no such icon. It can be one of debian, ubuntu,"},
		{linux, change{Description: new("a\x00b")}, "description", "cannot be seen"},
		{linux, change{Variables: &texts{"firmware": "legacy"}}, "variables", "firmware is uefi or bios."},
		{linux, change{TemplateID: new(new(uint64(404)))}, "template_id", "This answer file is not here."},

		{linux, change{Kernel: new("netboot/files/vmlinuz")}, "kernel", "This is neither a path on this server, which begins with /, nor an http, https or tftp address."},
		{linux, change{Kernel: new("ftp://netboot/vmlinuz")}, "kernel", "nor an http, https or tftp address"},
		{linux, change{Kernel: new("http:/netboot/vmlinuz")}, "kernel", "nor an http, https or tftp address"},
		{linux, change{Kernel: new("http:///vmlinuz")}, "kernel", "This names no server to fetch it from"},
		{linux, change{Kernel: new("http://:8080/vmlinuz")}, "kernel", "names no server"},
		{linux, change{Kernel: new("http://[10.20/vmlinuz")}, "kernel", "names no server"},
		{linux, change{Kernel: new("/media/my vmlinuz")}, "kernel", "This has a space in it. Write %20 for one."},
		{linux, change{Kernel: new("/media/\x01vmlinuz")}, "kernel", "cannot be seen"},
		{linux, change{Kernel: new("/media/\xffvmlinuz")}, "kernel", "cannot be seen"},
		{linux, change{Kernel: new("/" + strings.Repeat("a", 2000))}, "kernel", "2000 characters at most"},
		{linux, change{Initrds: &[]string{"/a.img", "b.img"}}, "initrds", "“b.img” is neither a path on this server"},
		{linux, change{Initrds: &many}, "initrds", "There is room for 64 KB."},
		{linux, change{Shim: new("shim.efi")}, "shim", "This is neither a path on this server"},
		{linux, change{Cmdline: new("a\x00b")}, "cmdline", "cannot be seen"},

		{windows, change{Files: &texts{"bcd": "BCD"}}, "files", "“BCD” is neither a path on this server"},
		{windows, change{Files: &texts{"BCD": "/a", "bcd": "/b"}}, "files", "bcd is there twice."},
		{windows, change{Files: &texts{" ": "/a"}}, "files", "Each file needs a name."},
		{windows, change{Files: &texts{"boot/bcd": "/a"}}, "files", "“boot/bcd” can’t be the name of a file."},
		{windows, change{Files: &texts{`boot\bcd`: "/a"}}, "files", "It takes no path and no space."},
		{windows, change{Files: &texts{"boot sdi": "/a"}}, "files", "can’t be the name"},
		{windows, change{Files: &texts{"boot\x00": "/a"}}, "files", "can’t be the name"},
		{windows, change{Files: &lots}, "files", "There is room for 64 KB."},
		{windows, change{WimbootArgs: new(strings.Repeat("a", 2049))}, "wimboot_args", "2048 characters"},

		{image, change{Image: new("memtest.iso")}, "image", "This is neither a path on this server"},

		{script, change{Script: new("chain http://boot.example.net\n")}, "script", "It has to begin with #!ipxe"},
		{script, change{Script: new("#!ipxescript\nshell")}, "script", "It has to begin with #!ipxe"},
		{script, change{Script: new("#!ipxe\n" + strings.Repeat("a", 64<<10))}, "script", "64 KB at most"},
		{script, change{Script: new("#!ipxe\necho \x07")}, "script", "cannot be seen"},
	} {
		_, err := h.add("Wrong", each.method, each.say)
		check.Field(t, err, each.field, each.why)
	}
	check.Equal(t, "what was kept of all that", len(check.Must[[]entries.Entry](t)(h.List(t.Context()))), 0)

	// What the method has no use for is not looked at: it goes anyway.
	h.added("Right", image, change{Kernel: new("vmlinuz"), Script: new("shell")})

	_, err := h.Add(t.Context(), change{Kernel: new("x"), Slug: new("Not one"), Icon: new("beos")})
	check.Equal(t, "all of it at once", slices.Sorted(maps.Keys(apierr.FieldsOf(err))), []string{"arch", "icon", "method", "name", "slug"})
}

func TestTheTablesHoldAllThatMayBeSaid(t *testing.T) {
	h := start(t)
	initrds, lots := make([]string, 32), texts{}
	for i := range initrds {
		initrds[i] = "/" + strings.Repeat("a", 1999)
		lots[strings.Repeat("b", i+1)] = initrds[i][:1980]
	}
	script := "#!ipxe\n" + strings.Repeat("ü", (64<<10-7)/2)
	for _, want := range []change{
		{Method: new(models.MethodLinux), Initrds: &initrds, Kernel: &initrds[0], Cmdline: new(strings.Repeat("ü", 2048))},
		{Method: new(models.MethodWindows), Files: &lots}, {Method: new(models.MethodScript), Script: &script},
	} {
		made := h.added("With a lot of "+string(*want.Method), *want.Method, want)
		check.True(t, made.Name+" is read as it was written", reflect.DeepEqual(
			loadsOf(check.Must[*entries.Entry](t)(h.Get(t.Context(), made.ID))), loadsOf(made)))
	}
}

func TestThereIsOneOfEachNameWhateverTheCase(t *testing.T) {
	h := start(t)
	uber := h.added("Überall", models.MethodLinux, change{})
	_, err := h.add("ÜBERALL", models.MethodLinux, change{})
	check.Field(t, err, "name", "There is a boot entry called Überall already.")
	other := h.added("Debian", models.MethodLinux, change{})
	_, err = h.Change(t.Context(), other.ID, change{Name: new("überall")})
	check.Field(t, err, "name", "Überall")
	_, err = h.add("(überall)", models.MethodLinux, change{})
	check.Field(t, err, "name", "There is a boot entry called Überall already, and their pages would have the same address.")
	check.Equal(t, "it can be written another way itself", h.changed(uber.ID, change{Name: new("ÜBERALL")}).Name, "ÜBERALL")
}

func TestWhatAnEntryIsStoredAsFollowsFromItsName(t *testing.T) {
	h := start(t)
	arm := new(models.ArchAArch64)
	for _, each := range []struct {
		name string
		arch *models.Arch
		slug string
	}{
		{"Debian 13", nil, "debian-13"},
		{"Debian 13 東京", nil, "debian-13-x86_64"},
		{"Debian 13 大阪", nil, "debian-13-x86_64-2"},
		{"京都 Debian 13", nil, "debian-13-x86_64-3"},
		{"Debian 13 京都", arm, "debian-13-aarch64"},
		{"デビアン", nil, "x86_64"},
		{strings.Repeat("ab ", 80), nil, strings.Repeat("ab-", 66) + "ab"},
		{strings.Repeat("ab.", 84), nil, strings.Repeat("ab.", 66) + "ab"},
		{strings.Repeat("ab ", 82), nil, strings.Repeat("ab-", 67) + "x86_64"},
	} {
		check.Equal(t, each.name, h.added(each.name, models.MethodLinux, change{Arch: each.arch}).Slug, each.slug)
	}

	entry := h.added("Trixie", models.MethodLinux, change{Slug: new(" debian_13.1 ")})
	check.Equal(t, "as somebody chose", entry.Slug, "debian_13.1")
	check.Equal(t, "under another name", h.changed(entry.ID, change{Name: new("Forky")}).Slug, "debian_13.1")
	check.Equal(t, "as somebody chose later", h.changed(entry.ID, change{Slug: new("debian-14")}).Slug, "debian-14")
	for slug, why := range map[string]string{
		"debian-13":              "Debian 13 is stored as this already.",
		"Debian 14":              "small letters, digits, dots, hyphens and underscores, such as debian-14.",
		"-debian":                "such as debian.",
		"../..":                  "such as debian-13.",
		strings.Repeat("a", 256): "255 characters at most",
	} {
		_, err := h.Change(t.Context(), entry.ID, change{Slug: &slug})
		check.Field(t, err, "slug", why)
	}
	check.Equal(t, "once nobody chooses any more", h.changed(entry.ID, change{Slug: new("")}).Slug, "forky")
}

func TestWhoBootsAnEntry(t *testing.T) {
	h := start(t)
	answers := seed.Template(t, h.db, "debian-preseed")
	debian := h.added("Debian 13", models.MethodLinux, change{Kernel: new("/vmlinuz"), TemplateID: new(&answers.ID)})
	rescue := h.added("Debian 9 rescue", models.MethodLinux, change{})
	web := seed.Group(t, h.db, "Web servers", func(g *models.Group) { g.BootEntryID = &debian.ID })
	seed.Group(t, h.db, "Bench", func(g *models.Group) { g.BootEntryID = &debian.ID })
	seed.Group(t, h.db, "Storage")
	in := func(group *models.Group) func(*models.Machine) {
		return func(m *models.Machine) { m.GroupID = &group.ID }
	}
	itself := func(entry *entries.Entry) func(*models.Machine) {
		return func(m *models.Machine) { m.BootEntryID = &entry.ID }
	}
	seed.Machine(t, h.db, "web10", in(web))
	seed.Machine(t, h.db, "web9", in(web))
	seed.Machine(t, h.db, "web11", in(web), itself(rescue))
	seed.Machine(t, h.db, "bench01", itself(debian))
	seed.Machine(t, h.db, "db01")

	named := func(machines []states.Machine) (all []string) {
		for _, m := range machines {
			all = append(all, m.Name)
		}
		return all
	}
	all := check.Must[[]entries.Entry](t)(h.List(t.Context()))
	check.Equal(t, "the list, by name", []string{all[0].Name, all[1].Name}, []string{"Debian 9 rescue", "Debian 13"})
	check.Equal(t, "who boots the one", named(all[0].Machines), []string{"web11"})
	check.Equal(t, "who boots the other", named(all[1].Machines), []string{"bench01", "web9", "web10"})
	check.True(t, "one only starts", all[0].Template == nil)
	check.Equal(t, "by which answers the other installs", all[1].Template.Name, "debian-preseed")
	check.Equal(t, "what it lacks", all[0].Lacks(), []string{"kernel"})

	one := check.Must[*entries.Entry](t)(h.Get(t.Context(), debian.ID))
	check.Equal(t, "who boots it", named(one.Machines), []string{"bench01", "web9", "web10"})
	check.Equal(t, "through which groups", []string{one.Groups[0].Name, one.Groups[1].Name}, []string{"Bench", "Web servers"})
	check.Equal(t, "they say how they are doing", one.Machines[0].State, states.OwnDisk)
}

func TestAnEntryThatSomethingIsSetToStays(t *testing.T) {
	h := start(t)
	entry := h.added("Debian 13", models.MethodLinux, change{})
	set := func(m *models.Machine) { m.BootEntryID = &entry.ID }
	refused := func(words string) {
		t.Helper()
		err := h.Delete(t.Context(), entry.ID)
		check.Code(t, err, apierr.CodeInUse)
		check.Equal(t, "what is said", err.Error(), "It is still set for "+words+". Choose something else there first.")
	}

	web := seed.Group(t, h.db, "Web servers", func(g *models.Group) { g.BootEntryID = &entry.ID })
	seed.Machine(t, h.db, "web01", func(m *models.Machine) { m.GroupID = &web.ID }) // which the group has to be asked about
	refused("the group Web servers")
	seed.Machine(t, h.db, "bench10", set)
	refused("the group Web servers and the machine bench10")
	check.OK(t, h.db.Model(web).Update("boot_entry_id", nil).Error)
	refused("the machine bench10")
	for _, name := range []string{"bench9", "bench11", "bench12", "bench13"} {
		seed.Machine(t, h.db, name, set)
	}
	refused("the machines bench9, bench10, bench11 and 2 more")
	seed.Group(t, h.db, "A", func(g *models.Group) { g.BootEntryID = &entry.ID })
	seed.Group(t, h.db, "B", func(g *models.Group) { g.BootEntryID = &entry.ID })
	refused("the groups A and B and the machines bench9, bench10, bench11 and 2 more")

	for _, what := range []any{&models.Group{}, &models.Machine{}} {
		check.OK(t, h.db.Model(what).Where("boot_entry_id = ?", entry.ID).Update("boot_entry_id", nil).Error)
	}
	check.OK(t, h.Delete(t.Context(), entry.ID))
}

// A machine can be set to something else once its installer has started. That still asks here for
// its answers, and for all else.
func TestAnEntryThatAMachineIsInstallingStays(t *testing.T) {
	h := start(t)
	entry, other := h.added("Debian 13", models.MethodLinux, change{}), h.added("Rocky Linux 9", models.MethodLinux, change{})
	installs := func(name string, changes ...func(*models.Install)) *models.Install {
		machine := seed.Machine(t, h.db, name, func(m *models.Machine) { m.BootEntryID = &other.ID })
		return seed.Install(t, h.db, machine, &entry.BootEntry, changes...)
	}
	refused := func(words string) {
		t.Helper()
		for _, err := range []error{h.Unused(t.Context(), entry.ID), h.Delete(t.Context(), entry.ID)} {
			check.Code(t, err, apierr.CodeInUse)
			check.Equal(t, "what is said", err.Error(), words)
		}
	}

	installs("web03", func(i *models.Install) { i.Outcome = models.OutcomeFinished })
	installs("web04", func(i *models.Install) { i.StartedAt = i.StartedAt.Add(-3 * time.Hour) }) // It was switched off, or so.
	last := installs("web10")
	refused("web10 is installing it. Wait until that is done.")
	next := installs("web9")
	refused("web9 and web10 are installing it. Wait until they are done.")
	check.OK(t, h.db.Model(&models.Install{}).Where("id IN ?", []uint64{last.ID, next.ID}).Update("outcome", models.OutcomeStopped).Error)
	testsupport.FaultsIn(t, h.db).Each(t, func() error { return h.Delete(t.Context(), entry.ID) })

	var kept []models.Install
	check.OK(t, h.db.Find(&kept).Error)
	check.Equal(t, "what was once installed", []any{len(kept), kept[0].System}, []any{4, "Debian 13"})
}

func TestSeveralAreDeletedTogetherOrNotAtAll(t *testing.T) {
	h := start(t)
	one, other := h.added("Debian 13", models.MethodLinux, change{}), h.added("Debian 13 for tests", models.MethodLinux, change{})
	web := seed.Group(t, h.db, "Web servers", func(g *models.Group) { g.BootEntryID = &other.ID })
	both := []uint64{one.ID, other.ID}
	for _, refused := range []error{h.Unused(t.Context(), both...), h.Delete(t.Context(), both...)} {
		check.Code(t, refused, apierr.CodeInUse)
		check.Fails(t, refused, "It is still set for the group Web servers.")
	}
	check.Equal(t, "how many are left", len(check.Must[[]entries.Entry](t)(h.List(t.Context()))), 2)

	check.OK(t, h.db.Delete(web).Error)
	check.OK(t, h.Unused(t.Context(), both...))
	testsupport.FaultsIn(t, h.db).Each(t, func() error { return h.Delete(t.Context(), both...) })
	check.Equal(t, "and then", len(check.Must[[]entries.Entry](t)(h.List(t.Context()))), 0)
	check.OK(t, h.Unused(t.Context()))
	check.OK(t, h.Delete(t.Context()))
}

func TestAnAnswerFileIsChosenAndTakenAway(t *testing.T) {
	h := start(t)
	preseed, own := seed.Template(t, h.db, "debian-preseed"), seed.Template(t, h.db, "my-own")
	entry := h.added("Debian 13", models.MethodLinux, change{TemplateID: new(&preseed.ID)})
	check.Equal(t, "the one it was made with", entry.Template.Name, "debian-preseed")
	check.Equal(t, "another one", h.changed(entry.ID, change{TemplateID: new(&own.ID)}).Template.Name, "my-own")
	check.Equal(t, "it stays", h.changed(entry.ID, change{Name: new("Debian")}).Template.Name, "my-own")
	check.True(t, "none", h.changed(entry.ID, change{TemplateID: new((*uint64)(nil))}).Template == nil)
}

// Whoever has a machine start something once has not said that it may lose what is on its disk.
func TestNoMachineInstallsBecauseAnEntryIsGivenAnAnswerFile(t *testing.T) {
	h := start(t)
	preseed := seed.Template(t, h.db, "debian-preseed")
	entry := h.added("Debian 13", models.MethodLinux, change{Kernel: new("/vmlinuz")})
	web := seed.Group(t, h.db, "Web servers", func(g *models.Group) { g.BootEntryID = &entry.ID })
	seed.Machine(t, h.db, "bench01", func(m *models.Machine) { m.BootEntryID = &entry.ID })
	seed.Machine(t, h.db, "web01", func(m *models.Machine) { m.GroupID = &web.ID })
	ask := func() {
		t.Helper()
		check.OK(t, h.db.Model(&models.Machine{}).Where("id > 0").Update("next_boot", models.BootSystem).Error)
	}
	set := func(to change) map[string]states.State {
		t.Helper()
		are := map[string]states.State{}
		for _, m := range h.changed(entry.ID, to).Machines {
			are[m.Name] = m.State
		}
		return are
	}
	all := func(s states.State) map[string]states.State { return map[string]states.State{"bench01": s, "web01": s} }

	ask()
	check.Equal(t, "as long as it only starts", set(change{Cmdline: new("quiet")}), all(states.Ready))
	check.Equal(t, "once it installs", set(change{TemplateID: new(&preseed.ID)}), all(states.OwnDisk))
	ask()
	check.Equal(t, "those that were asked to install", set(change{Cmdline: new("auto=true")}), all(states.Ready))
}

func TestADraftIsCheckedAndNotSaved(t *testing.T) {
	h := start(t)
	preseed := seed.Template(t, h.db, "debian-preseed")
	id := h.added("Debian 13", models.MethodLinux, change{Kernel: new("/vmlinuz")}).ID
	got := check.Must[*models.BootEntry](t)(h.Draft(t.Context(), id, change{Cmdline: new(" quiet "), TemplateID: new(&preseed.ID)}))
	check.Equal(t, "what it would be", []any{got.Name, got.Kernel, got.Cmdline, got.Template.Name}, []any{"Debian 13", "/vmlinuz", "quiet", "debian-preseed"})
	is := check.Must[*entries.Entry](t)(h.Get(t.Context(), id))
	check.Equal(t, "what it is", []any{is.Cmdline, is.Template == nil}, []any{"", true})

	_, err := h.Draft(t.Context(), id, change{Kernel: new("vmlinuz")})
	check.Field(t, err, "kernel", "This is neither a path on this server")
	_, err = h.Draft(t.Context(), id+1, change{})
	check.Code(t, err, apierr.CodeNotFound)
}

func TestTheIconsAreThoseThatThePagesDraw(t *testing.T) {
	t.Parallel()
	var drawn []string
	for file, names := range map[string]*regexp.Regexp{
		"systems.ts": regexp.MustCompile(`(?m)^  ([a-z]+): \{ icon:`),
		"logos.ts":   regexp.MustCompile(`(?m)^  ([a-z]+):(?: "|$)`),
	} {
		text := string(check.Must[[]byte](t)(os.ReadFile("../../frontend/src/content/" + file)))
		for _, found := range names.FindAllStringSubmatch(text, -1) {
			drawn = append(drawn, found[1])
		}
	}
	check.Equal(t, "the icons", slices.Sorted(slices.Values(entries.Icons)), slices.Sorted(slices.Values(drawn)))
}

func TestOfSeveralWithOneNameOnlyOneIsAdded(t *testing.T) {
	h := start(t)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := h.add("Debian 13", models.MethodLinux, change{}); err != nil && apierr.FieldsOf(err)["name"] == "" {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check.Equal(t, "how many there are", len(check.Must[[]entries.Entry](t)(h.List(t.Context()))), 1)
}

func TestWhatSeveralChangeAtOnceIsAllChanged(t *testing.T) {
	h := start(t)
	id := h.added("Debian 13", models.MethodLinux, change{}).ID
	var wg sync.WaitGroup
	for _, to := range []change{
		{Name: new("Trixie")}, {Description: new("The usual one")}, {Icon: new("debian")}, {Arch: new(models.ArchAArch64)},
		{Kernel: new("/vmlinuz")}, {Cmdline: new("quiet")},
	} {
		wg.Go(func() {
			if _, err := h.Change(t.Context(), id, to); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got := check.Must[*entries.Entry](t)(h.Get(t.Context(), id))
	check.Equal(t, "all of it", []any{got.Name, got.Description, got.Icon, got.Arch, got.Kernel, got.Cmdline},
		[]any{"Trixie", "The usual one", "debian", models.ArchAArch64, "/vmlinuz", "quiet"})
}

func TestAFaultOfTheDatabaseIsSaidAndLeavesNothingHalfDone(t *testing.T) {
	h := start(t)
	answers := seed.Template(t, h.db, "debian-preseed")
	faults := testsupport.FaultsIn(t, h.db)
	var entry *entries.Entry
	faults.Each(t, func() (err error) {
		entry, err = h.add("Debian 13", models.MethodLinux, change{TemplateID: new(&answers.ID)})
		return err
	})
	faults.Each(t, func() error {
		_, err := h.List(t.Context())
		return err
	})
	faults.Each(t, func() error {
		_, err := h.Change(t.Context(), entry.ID, change{Name: new("Debian")})
		return err
	})
	faults.Each(t, func() error {
		_, err := h.Draft(t.Context(), entry.ID, change{})
		return err
	})
	faults.Each(t, func() error { return h.Delete(t.Context(), entry.ID) })

	_, err := h.Get(t.Context(), entry.ID)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = h.Change(t.Context(), entry.ID, change{})
	check.Code(t, err, apierr.CodeNotFound)
	check.Code(t, h.Delete(t.Context(), entry.ID), apierr.CodeNotFound)
}

func TestWhatIsDoneToAnEntryIsLogged(t *testing.T) {
	h := start(t)
	entry := h.added("Debian 13", models.MethodLinux, change{})
	_, err := h.add("debian 13", models.MethodLinux, change{})
	check.Field(t, err, "name", "already") // Of what is refused, nothing is said.
	h.changed(entry.ID, change{Name: new("Debian")})
	check.OK(t, h.Delete(t.Context(), entry.ID))
	var said []string
	lines, _ := h.log.Lines(logbook.Look{Limit: 10})
	for _, line := range lines {
		said = append(said, line.Message+" "+line.Details)
	}
	check.Equal(t, "the log, the last line first", said, []string{
		"a boot entry was deleted boot_entry=Debian", "a boot entry was changed boot_entry=Debian", `a boot entry was added boot_entry="Debian 13"`,
	})
}
