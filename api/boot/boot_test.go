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
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

const (
	mac = "52:54:00:4a:10:0b"
	ask = "/boot.ipxe?mac=" + mac
)

// lab is a server with web01, which is to install Debian.
type lab struct {
	*apptest.Server
	t     *testing.T
	entry *models.BootEntry
	web01 *models.Machine
}

func open(t *testing.T) *lab { t.Helper(); return openWith(t, nil) }

// openWith is one that somebody has set something on.
func openWith(t *testing.T, saved map[string]string, change ...func(*config.Config)) *lab {
	t.Helper()
	l := &lab{Server: apptest.StartWith(t, saved, change...), t: t}
	l.entry = seed.Entry(t, l.DB, "Debian 13", l.answers("debian-preseed", "d-i netcfg/get_hostname string {{ hostname }}\n"),
		func(e *models.BootEntry) { e.Cmdline = "auto=true url={{ autoinstall_url }}" })
	l.web01 = l.machine("web01", mac, l.entry)
	return l
}

// answers has an entry install by itself, by a file with this in it.
func (l *lab) answers(name, body string) func(*models.BootEntry) {
	l.t.Helper()
	file := seed.Template(l.t, l.DB, name, func(f *models.Template) { f.Body = body })
	return func(e *models.BootEntry) { e.TemplateID = &file.ID }
}

// machine is one that starts an entry the next time it boots.
func (l *lab) machine(name string, mac models.MAC, entry *models.BootEntry) *models.Machine {
	l.t.Helper()
	return seed.Machine(l.t, l.DB, name, seed.On("eno1", mac, ""), func(m *models.Machine) {
		m.BootEntryID, m.NextBoot, m.Token = &entry.ID, models.BootSystem, strings.ToUpper(name)+"T0KEN"
	})
}

// ipxe is a machine that has just got its bootloader.
func (l *lab) ipxe() *apptest.Client { return l.Client().With("User-Agent", "iPXE/1.21.1+ (g988d2)") }

// boots is the script that a machine is sent.
func (l *lab) boots(path string) string {
	l.t.Helper()
	answer := l.ipxe().Get(path).Is(http.StatusOK)
	check.True(l.t, "it is a script", bytes.HasPrefix(answer.Body, []byte("#!ipxe\n")))
	return string(answer.Body)
}

// ownDisk is what there is to read on a machine that is sent to its own disk.
func (l *lab) ownDisk(path string) string {
	l.t.Helper()
	script := l.boots(path)
	check.True(l.t, "it ends with going on to its own disk", strings.HasSuffix(script, "\nexit 1\n"))
	_, said, _ := strings.Cut(script, "\necho Netboot: ")
	said, _, _ = strings.Cut(said, "\n")
	return said
}

// happened is what is written down about it, by kind.
func (l *lab) happened() []models.EventKind {
	l.t.Helper()
	var kinds []models.EventKind
	check.OK(l.t, l.DB.Model(&models.Event{}).Order("id").Pluck("kind", &kinds).Error)
	return kinds
}

func (l *lab) token() string {
	l.t.Helper()
	var one models.Machine
	check.OK(l.t, l.DB.Take(&one, l.web01.ID).Error)
	return one.Token
}

