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

package boot_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/render"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

const (
	base = "http://10.20.0.5:8080"
	// orSays is what a script ends with: iPXE says so when nothing has started.
	orSays = " || chain " + base + "/install/T0KEN/refused?secure=${efi/SecureBoot}&error=${errno}\n"
)

// bench is a writer, and the database that it reads.
type bench struct {
	*testing.T
	db       *gorm.DB
	snippets map[string]string
	images   map[string][]images.Edition // by the path of their boot.wim
	broken   error                       // what reading an image comes to
	tools    fstest.MapFS
	drivers  boot.Drivers
	added    boot.Added
}

func newBench(t *testing.T) *bench {
	t.Helper()
	return &bench{
		T: t, db: testsupport.OpenDB(t), snippets: map[string]string{}, images: map[string][]images.Edition{},
		tools: fstest.MapFS{"netboot-fetch-x86_64.exe": {}, "netboot-fetch-aarch64.exe": {}},
		added: func(archive []byte, _ models.Arch, _ int) ([]byte, error) { return archive, nil },
	}
}

func (b *bench) writer() *boot.Writer {
	snippets := func(_ context.Context, name string) (string, error) {
		if text, there := b.snippets[name]; there {
			return text, nil
		}
		return "", apierr.NotFound("There is no snippet called “%s”.", name)
	}
	editions := func(file string) ([]images.Edition, error) { return b.images[file], b.broken }
	return boot.New(plan.New(b.db), render.New(snippets), editions, b.drivers, b.added, b.tools)
}

// web01 is a machine that boots an entry.
func (b *bench) web01(entry *models.BootEntry, changes ...func(*models.Machine)) *models.Machine {
	b.Helper()
	changes = append([]func(*models.Machine){
		func(m *models.Machine) { m.BootEntryID, m.Token = &entry.ID, "T0KEN" },
		seed.On("eno1", "52:54:00:4a:10:0b", ""),
	}, changes...)
	return seed.Machine(b, b.db, "web01", changes...)
}

func (b *bench) sent(machine *models.Machine) *boot.Sent {
	b.Helper()
	return check.Must[*boot.Sent](b)(b.writer().For(b.Context(), plan.For{Machine: machine.ID}, base))
}

// script is what a machine is sent, and no error.
func (b *bench) script(machine *models.Machine) string {
	b.Helper()
	return check.Must[string](b)(b.sent(machine).Script(b.Context()))
}

// refused is why a machine is not sent a script.
func (b *bench) refused(machine *models.Machine) string {
	b.Helper()
	script, err := b.sent(machine).Script(b.Context())
	check.Code(b, err, apierr.CodeInvalid)
	check.Equal(b, "the script beside an error", script, "")
	return apierr.Message(err)
}

func installs(t testing.TB, gdb *gorm.DB, name, body string) func(*models.BootEntry) {
	t.Helper()
	answers := seed.Template(t, gdb, name, func(f *models.Template) { f.Body = body })
	return func(e *models.BootEntry) { e.TemplateID = &answers.ID }
}

func TestAKernelIsStartedWithItsInitrdsInOrder(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	web01 := b.web01(seed.Entry(t, b.db, "Debian 13", func(e *models.BootEntry) {
		e.Kernel = "/media/debian-13-x86_64/boot/vmlinuz"
		// What a processor needs has to come before the system that it is to run.
		e.Initrds = []string{"/media/debian-13-x86_64/boot/microcode.img", "https://mirror.example.com/initrd.gz"}
		e.Cmdline = "auto=true priority=critical"
	}))
	check.Equal(t, "the script", b.script(web01), `#!ipxe
# web01 via Debian 13
kernel http://10.20.0.5:8080/media/debian-13-x86_64/boot/vmlinuz initrd=initrd.magic BOOTIF=01-${netX/mac:hexhyp} auto=true priority=critical
initrd http://10.20.0.5:8080/media/debian-13-x86_64/boot/microcode.img
initrd https://mirror.example.com/initrd.gz
boot`+orSays)
}

