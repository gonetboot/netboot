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
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// windows is an entry for Windows, whose files are on this server.
func (b *bench) windows(changes ...func(*models.BootEntry)) *models.BootEntry {
	b.Helper()
	b.snippets["windows-install"] = "from {{ windows_sources }}\ntake {{ windows_image | default(\"1\", true) }}\n"
	changes = append([]func(*models.BootEntry){func(e *models.BootEntry) {
		e.Method, e.Kernel = models.MethodWindows, ""
		e.Files = map[string]string{
			"boot.wim": "/media/windows/sources/boot.wim", "boot.sdi": "/media/windows/boot/boot.sdi",
			"bcd": "/media/windows/boot/bcd", "bootmgr": "/media/windows/bootmgr",
		}
	}}, changes...)
	return seed.Entry(b, b.db, "Windows Server 2025", changes...)
}

// unattended has it install by itself, and what was chosen of its image.
func (b *bench) unattended(chosen string) func(*models.BootEntry) {
	b.Helper()
	file := seed.Template(b, b.db, "windows-unattend", func(f *models.Template) {
		f.Format, f.Body = models.FormatUnattend, "<unattend/>\n"
	})
	return func(e *models.BootEntry) {
		e.TemplateID, e.Variables = &file.ID, map[string]string{"windows_image": chosen}
	}
}

var editions = []images.Edition{
	{Number: 1, Key: "ServerStandardCore", Title: "Windows Server 2025 Standard (Server Core)"},
	{Number: 2, Key: "ServerStandard", Title: "Windows Server 2025 Standard", Build: 26100},
}

func TestWindowsIsGivenItsFilesByTheirNamesAndInOrder(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := b.windows(func(e *models.BootEntry) { e.WimbootArgs = "pause gui" })
	check.Equal(t, "the script", b.script(b.web01(entry)), `#!ipxe
# web01 via Windows Server 2025
kernel http://10.20.0.5:8080/media/ipxe/wimboot pause gui
initrd --name bootmgr http://10.20.0.5:8080/media/windows/bootmgr bootmgr
initrd --name bcd http://10.20.0.5:8080/media/windows/boot/bcd bcd
initrd --name boot.sdi http://10.20.0.5:8080/media/windows/boot/boot.sdi boot.sdi
initrd --name boot.wim http://10.20.0.5:8080/media/windows/sources/boot.wim boot.wim
boot`+orSays)
}

func TestWindowsForArmStartsWithALoaderOfItsOwn(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := b.windows(func(e *models.BootEntry) {
		e.Arch = models.ArchAArch64
		delete(e.Files, "bootmgr") // which is for a BIOS
	})
	web01 := b.web01(entry)
	check.Contains(t, b.script(web01), "\nkernel http://10.20.0.5:8080/media/ipxe/wimboot.arm64\n")
	check.Lacks(t, b.script(web01), "bootmgr")

	entry.Files["wimboot"] = "/media/mine/wimboot"
	check.OK(t, b.db.Save(entry).Error)
	sent := b.sent(web01)
	script := check.Must[string](t)(sent.Script(t.Context()))
	check.Contains(t, script, "\nkernel http://10.20.0.5:8080/media/mine/wimboot\n")
	check.Lacks(t, script, "--name wimboot")
	check.Equal(t, "the same when it is asked for again", check.Must[string](t)(sent.Script(t.Context())), script)
}

func TestWindowsThatInstallsByItselfIsToldWhatToRun(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := b.windows(b.unattended(""))
	web01 := b.web01(entry)
	check.Contains(t, b.script(web01), `/wimboot
initrd --name install.cmd http://10.20.0.5:8080/autoinstall/T0KEN/install.cmd install.cmd
initrd --name netboot-drivers.zip http://10.20.0.5:8080/autoinstall/T0KEN/netboot-drivers.zip netboot-drivers.zip
initrd --name netboot-fetch.exe http://10.20.0.5:8080/autoinstall/T0KEN/netboot-fetch.exe netboot-fetch.exe
initrd --name winpeshl.ini http://10.20.0.5:8080/autoinstall/T0KEN/winpeshl.ini winpeshl.ini
initrd --name bootmgr `)
	check.Contains(t, boot.StartWith, "\"install.cmd\"\r\n")

	// Whatever somebody brings themselves is sent too, and before ours.
	entry.Files["winpeshl.ini"], entry.Files["bootstat.dat"] = "/media/mine/winpeshl.ini", "http://10.20.0.9/bootstat.dat"
	check.OK(t, b.db.Save(entry).Error)
	script := b.script(web01)
	check.Contains(t, script, "initrd --name bootstat.dat http://10.20.0.9/bootstat.dat bootstat.dat\ninitrd --name install.cmd ")
	check.Contains(t, script, "initrd --name winpeshl.ini http://10.20.0.5:8080/media/mine/winpeshl.ini winpeshl.ini\n")
	check.Lacks(t, script, "T0KEN/winpeshl.ini")
}