func TestAMachineIsInstalled(t *testing.T) {
	t.Parallel()
	l := open(t)
	token := l.token()
	client := l.Client()

	check.Contains(t, l.boots(ask), "\nkernel http://example.com/media/debian-13/vmlinuz BOOTIF=01-${netX/mac:hexhyp} auto=true url=http://example.com/autoinstall/"+token+"\n")
	answers := client.Get("/autoinstall/" + token).Is(http.StatusOK)
	check.Equal(t, "its answer file", string(answers.Body), "d-i netcfg/get_hostname string web01\n")
	check.Equal(t, "what it is", answers.Header.Get("Content-Type"), "text/plain; charset=utf-8")
	done := client.Post("/install/"+token+"/done?root=/dev/nvme0n1p2", nil).Is(http.StatusOK)
	check.Equal(t, "what it is told then", string(done.Body), "netboot: web01 boots from its own disk from now on.\n")

	check.Equal(t, "what its next boot says", l.ownDisk(ask), "web01 boots from its own disk.")
	client.Get("/autoinstall/" + token).Is(http.StatusNotFound)
	client.Get("/autoinstall/" + l.token()).Is(http.StatusNotFound)

	var events []models.Event
	check.OK(t, l.DB.Order("id").Find(&events).Error)
	check.Equal(t, "what is written down", l.happened(),
		[]models.EventKind{models.EventBooted, models.EventStarted, models.EventFinished, models.EventOwnDisk})
	check.Equal(t, "where it went", events[2].Detail, "/dev/nvme0n1p2")
	check.Equal(t, "where it asked from", events[0].Address, seed.IP("192.0.2.10"))
}

func TestAnInstallThatFails(t *testing.T) {
	t.Parallel()
	l := open(t)
	token := l.token()
	l.boots(ask)
	l.Client().Get("/autoinstall/" + token).Is(http.StatusOK)
	said := l.Client().Get("/install/" + token + "/failed?reason=This+machine+has+2+disks.%0a").Is(http.StatusOK)
	check.Equal(t, "what it is told then", string(said.Body), "netboot: it is written down that web01 was not installed.\n")
	check.Equal(t, "what its next boot says", l.ownDisk(ask), "web01 boots from its own disk.")

	var last models.Event
	check.OK(t, l.DB.Take(&last, "kind = ?", models.EventStopped).Error)
	check.Equal(t, "why", last.Detail, "This machine has 2 disks.")
	l.Client().Post("/install/somebody/failed", nil).Is(http.StatusNotFound)
	l.Client().Post("/install/somebody/done", nil).Is(http.StatusNotFound)
}

func TestAMachineSaysWhatItsFirmwareRefuses(t *testing.T) {
	t.Parallel()
	l := open(t)
	at := "/install/" + l.token() + "/refused"
	check.True(t, "its script says where to", strings.HasSuffix(l.boots(ask), "\nboot || chain http://example.com"+at+"?secure=${efi/SecureBoot}&error=${errno}\n"))
	at += "?secure=01&error=0x7f04819a"
	l.ipxe().Do(http.MethodHead, at, nil).Is(http.StatusOK)
	for line := range strings.Lines(string(l.Client().Get(at).Is(http.StatusOK).Body)) {
		check.True(t, "whoever looks is sent a comment: "+line, strings.HasPrefix(line, "#"))
	}
	check.Equal(t, "what is written down", l.happened(), []models.EventKind{models.EventBooted})

	const why = "It has Secure Boot on, and refused to start Debian 13."
	check.Equal(t, "what its console says", l.ownDisk(at), "web01 boots from its own disk. "+why+
		" Nobody that it trusts has signed that. Turn Secure Boot off in its firmware, or have it boot something else.")
	check.Contains(t, l.boots(at), "\nprompt --timeout 10000 ||\n")
	var last models.Event
	check.OK(t, l.DB.Order("id DESC").Take(&last).Error)
	check.Equal(t, "what is written down", []string{string(last.Kind), last.Detail}, []string{"stopped", why})

	rescue := l.machine("rescue01", "52:54:00:4a:10:0c", seed.Entry(t, l.DB, "Rescue"))
	l.boots("/boot.ipxe?mac=52:54:00:4a:10:0c")
	for said, want := range map[string]string{
		"secure=&error=0x2e008081": "It could not start Rescue (https://ipxe.org/2e008081).",
		"secure=01&error=":         "It could not start Rescue.",
		"error=ever+so+much":       "It could not start Rescue.",
	} {
		check.Equal(t, said, l.ownDisk("/install/"+rescue.Token+"/refused?"+said), "rescue01 boots from its own disk. "+want)
	}
	check.Equal(t, "a machine that is not here", l.ownDisk("/install/somebody/refused"), "No machine has this address, or not any more.")
}