func TestAShimVouchesForAKernel(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	web01 := b.web01(seed.Entry(t, b.db, "Debian 13", func(e *models.BootEntry) {
		e.Kernel, e.Initrds, e.Shim = "/media/debian/vmlinuz", []string{"/media/debian/initrd.gz"}, "/media/debian/shim.efi"
	}))
	check.Contains(t, b.script(web01),
		"\ninitrd http://10.20.0.5:8080/media/debian/initrd.gz\nshim http://10.20.0.5:8080/media/debian/shim.efi ||\nboot"+orSays)
}

func TestAKernelThatNeedsNoInitrdIsToldOfNone(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	memory := seed.Entry(t, b.db, "Memory test", func(e *models.BootEntry) { e.Kernel = "/media/memtest/memtest.bin" })
	check.Equal(t, "the script", b.script(b.web01(memory)),
		"#!ipxe\n# web01 via Memory test\nkernel http://10.20.0.5:8080/media/memtest/memtest.bin BOOTIF=01-${netX/mac:hexhyp}\nboot"+orSays)
}

func TestACommandLineThatNamesAnInitrdIsLeftAlone(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	web01 := b.web01(seed.Entry(t, b.db, "Custom", func(e *models.BootEntry) {
		e.Initrds, e.Cmdline = []string{"/media/custom/initrd.gz"}, "initrd=mine.img quiet"
	}))
	check.Contains(t, b.script(web01), "/media/custom/vmlinuz BOOTIF=01-${netX/mac:hexhyp} initrd=mine.img quiet\n")

	// Something else that ends the same is none.
	check.OK(t, b.db.Model(web01).UpdateColumn("cmdline", "noinitrd=1").Error)
	check.OK(t, b.db.Model(&models.BootEntry{}).Where("1 = 1").UpdateColumn("cmdline", "").Error)
	check.Contains(t, b.script(web01), "/media/custom/vmlinuz initrd=initrd.magic BOOTIF=01-${netX/mac:hexhyp} noinitrd=1\n")
}

func TestACommandLineThatNamesACardIsLeftAlone(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	web01 := b.web01(seed.Entry(t, b.db, "Custom", func(e *models.BootEntry) { e.Cmdline = "quiet BOOTIF=01-52-54-00-4a-10-0b" }))
	check.Contains(t, b.script(web01), "/media/custom/vmlinuz quiet BOOTIF=01-52-54-00-4a-10-0b\n")
}

func TestAllWhoHaveASayInTheCommandLineAreHeard(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	debian := seed.Entry(t, b.db, "Debian 13", installs(t, b.db, "debian-preseed", "d-i\n"),
		func(e *models.BootEntry) { e.Cmdline = "auto=true url={{ autoinstall_url }}" })
	web := seed.Group(t, b.db, "Web servers", func(g *models.Group) { g.Cmdline = "console={{ console }}" })
	web01 := b.web01(debian, func(m *models.Machine) {
		m.GroupID, m.Cmdline = &web.ID, "hostname={{ hostname }}"
		m.Variables = map[string]string{"console": "ttyS0,115200\nreboot"}
	})
	// A line of its own would be the next command. The machine comes last, because that is what
	// a kernel goes by.
	check.Contains(t, b.script(web01), "vmlinuz BOOTIF=01-${netX/mac:hexhyp} auto=true url=http://10.20.0.5:8080/autoinstall/T0KEN console=ttyS0,115200 reboot hostname=web01\nboot ||")
}