func TestWhatInstallsWindowsKnowsWhereTheImageIsAndWhatToTakeOfIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.images["/media/windows/sources/boot.wim"] = editions
	entry := b.windows(b.unattended("serverstandard"))
	web01 := b.web01(entry)
	command := func() string {
		t.Helper()
		return check.Must[string](t)(b.sent(web01).InstallCmd(t.Context()))
	}
	check.Equal(t, "what was chosen by its name", command(), "from http://10.20.0.5:8080/media/windows/sources\r\ntake 2\r\n")

	choose := func(what string) {
		t.Helper()
		entry.Variables = map[string]string{"windows_image": what}
		check.OK(t, b.db.Save(entry).Error)
	}
	choose("1")
	check.Contains(t, command(), "take 1\r\n")
	choose("")
	check.Contains(t, command(), "take 1\r\n")

	choose("ServerDatacenter")
	check.Equal(t, "why there is nothing to install", b.refused(web01),
		"windows_image is “ServerDatacenter”, and Windows Server 2025 has no such edition. "+
			"It has Windows Server 2025 Standard (Server Core) and Windows Server 2025 Standard.")
	_, err := b.sent(web01).InstallCmd(t.Context())
	check.Fails(t, err, "has no such edition")
	_, err = b.sent(web01).AnswerFile(t.Context())
	check.Fails(t, err, "has no such edition")
}

func TestAnImageThatIsSomewhereElseIsTakenByNumber(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := b.windows(b.unattended("4"))
	entry.Files["boot.wim"] = "http://10.20.0.9/win/sources/boot.wim"
	check.OK(t, b.db.Save(entry).Error)
	web01 := b.web01(entry)
	check.Equal(t, "what installs it", check.Must[string](t)(b.sent(web01).InstallCmd(t.Context())),
		"from http://10.20.0.9/win/sources\r\ntake 4\r\n")

	entry.Variables["windows_image"] = "ServerStandard"
	check.OK(t, b.db.Save(entry).Error)
	check.Contains(t, b.refused(web01), "is not on this server to look that up. It takes a number then.")
}

// Without an answer file its own setup runs, and asks somebody. What was chosen for one that
// installs by itself is of no matter then.
func TestWindowsThatAsksSomebodyIsHeldToNothing(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.images["/media/windows/sources/boot.wim"] = editions
	entry := b.windows(func(e *models.BootEntry) { e.Variables = map[string]string{"windows_image": "ServerDatacenter"} })
	check.Lacks(t, b.script(b.web01(entry)), "install.cmd")
}

func TestWindowsIsNotInstalledWithWhatItCannotRead(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := b.windows(installs(t, b.db, "debian-preseed", "d-i\n"))
	web01 := b.web01(entry)
	check.Equal(t, "why", b.refused(web01), "debian-preseed is a preseed file, and Windows Server 2025 reads an unattend.xml.")

	check.OK(t, b.db.Model(&models.Template{}).Where("1 = 1").UpdateColumn("format", models.FormatOther).Error)
	check.Contains(t, b.script(web01), "install.cmd")
}

func TestAWindowsThatCannotBeInstalledIsNotStarted(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := b.windows(b.unattended("1"))
	web01 := b.web01(entry)
	delete(b.snippets, "windows-install")
	check.Equal(t, "why", b.refused(web01), "What Windows PE runs can’t be filled in. There is no snippet called “windows-install”.")

	b.broken = errors.New("the disk is gone")
	_, err := b.writer().For(t.Context(), plan.For{Machine: web01.ID}, base)
	check.Fails(t, err, "the disk is gone")

	debian := seed.Machine(t, b.db, "web02", func(m *models.Machine) { m.BootEntryID = &seed.Entry(t, b.db, "Debian 13").ID })
	_, err = b.sent(debian).InstallCmd(t.Context())
	check.Code(t, err, apierr.CodeNotFound)
	check.Fails(t, err, "web02 boots Debian 13, which is no Windows.")
}