func TestAnInstallThatNothingWasHeardOfAgain(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(ask)
	l.boots(ask) // Nothing is on its disk yet, so it may.
	l.Client().Get("/autoinstall/" + l.token()).Is(http.StatusOK)
	script := l.boots(ask)
	check.Contains(t, script, "echo Netboot: web01 boots from its own disk. It asked to boot again before its installer had said that it was done.\n")
	check.Contains(t, script, "prompt --timeout 10000")
}

// The disk that something went onto is shown to people, and is whatever a machine says.
func TestOnlyADiskIsTakenForOne(t *testing.T) {
	t.Parallel()
	for said, want := range map[string]string{
		"/dev/nvme0n1p2":           "/dev/nvme0n1p2",
		"/dev/mapper/vg-root":      "/dev/mapper/vg-root",
		"disk+0":                   "disk 0",
		"":                         "",
		"tmpfs":                    "",
		"%3Cscript%3E":             "",
		"/dev/sda%20and%20the+cat": "",
	} {
		l := open(t)
		l.Client().Post("/install/"+l.token()+"/done?root="+said, nil).Is(http.StatusOK)
		var event models.Event
		check.OK(t, l.DB.Take(&event, "kind = ?", models.EventFinished).Error)
		check.Equal(t, said, event.Detail, want)
	}
}

func TestAMachineThatNobodyAddedGoesOn(t *testing.T) {
	t.Parallel()
	l := open(t)
	const path = "/boot.ipxe?mac=52-54-00-12-34-99"
	const said = "52:54:00:12:34:99 boots from its own disk. Nobody has added it to Netboot."
	strangers := func() (n int64) {
		t.Helper()
		check.OK(t, l.DB.Model(&models.Stranger{}).Where("mac = ?", "52:54:00:12:34:99").Count(&n).Error)
		return n
	}
	l.ipxe().Do(http.MethodHead, path, nil).Is(http.StatusOK)
	check.Contains(t, string(l.Client().Get(path).Is(http.StatusOK).Body), said)
	check.Equal(t, "how many are written down of who only looks", strangers(), int64(0))

	check.Equal(t, "what it says", l.ownDisk(path), said)
	check.Equal(t, "how many are written down", strangers(), int64(1))
}

func TestTheAddressOfTheScriptNeedsNothingInIt(t *testing.T) {
	t.Parallel()
	l := open(t)
	check.Equal(t, "the script", l.boots("/boot.ipxe"), "#!ipxe\nchain http://example.com/boot.ipxe?mac=${netX/mac}\n")

	// An iPXE that has nothing to fill in would go on asking for ever.
	for _, odd := range []string{"/boot.ipxe?mac=", "/boot.ipxe?mac=$%7BnetX/mac%7D"} {
		check.Equal(t, odd, l.ownDisk(odd),
			"The address of this script ends in ?mac=$ {netX/mac}, where iPXE fills in a MAC. It came without one.")
	}
	check.Equal(t, "what is written down", l.happened(), []models.EventKind{})
}

// The installer of Debian takes the address that DHCP has for iPXE to be its answer file, and
// stops at the first line there that is none of it. A real install showed that.
func TestWhateverIsNotIPXEIsSentNothingButComments(t *testing.T) {
	t.Parallel()
	l := open(t)
	for _, path := range []string{ask, "/boot.ipxe", "/boot.ipxe?mac=$%7BnetX/mac%7D"} {
		answer := l.Client().With("User-Agent", "Wget").Get(path).Is(http.StatusOK)
		for line := range strings.Lines(string(answer.Body)) {
			check.True(t, "a comment: "+line, strings.HasPrefix(line, "#"))
		}
	}
	check.Contains(t, string(l.Client().Get(ask).Body), "# kernel http://example.com/media/debian-13/vmlinuz ")
	check.Equal(t, "what is written down", l.happened(), []models.EventKind{})
}