func TestNoInstallerIsSentToAnAnswerFileThatIsNotThere(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	ubuntu := seed.Entry(t, b.db, "Ubuntu 24.04", func(e *models.BootEntry) {
		e.Cmdline = "ip=dhcp autoinstall ds=nocloud-net;s={{ autoinstall_url }}/ cloud-config-url=/dev/null"
	})
	web01 := b.web01(ubuntu, func(m *models.Machine) { m.Cmdline = "answers={{ autoinstall_url }} quiet" })
	check.Contains(t, b.script(web01), "vmlinuz BOOTIF=01-${netX/mac:hexhyp} ip=dhcp autoinstall cloud-config-url=/dev/null quiet\nboot ||")

	installs(t, b.db, "ubuntu-autoinstall", "#cloud-config\n")(ubuntu)
	check.OK(t, b.db.Model(&models.Template{}).Where("1 = 1").UpdateColumn("format", models.FormatCloudInit).Error)
	check.OK(t, b.db.Model(ubuntu).UpdateColumn("template_id", ubuntu.TemplateID).Error)
	check.Contains(t, b.script(web01), "ds=nocloud-net;s=http://10.20.0.5:8080/autoinstall/T0KEN/ ")
}

func TestAMistakeInACommandLineIsSaidToBeOfTheRightOne(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	debian := seed.Entry(t, b.db, "Debian 13")
	web := seed.Group(t, b.db, "Web servers")
	web01 := b.web01(debian, func(m *models.Machine) { m.GroupID = &web.ID })

	for _, one := range []struct {
		row  any
		says string
	}{
		{debian, "The kernel command line of Debian 13 can’t be filled in. "},
		{web, "What Web servers adds to the kernel command line can’t be filled in. "},
		{web01, "What web01 adds to the kernel command line can’t be filled in. "},
	} {
		check.OK(t, b.db.Model(one.row).UpdateColumn("cmdline", "console={{ consol.tty }}").Error)
		says := b.refused(web01)
		check.Contains(t, says, one.says)
		check.Contains(t, says, "consol")
		check.Lacks(t, says, "Line 1") // of one
		check.OK(t, b.db.Model(one.row).UpdateColumn("cmdline", "").Error)
	}
}

func TestAnImageIsBootedAsADiscInADrive(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	rescue := seed.Entry(t, b.db, "Rescue shell", func(e *models.BootEntry) {
		e.Method, e.Image = models.MethodImage, "/media/rescue/rescue.iso"
	})
	check.Equal(t, "the script", b.script(b.web01(rescue)),
		"#!ipxe\n# web01 via Rescue shell\nsanboot http://10.20.0.5:8080/media/rescue/rescue.iso"+orSays)
}

func TestAScriptOfOnesOwnIsFilledInAndNothingElse(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	own := seed.Entry(t, b.db, "Custom", func(e *models.BootEntry) {
		e.Method, e.Script = models.MethodScript, "#!ipxe\nset next ${next-server}\nchain {{ base_url }}/{{ hostname }}.ipxe\n\n"
	})
	web01 := b.web01(own)
	check.Equal(t, "the script", b.script(web01), "#!ipxe\nset next ${next-server}\nchain http://10.20.0.5:8080/web01.ipxe\n")

	check.OK(t, b.db.Model(own).UpdateColumn("script", "#!ipxe\necho {{ hostnam.short }}").Error)
	check.Contains(t, b.refused(web01), "The script of Custom can’t be filled in. Line 2: ")

	// One that starts an installer is held to the same as any other.
	install := seed.Entry(t, b.db, "Own installer", installs(t, b.db, "own-answers", "{{ nobody.said }}"), func(e *models.BootEntry) {
		e.Method, e.Script = models.MethodScript, "#!ipxe\nchain installer.ipxe"
	})
	check.OK(t, b.db.Model(web01).UpdateColumn("boot_entry_id", install.ID).Error)
	check.Contains(t, b.refused(web01), "The answer file own-answers can’t be filled in. ")
}

func TestWhatIsNotFinishedIsNotStarted(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	half := seed.Entry(t, b.db, "Debian 13", func(e *models.BootEntry) { e.Kernel = "" })
	check.Equal(t, "why", b.refused(b.web01(half)), "Debian 13 is not finished, and cannot be started.")
}