func TestWindowsIsNotInstalledWithoutWhatFetchesIt(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	entry := b.windows(b.unattended("1"))
	web01 := b.web01(entry)
	sent := b.sent(web01)
	_, name, err := sent.Fetcher()
	check.OK(t, err)
	check.Equal(t, "what fetches it", name, "netboot-fetch-x86_64.exe")

	delete(b.tools, name)
	const why = "This server has no netboot-fetch for x86_64, which Windows PE needs to fetch the rest with."
	check.Equal(t, "why", b.refused(web01), why)
	_, _, err = b.sent(web01).Fetcher()
	check.Fails(t, err, why)

	// One that somebody brings themselves will do, and so will its own setup.
	entry.Files["netboot-fetch.exe"] = "/media/mine/fetch.exe"
	check.OK(t, b.db.Save(entry).Error)
	check.Contains(t, b.script(web01), "initrd --name netboot-fetch.exe http://10.20.0.5:8080/media/mine/fetch.exe netboot-fetch.exe\n")
	delete(entry.Files, "netboot-fetch.exe")
	entry.TemplateID = nil
	check.OK(t, b.db.Save(entry).Error)
	check.Contains(t, b.script(web01), "wimboot")

	debian := seed.Machine(t, b.db, "web02", func(m *models.Machine) { m.BootEntryID = &seed.Entry(t, b.db, "Debian 13").ID })
	_, _, err = b.sent(debian).Fetcher()
	check.Code(t, err, apierr.CodeNotFound)
}

func TestWindowsPEIsGivenDriversAndStartsWithoutThem(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.images["/media/windows/sources/boot.wim"] = editions
	entry := b.windows(b.unattended("ServerStandard"))
	web01 := b.web01(entry)
	var asked string
	b.drivers = func(file string, number int) ([]byte, error) {
		asked = fmt.Sprint(file, " ", number)
		return []byte("some drivers"), nil
	}
	check.Equal(t, "what there is", string(check.Must[[]byte](t)(b.sent(web01).Drivers())), "some drivers")
	check.Equal(t, "what they are taken out of", asked, "/media/windows/sources/boot.wim 2")

	b.added = func(archive []byte, arch models.Arch, build int) ([]byte, error) {
		return fmt.Appendf(archive, " and those for %s and %d", arch, build), errors.New("one of them is broken")
	}
	both, err := b.sent(web01).Drivers()
	check.Fails(t, err, "one of them is broken")
	check.Equal(t, "what people have added to that", string(both), "some drivers and those for x86_64 and 26100")
	b.broken = errors.New("the image cannot be read")
	entry.Variables = map[string]string{}
	check.OK(t, b.db.Save(entry).Error)
	both, err = b.sent(web01).Drivers()
	check.Fails(t, err, "one of them is broken")
	check.Equal(t, "what there is for one that nobody knows the build of", string(both), "some drivers and those for x86_64 and 0")
	b.broken, b.added = nil, func(archive []byte, _ models.Arch, _ int) ([]byte, error) { return archive, nil }

	b.drivers = func(_ string, number int) ([]byte, error) {
		asked = fmt.Sprint(number)
		return nil, errors.New("the image is broken")
	}
	entry.Variables = map[string]string{}
	check.OK(t, b.db.Save(entry).Error)
	archive, err := b.sent(web01).Drivers()
	check.Fails(t, err, "the image is broken")
	check.Equal(t, "the number of the first system", asked, "1")
	check.Equal(t, "how much is in it all the same", len(check.Must[*zip.Reader](t)(zip.NewReader(bytes.NewReader(archive), int64(len(archive)))).File), 0)

	debian := seed.Machine(t, b.db, "web02", func(m *models.Machine) { m.BootEntryID = &seed.Entry(t, b.db, "Debian 13").ID })
	archive, err = b.sent(debian).Drivers()
	check.Code(t, err, apierr.CodeNotFound)
	check.Equal(t, "what there is for another system", archive, []byte(nil))
}

func TestAlpineRunsAnOverlayWhenItHasStarted(t *testing.T) {
	t.Parallel()
	packed := check.Must[[]byte](t)(boot.Overlay("#!/bin/sh\necho hello\n"))
	archive := tar.NewReader(check.Must[*gzip.Reader](t)(gzip.NewReader(bytes.NewReader(packed))))
	var names []string
	for {
		entry, err := archive.Next()
		if err != nil {
			check.True(t, "it ends as it should", errors.Is(err, io.EOF))
			break
		}
		names = append(names, entry.Name)
		check.Equal(t, "the time of "+entry.Name+", which is no news", entry.ModTime.Unix(), int64(946_684_800))
		switch entry.Name {
		case "etc/local.d/netboot-install.start":
			check.Equal(t, "who may run it", entry.Mode, int64(0o755))
			check.Equal(t, "the script", string(check.Must[[]byte](t)(io.ReadAll(archive))), "#!/bin/sh\necho hello\n")
		case "etc/runlevels/default/local":
			check.Equal(t, "what runs it", entry.Linkname, "/etc/init.d/local")
		}
	}
	for _, name := range []string{"etc/.default_boot_services", "etc/local.d/netboot-install.start", "etc/runlevels/default/local"} {
		check.True(t, name+" is in it", slices.Contains(names, name))
	}
}