func TestWhoLooksIsNoMachine(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.ipxe().Do(http.MethodHead, ask, nil).Is(http.StatusOK)
	for _, file := range []string{"", "/user-data", "/netboot.apkovl.tar.gz"} {
		l.Client().Do(http.MethodHead, "/autoinstall/"+l.token()+file, nil).Is(http.StatusOK)
	}
	check.Equal(t, "what is written down", l.happened(), []models.EventKind{})
	check.Contains(t, l.boots(ask), "\nkernel ")
}

func TestNothingThatAMachineIsToldIsKeptOnTheWay(t *testing.T) {
	t.Parallel()
	l := open(t)
	at := "/autoinstall/" + l.token()
	for _, path := range []string{ask, "/boot.ipxe", at, at + "/user-data", at + "/netboot.apkovl.tar.gz", "/autoinstall/somebody", "/install/" + l.token() + "/done"} {
		check.Equal(t, path, l.ipxe().Get(path).Header.Get("Cache-Control"), "no-store")
	}
}

func TestAnAnswerFileIsFoundOnlyByItsToken(t *testing.T) {
	t.Parallel()
	l := open(t)
	for _, path := range []string{"/autoinstall/1", "/autoinstall/" + mac, "/autoinstall/web01", "/autoinstall?machine=1", "/autoinstall/", "/autoinstall/1/user-data"} {
		answer := l.Client().Get(path).Is(http.StatusNotFound)
		check.Lacks(t, string(answer.Body), "hostname")
	}
	answer := l.Client().Get("/autoinstall/somebody")
	check.Equal(t, "what it says", string(answer.Body), "# netboot: No machine has this address, or not any more.\n")

	// What installs nothing has no answers to give.
	rescue := l.machine("rescue01", "52:54:00:4a:10:0c", seed.Entry(t, l.DB, "Rescue"))
	answer = l.Client().Get("/autoinstall/" + rescue.Token).Is(http.StatusNotFound)
	check.Equal(t, "what it says", string(answer.Body), "# netboot: rescue01 is not being installed.\n")
}

func TestAnInstallThatCannotGoWellIsNotBegun(t *testing.T) {
	t.Parallel()
	l := open(t)
	broken := l.machine("web02", "52:54:00:4a:10:0c", seed.Entry(t, l.DB, "Debian 12", l.answers("broken", "{{ hostname | upcase }}\n")))
	const why = "The answer file broken can't be filled in."
	check.Contains(t, l.ownDisk("/boot.ipxe?mac=52:54:00:4a:10:0c"), "web02 boots from its own disk. "+why)
	l.Client().Get("/autoinstall/" + broken.Token).Is(http.StatusNotFound)

	// It can also be broken after that.
	l.boots(ask)
	check.OK(t, l.DB.Model(&models.Template{}).Where("name = ?", "debian-preseed").UpdateColumn("body", "{% if %}").Error)
	answer := l.Client().Get("/autoinstall/" + l.token()).Is(http.StatusUnprocessableEntity)
	check.Contains(t, string(answer.Body), "# netboot: The answer file debian-preseed can’t be filled in. ")
	check.Equal(t, "what its next boot says", l.ownDisk(ask), "web01 boots from its own disk.")
}