func TestAnAnswerFileIsToldWhereToReport(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := seed.Entry(t, b.db, "Debian 13", installs(t, b.db, "debian-preseed",
		"{{ hostname }}\n{{ base_url }}\n{{ autoinstall_url }}\n{{ report_url }}\n{{ report_failed_url }}\n[{{ windows_sources }}]\n"))
	sent := b.sent(b.web01(entry))
	check.Equal(t, "the file", check.Must[string](t)(sent.AnswerFile(t.Context())), `web01
http://10.20.0.5:8080
http://10.20.0.5:8080/autoinstall/T0KEN
http://10.20.0.5:8080/install/T0KEN/done
http://10.20.0.5:8080/install/T0KEN/failed
[]
`)

	// Somebody may well have written the address with a slash at its end.
	again := check.Must[*boot.Sent](t)(b.writer().For(t.Context(), plan.For{Machine: sent.Machine.ID}, base+"/"))
	check.Contains(t, check.Must[string](t)(again.AnswerFile(t.Context())), "\nhttp://10.20.0.5:8080/autoinstall/T0KEN\n")
}

// A variable by one of these names would never be seen, so nobody can set one.
func TestAllThatNetbootTellsByItselfIsKnownToBe(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	// Netboot says these as well, once somebody has said something about them, or nobody has.
	either := []string{"disk", "disk_type", "domain", "filesystem", "firmware"}
	told := func(entry *models.BootEntry) []string {
		return b.sent(seed.Machine(t, b.db, entry.Name, func(m *models.Machine) { m.BootEntryID = &entry.ID })).Names()
	}
	check.Equal(t, "to Linux", told(seed.Entry(t, b.db, "Debian 13")), sorted(variables.Filled, either))
	windows := b.windows(func(e *models.BootEntry) { e.Variables = map[string]string{"windows_image": "2"} })
	check.Equal(t, "to Windows", told(windows), sorted(variables.Filled, either, []string{"windows_image"}))
}

func sorted(names ...[]string) []string { return slices.Sorted(slices.Values(slices.Concat(names...))) }

func TestTheAnswerFileIsTheOneNearestToTheMachine(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	file := func(name, body string) *models.Template {
		return seed.Template(t, b.db, name, func(f *models.Template) { f.Body = body })
	}
	webs, own := file("web-preseed", "for {{ group.name }}\n"), file("web01-preseed", "for {{ hostname }} alone\n")
	debian := seed.Entry(t, b.db, "Debian 13", installs(t, b.db, "debian-preseed", "for all\n"))
	web := seed.Group(t, b.db, "Web servers", func(g *models.Group) { g.BootEntryID = &debian.ID })
	web01 := b.web01(debian, func(m *models.Machine) { m.GroupID, m.BootEntryID = &web.ID, nil })
	answer := func() string {
		t.Helper()
		return check.Must[string](t)(b.sent(web01).AnswerFile(t.Context()))
	}
	check.Equal(t, "what the entry comes with", answer(), "for all\n")
	check.OK(t, b.db.Model(web).UpdateColumn("template_id", webs.ID).Error)
	check.Equal(t, "what its group has", answer(), "for Web servers\n")
	check.OK(t, b.db.Model(web01).UpdateColumn("template_id", own.ID).Error)
	check.Equal(t, "what it has itself", answer(), "for web01 alone\n")

	check.OK(t, b.db.Model(own).UpdateColumn("format", models.FormatKickstart).Error)
	_, err := b.sent(web01).AnswerFile(t.Context())
	check.Code(t, err, apierr.CodeInvalid)
	check.Fails(t, err, "web01-preseed is a Kickstart file, and Debian 13 reads a preseed file.")
}

func TestWhatInstallsNothingHasNoAnswerFile(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	_, err := b.sent(b.web01(seed.Entry(t, b.db, "Rescue shell"))).AnswerFile(t.Context())
	check.Code(t, err, apierr.CodeNotFound)
	check.Fails(t, err, "web01 boots Rescue shell, and has no answer file for that.")
}