func TestAMachineIsToldToComeBackToWhereItHasBeen(t *testing.T) {
	t.Parallel()
	const link = "/media/debian-13/vmlinuz"
	l := openWith(t, map[string]string{"trusted_proxies": "10.0.0.1"})
	proxied := l.ipxe().From("10.0.0.1:5000").With("X-Forwarded-For", "10.20.0.21")
	for name, c := range map[string]struct {
		client *apptest.Client
		want   string
	}{
		"straight":                       {l.ipxe(), "http://example.com"},
		"through a proxy":                {proxied.With("X-Forwarded-Proto", "https").With("X-Forwarded-Host", "boot.example.org"), "https://boot.example.org"},
		"through one that says little":   {proxied, "http://example.com"},
		"through two":                    {proxied.With("X-Forwarded-Proto", "https, http").With("X-Forwarded-Host", "a.example.org:8443, b"), "https://a.example.org:8443"},
		"through one that says the port": {proxied.With("X-Forwarded-Proto", "https").With("X-Forwarded-Host", "boot.example.org:443"), "https://boot.example.org"},
		"through one that says nonsense": {proxied.With("X-Forwarded-Proto", "gopher").With("X-Forwarded-Host", "a b/c"), "http://example.com"},
		"through one that nobody knows":  {l.ipxe().With("X-Forwarded-For", "10.20.0.21").With("X-Forwarded-Host", "evil.example.org"), "http://example.com"},
	} {
		check.True(t, name, strings.Contains(string(c.client.Get(ask).Body), "\nkernel "+c.want+link+" "))
	}

	set := openWith(t, map[string]string{"public_url": "http://10.20.0.5:8080/"})
	check.Contains(t, set.boots(ask), "\nkernel http://10.20.0.5:8080"+link+" ")
	check.Contains(t, set.boots("/boot.ipxe"), "chain http://10.20.0.5:8080/boot.ipxe?")
	check.Contains(t, set.boots(ask), " url=http://10.20.0.5:8080/autoinstall/")
}

func TestCloudInitFindsAllItAsksFor(t *testing.T) {
	t.Parallel()
	l := open(t)
	at := "/autoinstall/" + l.token()
	for file, want := range map[string]string{
		"/meta-data":      fmt.Sprintf("instance-id: netboot-%d\n", l.web01.ID),
		"/user-data":      "d-i netcfg/get_hostname string web01\n",
		"/network-config": "",
		"/vendor-data":    "",
	} {
		check.Equal(t, file, string(l.Client().Get(at+file).Is(http.StatusOK).Body), want)
		l.Client().Get("/autoinstall/somebody" + file).Is(http.StatusNotFound)
	}
}

func TestAlpineIsGivenItsAnswersAsAnOverlay(t *testing.T) {
	t.Parallel()
	l := open(t)
	answer := l.Client().Get("/autoinstall/" + l.token() + "/netboot.apkovl.tar.gz").Is(http.StatusOK)
	check.Equal(t, "what it is", answer.Header.Get("Content-Type"), "application/gzip")
	archive := tar.NewReader(check.Must[*gzip.Reader](t)(gzip.NewReader(bytes.NewReader(answer.Body))))
	for {
		header := check.Must[*tar.Header](t)(archive.Next())
		if header.Name == "etc/local.d/netboot-install.start" {
			break
		}
	}
	check.Equal(t, "the script in it", string(check.Must[[]byte](t)(io.ReadAll(archive))), "d-i netcfg/get_hostname string web01\n")
	check.Equal(t, "what is written down", l.happened(), []models.EventKind{models.EventStarted})
	l.Client().Get("/autoinstall/somebody/netboot.apkovl.tar.gz").Is(http.StatusNotFound)
}

func TestWindowsIsInstalled(t *testing.T) {
	t.Parallel()
	l := open(t)
	check.OK(t, l.DB.Create(&models.Snippet{Name: "windows-install", Format: models.FormatAny, Body: "fetch {{ windows_sources }}\n"}).Error)
	entry := seed.Entry(t, l.DB, "Windows Server 2025", l.answers("windows-unattend", "<ComputerName>{{ hostname }}</ComputerName>\n"),
		func(e *models.BootEntry) {
			e.Method, e.Kernel = models.MethodWindows, ""
			e.Files = map[string]string{"bootmgr": "/w/bootmgr", "bcd": "/w/bcd", "boot.sdi": "/w/boot.sdi", "boot.wim": "/w/sources/boot.wim"}
		})
	check.OK(t, l.DB.Model(&models.Template{}).Where("name = ?", "windows-unattend").UpdateColumn("format", models.FormatUnattend).Error)
	win01 := l.machine("win01", "52:54:00:4a:10:0c", entry)
	at := "/autoinstall/" + win01.Token
	get := func(path string) string {
		t.Helper()
		return string(l.Client().Get(path).Is(http.StatusOK).Body)
	}

	script := l.boots("/boot.ipxe?mac=52:54:00:4a:10:0c")
	for _, file := range []string{"winpeshl.ini", "netboot-fetch.exe", "netboot-drivers.zip", "install.cmd"} {
		check.Contains(t, script, "initrd --name "+file+" http://example.com"+at+"/"+file+" "+file+"\n")
	}
	check.Equal(t, "what starts first", get(at+"/winpeshl.ini"), boot.StartWith)
	check.Equal(t, "what fetches the rest", get(at+"/netboot-fetch.exe"), apptest.Fetcher)
	check.Equal(t, "the drivers of an image that is not here", get(at+"/netboot-drivers.zip"), "PK\x05\x06"+strings.Repeat("\x00", 18))
	check.Equal(t, "what is written down before it installs", l.happened(), []models.EventKind{models.EventBooted})
	check.Equal(t, "what installs it", get(at+"/install.cmd"), "fetch http://example.com/w/sources\r\n")
	check.Equal(t, "what is written down then", l.happened(), []models.EventKind{models.EventBooted, models.EventStarted})
	check.Equal(t, "its answer file", get(at), "<ComputerName>win01</ComputerName>\n")

	// Its disk is wiped by then, and Windows can do nothing with the answers for something else.
	check.OK(t, l.DB.Model(win01).UpdateColumn("boot_entry_id", l.entry.ID).Error)
	check.Equal(t, "its answer file, once it is set to Debian", get(at), "<ComputerName>win01</ComputerName>\n")
	check.Equal(t, "what fetches the rest", get(at+"/netboot-fetch.exe"), apptest.Fetcher)
	get("/install/" + win01.Token + "/done?root=disk+0")

	// What there is for Windows is not for others, nor for nobody.
	l.Client().Get("/autoinstall/" + l.token() + "/netboot-fetch.exe").Is(http.StatusNotFound)
	l.Client().Get("/autoinstall/" + l.token() + "/netboot-drivers.zip").Is(http.StatusNotFound)
	for _, file := range []string{"winpeshl.ini", "netboot-fetch.exe", "netboot-drivers.zip", "install.cmd"} {
		l.Client().Get("/autoinstall/somebody/" + file).Is(http.StatusNotFound)
	}
	win02 := l.machine("win02", "52:54:00:4a:10:0d", entry)
	check.OK(t, l.DB.Model(win02).UpdateColumn("next_boot", models.BootOwnDisk).Error)
	answer := l.Client().Get("/autoinstall/" + win02.Token + "/netboot-fetch.exe").Is(http.StatusNotFound)
	check.Equal(t, "what it says", string(answer.Body), "# netboot: win02 is not being installed.\n")
}

// An image can be broken in a place that nothing else looks at, and most machines need no driver.
func TestWindowsPEStartsWithoutTheDriversOfABrokenImage(t *testing.T) {
	t.Parallel()
	var sources string
	l := openWith(t, nil, func(cfg *config.Config) { sources = filepath.Join(cfg.DataDir, "media", "w", "sources") })
	check.OK(t, os.MkdirAll(sources, 0o750))
	for _, name := range []string{"boot.wim", "install.wim"} {
		check.OK(t, os.WriteFile(filepath.Join(sources, name), []byte("broken"), 0o600))
	}
	entry := seed.Entry(t, l.DB, "Windows Server 2025", l.answers("windows-unattend", "<unattend/>\n"), func(e *models.BootEntry) {
		e.Method, e.Kernel, e.Files = models.MethodWindows, "", map[string]string{"boot.wim": "/media/w/sources/boot.wim"}
	})
	win01 := l.machine("win01", "52:54:00:4a:10:0c", entry)
	answer := l.Client().Get("/autoinstall/" + win01.Token + "/netboot-drivers.zip").Is(http.StatusOK)
	check.Equal(t, "what it is", answer.Header.Get("Content-Type"), "application/zip")
	check.Equal(t, "how much there is of an empty archive", len(answer.Body), 22)
}