// An installer that gets no answer file stops, and nobody is there to see it. So the machine
// is not told to install anything then.
func TestAnInstallThatWouldGetNoAnswerFileDoesNotBegin(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := seed.Entry(t, b.db, "Debian 13", installs(t, b.db, "debian-preseed", "d-i\n{{ nobody.said }}\n"))
	web01 := b.web01(entry)
	check.Contains(t, b.refused(web01), "The answer file debian-preseed can’t be filled in. Line 2: ")

	b.snippets["report"] = "\n\n{{ nobody.said }}"
	check.OK(t, b.db.Model(&models.Template{}).Where("1 = 1").UpdateColumn("body", `{% include "report" %}`).Error)
	says := b.refused(web01)
	check.Contains(t, says, "The answer file debian-preseed can’t be filled in. Line 3 of the snippet “report”: ")

	_, err := b.sent(web01).AnswerFile(t.Context())
	check.Equal(t, "what the installer would be told", apierr.Message(err), says)
	mistake, known := errors.AsType[*render.Mistake](err)
	check.True(t, "where the mistake is can be asked of it", known && mistake.Snippet == "report" && mistake.Line == 3)
}

func TestAnAddressOnNoNetworkIsNotSetUp(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := seed.Entry(t, b.db, "Debian 13", installs(t, b.db, "debian-preseed", "d-i\n"))
	web01 := b.web01(entry, seed.On("eno2", "52:54:00:4a:10:0c", "10.30.0.21"))
	check.Equal(t, "why", b.refused(web01), "eno2 has the address 10.30.0.21, which is on none of the networks here. So nobody knows its netmask.")

	// Whatever is only started has nobody that asks for a netmask.
	answers := *entry.TemplateID
	check.OK(t, b.db.Model(entry).UpdateColumn("template_id", nil).Error)
	check.Contains(t, b.script(web01), "kernel ")
	check.OK(t, b.db.Model(entry).UpdateColumn("template_id", answers).Error)
	seed.Network(t, b.db, "Storage", "10.30.0.0/24")
	check.Contains(t, b.script(web01), "kernel ")
}

func TestWhatIsTheServersOwnFaultIsNoMistakeOfTheirs(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := seed.Entry(t, b.db, "Debian 13", installs(t, b.db, "debian-preseed", `{% include "report" %}`),
		func(e *models.BootEntry) { e.Cmdline = "quiet" })
	web01 := b.web01(entry)
	broken := func(context.Context, string) (string, error) { return "", context.DeadlineExceeded }
	writer := boot.New(plan.New(b.db), render.New(broken), nil, nil, nil, nil)
	sent := check.Must[*boot.Sent](t)(writer.For(t.Context(), plan.For{Machine: web01.ID}, base))
	_, err := sent.Script(t.Context())
	check.Fails(t, err, "deadline")
	check.Code(t, err, "")

	faults := testsupport.FaultsIn(t, b.db)
	faults.Each(t, func() error {
		_, err := writer.For(t.Context(), plan.For{Machine: web01.ID}, base)
		return err
	})
}

func TestWhatIPXEShowsMeansNothingToIt(t *testing.T) {
	t.Parallel()
	check.Equal(t, "the script", boot.OwnDisk("“web01” can’t wait… ${serial} && reboot || shell ; #1 a;b\n\x1b[2J"),
		"#!ipxe\necho Netboot: \"web01\" can't wait... $ {serial} \"&&\" reboot \"||\" shell \";\" \"#1\" a;b [2J\nexit 1\n")
	check.Equal(t, "one to read", boot.Trouble("No."), "#!ipxe\necho Netboot: No.\nprompt --timeout 10000 ||\nexit 1\n")

	b := newBench(t)
	entry := seed.Entry(t, b.db, "Memory test ${serial}", func(e *models.BootEntry) { e.Kernel = "/m" })
	check.True(t, "the names in a script are shown as they are",
		strings.HasPrefix(b.script(b.web01(entry)), "#!ipxe\n# web01 via Memory test $ {serial}\n"))
}