// It takes an installer a minute to start, and in that somebody can set its machine to something
// else. That is for when it is next asked to install.
func TestAnInstallerThatIsOnItsWayGetsItsOwnAnswers(t *testing.T) {
	t.Parallel()
	l := open(t)
	ubuntu := seed.Entry(t, l.DB, "Ubuntu 24.04", l.answers("ubuntu-autoinstall", "#cloud-config\nautoinstall: {version: 1}\n"))
	token := l.token()
	l.boots(ask)
	l.As(models.RoleOperator).
		Patch(fmt.Sprintf("/api/v1/machines/%d", l.web01.ID), map[string]any{"boot_entry_id": ubuntu.ID}).Is(http.StatusOK)
	answers := l.Client().Get("/autoinstall/" + token).Is(http.StatusOK)
	check.Equal(t, "its answer file", string(answers.Body), "d-i netcfg/get_hostname string web01\n")
}

// Nobody has signed in here, so what went wrong inside is for the log.
func TestWhatGoesWrongInsideIsNotDescribed(t *testing.T) {
	t.Parallel()
	const said = "Something went wrong on the server."
	l := open(t)
	l.Faults.Each(t, func() error {
		script := l.boots(ask)
		if !strings.Contains(script, "echo Netboot: "+said) {
			return nil
		}
		check.Lacks(t, script, "database")
		return errors.New(said)
	})
	check.Equal(t, "what is written down", l.happened(), []models.EventKind{models.EventBooted})

	l.Faults.Each(t, func() error {
		script := l.boots("/boot.ipxe?mac=52:54:00:12:34:99")
		if !strings.Contains(script, said) {
			return nil
		}
		return errors.New(said)
	})

	token := l.token()
	l.Faults.Each(t, func() error {
		if !strings.Contains(l.boots("/install/"+token+"/refused"), said) {
			return nil
		}
		return errors.New(said)
	})
	_, _, err := installs.New(l.DB, testsupport.Logger()).Install(t.Context(), l.web01.ID)
	check.OK(t, err)
	token = l.token()
	for _, path := range []string{"/autoinstall/" + token + "/netboot-fetch.exe", "/autoinstall/" + token, "/install/" + token + "/failed", "/install/" + token + "/done"} {
		l.Faults.Each(t, func() error {
			answer := l.Client().Get(path)
			if answer.Status < http.StatusInternalServerError {
				return nil
			}
			check.Equal(t, path, string(answer.Body), "# netboot: "+said+"\n")
			return errors.New(said)
		})
	}
	check.True(t, "it did finish", slices.Contains(l.happened(), models.EventFinished))
}

// A whole rack is done at the same moment. A machine says so once, so none may be refused.
func TestARackIsDoneAtTheSameMoment(t *testing.T) {
	t.Parallel()
	l := open(t)
	const rack = 40
	for i := range rack {
		mac := fmt.Sprintf("52:54:00:00:00:%02x", i)
		l.machine(fmt.Sprintf("rack%02d", i), models.MAC(mac), l.entry)
		l.boots("/boot.ipxe?mac=" + mac)
	}
	start := make(chan struct{})
	var all sync.WaitGroup
	for i := range rack {
		all.Go(func() {
			<-start
			if told := l.Client().Post(fmt.Sprintf("/install/RACK%02dT0KEN/done", i), nil); told.Status != http.StatusOK {
				t.Errorf("rack%02d is told %d: %s", i, told.Status, told.Body)
			}
		})
	}
	close(start)
	all.Wait()
	var finished int64
	check.OK(t, l.DB.Model(&models.Install{}).Where("outcome = ?", models.OutcomeFinished).Count(&finished).Error)
	check.Equal(t, "how many are done", finished, int64(rack))
}
