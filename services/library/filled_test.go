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

package library_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/render"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// lab fills in the files that Netboot comes with, for a machine that was asked a lot of: two
// cards with addresses of their own of both kinds, large frames, and a VLAN.
type lab struct {
	*testing.T
	db    *gorm.DB
	files *library.Library
	web01 *models.Machine
}

func open(t *testing.T) *lab {
	t.Helper()
	l := &lab{T: t, db: testsupport.OpenDB(t), files: check.Must[*library.Library](t)(library.Load())}
	seed.Network(t, l.db, "Servers", "10.20.0.0/24", func(n *models.Network) {
		n.Gateway, n.NameServers, n.Domain, n.MTU = seed.IP("10.20.0.1"), []string{"10.20.0.53", "10.20.0.54"}, "lab.example", 9000
	})
	seed.Network(t, l.db, "Storage", "10.30.0.0/24", func(n *models.Network) { n.MTU = 9000 })
	entry := seed.Entry(t, l.db, "Windows Server 2025", func(e *models.BootEntry) {
		e.Method, e.Files = models.MethodWindows, map[string]string{"boot.wim": "/media/windows/sources/boot.wim"}
	})
	l.web01 = seed.Machine(t, l.db, "web01",
		func(m *models.Machine) { m.Hostname, m.Token, m.BootEntryID = "web01.lab.example", "T0KEN", &entry.ID },
		seed.On("eno1", "52:54:00:4a:10:0b", "10.20.0.21"), seed.On("eno2", "", "10.30.0.21"),
		func(m *models.Machine) {
			m.Interfaces[0].Fixed, m.Interfaces[1].Fixed, m.Interfaces[1].VLAN = true, true, 101
			m.Interfaces[0].IPv6Address, m.Interfaces[0].IPv6Prefix, m.Interfaces[0].IPv6Gateway = seed.IP("2001:db8:20::21"), 64, seed.IP("fe80::1")
			m.Interfaces[1].IPv6Address, m.Interfaces[1].IPv6Prefix = seed.IP("2001:db8:30::21"), 64
		})
	return l
}

// told is variables of the machine.
type told map[string]string

func (l *lab) sent(file *models.Template, said told) *boot.Sent {
	l.Helper()
	text := check.Must[[]byte](l)(json.Marshal(said))
	check.OK(l, l.db.Model(&models.Machine{}).Where("id = ?", l.web01.ID).UpdateColumn("variables", string(text)).Error)
	snippets := func(_ context.Context, name string) (string, error) {
		at := slices.IndexFunc(l.files.Snippets, func(f library.File) bool { return f.Name == name })
		if at < 0 {
			return "", apierr.NotFound("There is no snippet called “%s”.", name)
		}
		return l.files.Snippets[at].Text, nil
	}
	none := func(string) ([]images.Edition, error) { return nil, nil }
	writer := boot.New(plan.New(l.db), render.New(snippets), none, nil, nil, fstest.MapFS{"netboot-fetch-x86_64.exe": {}})
	return check.Must[*boot.Sent](l)(writer.For(l.Context(), plan.For{Machine: l.web01.ID, Answers: file}, "http://10.20.0.5:8080"))
}

// starter is one of the files as this machine gets it.
func (l *lab) starter(name string, said told) string {
	l.Helper()
	at := slices.IndexFunc(l.files.Starters, func(f library.File) bool { return f.Name == name })
	file := &models.Template{Name: name, Format: models.FormatOther, Body: l.files.Starters[at].Text}
	return check.Must[string](l)(l.sent(file, said).AnswerFile(l.Context()))
}

// filled is any text as this machine gets it.
func (l *lab) filled(body string, said told) string {
	l.Helper()
	file := &models.Template{Name: "test", Format: models.FormatOther, Body: body}
	return check.Must[string](l)(l.sent(file, said).AnswerFile(l.Context()))
}

// windowsPE is what Windows PE runs.
func (l *lab) windowsPE(said told) string {
	l.Helper()
	file := &models.Template{Name: "windows-unattend", Format: models.FormatUnattend}
	return check.Must[string](l)(l.sent(file, said).InstallCmd(l.Context()))
}

func (l *lab) has(what, text string, parts ...string) {
	l.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			l.Errorf("%s has no %q in it:\n%s", what, part, text)
		}
	}
}

func (l *lab) hasNot(what, text string, parts ...string) {
	l.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			l.Errorf("%s has %q in it, and should not:\n%s", what, part, text)
		}
	}
}

// lineWith is the first line of a text that has something in it.
func lineWith(text, part string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, part) {
			return line
		}
	}
	return ""
}

func between(t testing.TB, text, from, to string) string {
	t.Helper()
	_, rest, began := strings.Cut(text, from)
	inside, _, ended := strings.Cut(rest, to)
	if !began || !ended {
		t.Fatalf("there is nothing between %q and %q in\n%s", from, to, text)
	}
	return inside
}

var linux = []string{"debian-preseed", "ubuntu-autoinstall", "rhel-kickstart", "opensuse-agama", "alpine-install", "arch-install"}

func TestEveryStarterKnowsTheMachine(t *testing.T) {
	t.Parallel()
	l := open(t)
	for name, parts := range map[string][]string{
		// A preseed is fetched over a network that is set up already, so the first card and the
		// hostname are on the kernel's command line for that one.
		"debian-preseed":     {"10.30.0.21"},
		"ubuntu-autoinstall": {"web01.lab.example", "10.20.0.21", "10.30.0.21"},
		"rhel-kickstart":     {"--hostname=web01.lab.example", "10.20.0.21", "10.30.0.21"},
		"opensuse-agama":     {"web01.lab.example", "10.20.0.21", "10.30.0.21"},
		"alpine-install":     {"web01.lab.example", "10.20.0.21", "10.30.0.21"},
		"arch-install":       {"web01.lab.example", "10.20.0.21", "10.30.0.21"},
		// Windows knows a card only by its MAC, and the second one has none yet.
		"windows-unattend": {"<ComputerName>web01</ComputerName>", "10.20.0.21/24"},
	} {
		text := l.starter(name, nil)
		l.has(name, text, parts...)
		l.hasNot(name, text, "{{", "{%")
	}
}

// Nobody has said which disk, so each file has to look for it on every bus. One that wrote
// down a guess would wipe the wrong one, or find none on NVMe.
func TestEveryStarterLooksForItsDisk(t *testing.T) {
	t.Parallel()
	l := open(t)
	for _, name := range linux {
		text := l.starter(name, nil)
		l.has(name, text, "for NAME in nvme*n* sd* vd* xvd* mmcblk*; do")
		for line := range strings.SplitSeq(text, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") {
				l.hasNot(name, line, "/dev/sda", "/dev/nvme0n1")
			}
		}
		l.has(name, l.starter(name, told{"disk_type": "nvme"}), "for NAME in nvme*n*; do")

		text = l.starter(name, told{"disk": "/dev/sdb"})
		l.has(name, text, `readlink -f "/dev/sdb"`)
		l.hasNot(name, text, "/sys/block")
	}
}

// Which disk it is is known only once the installer runs, so what has found it has to hand it
// on to what partitions it.
func TestTheDiskThatWasFoundIsTheOneInstalledOnto(t *testing.T) {
	t.Parallel()
	l := open(t)
	for name, parts := range map[string][]string{
		"debian-preseed":     {`debconf-set partman-auto/disk "$DISK"`, `debconf-set grub-installer/bootdev "$DISK"`, `wipefs --all --force "$DISK"`},
		"rhel-kickstart":     {"--only-use=$DISK_NAME", "--drives=$DISK_NAME", "%include /tmp/netboot-disk.ks", `wipefs --all --force "$DISK"`},
		"ubuntu-autoinstall": {`s|@@DISK@@|$DISK|`, `path: "@@DISK@@"`},
	} {
		l.has(name, l.starter(name, nil), parts...)
	}
	for _, name := range linux {
		text := l.starter(name, nil)
		check.True(t, name+" says what it installed onto", strings.Contains(text, "?root=$ROOT") || strings.Contains(text, "?root=$DISK"))
	}

	// One file is for machines with UEFI and for those with BIOS.
	l.has("the preseed", l.starter("debian-preseed", nil), "$iflabel{ gpt }", "method{ efi }")
	l.has("the kickstart", l.starter("rhel-kickstart", nil), "reqpart")
}

func TestWhatIsSaidOnceIsHeardInEveryFile(t *testing.T) {
	t.Parallel()
	l := open(t)
	said := told{
		"domain": "other.example", "ntp_server": "time.example.com", "keymap": "de", "packages": "vim  htop", "filesystem": "ext4",
	}
	for name, parts := range map[string][]string{
		"debian-preseed":     {"d-i clock-setup/ntp-server string time.example.com", "systemd-timesyncd", "NTP=time.example.com", "server time.example.com iburst"},
		"ubuntu-autoinstall": {"search: [other.example]", "NTP=time.example.com"},
		"rhel-kickstart":     {"server time.example.com iburst", "ext4"},
		"opensuse-agama":     {`"dnsSearchlist": ["other.example"]`, `"chrony"`, "server time.example.com iburst", "ext4"},
		"alpine-install":     {`DNSOPTS="-d other.example 10.20.0.53`, "apk add chrony", "rc-update add chronyd default", "server time.example.com iburst", "ext4"},
		"arch-install":       {"Domains=other.example", "KEYMAP=de", "NTP=time.example.com", "ext4"},
		"windows-unattend":   {"<DNSDomain>other.example</DNSDomain>"},
	} {
		text := l.starter(name, said)
		l.has(name, text, parts...)
		if name != "windows-unattend" { // which installs what is in its image
			l.has(name, text, "vim", "htop")
		}
	}
}

// Where nobody has said what root's password is, no password lets anybody in. The systems that
// lock it by themselves are told nothing about it.
func TestNobodyGetsInWithoutAPassword(t *testing.T) {
	l := open(t)
	const hash = "$6$abc$def"
	for name, line := range map[string]string{
		"debian-preseed": "\nd-i passwd/root-password-crypted password %\n",
		"rhel-kickstart": "\nrootpw --iscrypted %\n",
		"opensuse-agama": `"password": "%"`,
		"alpine-install": "\necho 'root:%' | chpasswd -e\n",
	} {
		l.has(name, l.starter(name, nil), strings.ReplaceAll(line, "%", "*"))
		l.has(name, l.starter(name, told{"root_password_crypted": hash}), strings.ReplaceAll(line, "%", hash))
	}
	for name, part := range map[string]string{"ubuntu-autoinstall": "chpasswd:", "arch-install": "usermod -p"} {
		l.hasNot(name, l.starter(name, nil), part)
		l.has(name, l.starter(name, told{"root_password_crypted": hash}), part, hash)
	}
}

// An installer asks for all of the card it came over but how large its frames are. So a
// machine on a network with large ones dropped them once it was installed.
func TestTheFirstCardKeepsItsMTU(t *testing.T) {
	t.Parallel()
	l := open(t)
	for name, part := range map[string]string{
		"debian-preseed": `\2 mtu 9000/" /etc/network/interfaces`, "rhel-kickstart": "--mtu=9000", "ubuntu-autoinstall": "mtu: 9000",
	} {
		l.has(name, l.starter(name, nil), part)
	}
	// Windows has no place for it in its answer file, and is told when it first starts. The
	// line is in quotes, or the batch file would take what is in it for its own.
	line := lineWith(l.windowsPE(nil), "NlMtuBytes")
	l.has("what Windows runs first", line, ">> %FIRST% echo powershell", "-NlMtuBytes 9000", "MacAddress -eq '52-54-00-4a-10-0b'")
	check.True(t, "its quotes are closed", strings.Count(line, `"`)%2 == 0 && !strings.Contains(line, "%%"))
}

// A network can lead nowhere, and then it has neither a gateway nor name servers. An installer
// that is told that there is one, and not where, stops at that.
func TestAMachineOnAClosedOffNetworkIsToldOfNoWayOut(t *testing.T) {
	t.Parallel()
	l := open(t)
	var servers models.Network
	check.OK(t, l.db.Take(&servers, "name = ?", "Servers").Error)
	servers.Gateway, servers.NameServers, servers.Domain = models.IP{}, nil, ""
	check.OK(t, l.db.Save(&servers).Error)
	check.OK(t, l.db.Model(&models.Interface{}).Where("machine_id = ?", l.web01.ID).UpdateColumn("ipv6_gateway", models.IP{}).Error)
	l.profile(nil)
	l.unattend(nil)
	for _, name := range []string{"alpine-install", "arch-install", "opensuse-agama", "rhel-kickstart", "ubuntu-autoinstall", "windows-unattend"} {
		text := l.starter(name, nil)
		l.has(name, text, "10.20.0.21")
		for line := range strings.SplitSeq(text, "\n") {
			// A script within a profile is one line, with all that is said about it.
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && !strings.Contains(line, `"content":`) {
				l.hasNot("a line of "+name, line, "gateway ", "gateway4", "gateway=", "Gateway=", "NextHop", "via:", "nameserver", "DNS")
			}
		}
	}
}

// The preseed has its commands as one value, and a value there is one line. What came after a
// second one would be read as another setting, and passed over without a word.
func TestTheCommandsOfAPreseedAreOnOneLine(t *testing.T) {
	t.Parallel()
	l := open(t)
	text := l.starter("debian-preseed", nil)
	l.has("the early command", lineWith(text, "d-i partman/early_command string"), "/sys/block", "wipefs", "blockdev")
	late := lineWith(text, "d-i preseed/late_command string")
	l.has("the late command", late, "udev", "10.30.0.21", "/install/T0KEN/done")
	check.True(t, "it ends as it began", strings.HasSuffix(strings.TrimSpace(late), "'"))
}

// A disc of Debian has no curl on it, and that of Debian 11 no wget either. The installer stops
// where one is asked for that is not there.
func TestDebianInstallsWhatIsOnItsDisc(t *testing.T) {
	t.Parallel()
	l := open(t)
	off := l.starter("debian-preseed", told{"mirror_host": "none"})
	l.has("without a mirror", off, "\nd-i apt-setup/use_mirror boolean false\n", "\nd-i apt-setup/no_mirror boolean true\n", "\nd-i apt-setup/services-select multiselect\n", " ca-certificates xfsprogs\n")
	l.hasNot("without a mirror", off, "d-i mirror/", "apt-setup/security_host", "curl xfsprogs")
	for host, said := range map[string]told{"deb.debian.org": nil, "mirror.lab.example": {"mirror_host": "mirror.lab.example"}} {
		text := l.starter("debian-preseed", said)
		l.has("with one", text, "\nd-i mirror/http/hostname string "+host+"\n", "\nd-i apt-setup/services-select multiselect security, updates\n", " ca-certificates curl xfsprogs\n")
		l.hasNot("with one", text, "use_mirror", "no_mirror")
	}
	for host, said := range map[string]told{"security.debian.org": nil, "archive.debian.org": {"security_host": "archive.debian.org"}} {
		l.has("its updates", l.starter("debian-preseed", said), "\nd-i apt-setup/security_host string "+host+"\n")
	}
}

// Firmware with Secure Boot on starts no other GRUB from its disk, and the installer only knows it
// as something that is recommended. With a BIOS it wants to take it away, which it may not.
func TestDebianHasTheGRUBThatIsSignedForItsProcessor(t *testing.T) {
	t.Parallel()
	l := open(t)
	early := func(arch models.Arch) string {
		check.OK(t, l.db.Model(&models.BootEntry{}).Where("1 = 1").UpdateColumn("arch", arch).Error)
		return lineWith(l.starter("debian-preseed", nil), "d-i partman/early_command string")
	}
	for arch, signed := range map[models.Arch]string{models.ArchX8664: "amd64", models.ArchAArch64: "arm64"} {
		l.has("the one for "+string(arch), early(arch),
			` ; if [ -d /sys/firmware/efi ] && grep -q "Debian GNU/Linux" /etc/lsb-release; then `+
				`debconf-set pkgsel/include "$(debconf-get pkgsel/include) grub-efi-`+signed+`-signed" ; fi ; `)
	}
	for _, arch := range []models.Arch{models.ArchI386, models.ArchARM} {
		l.hasNot("Secure Boot is off with a UEFI of 32 bits", early(arch), "grub-efi")
	}
}

// The installer stops at a package that there is none of. In Debian 10 it is a part of systemd.
func TestDebian10HasNoPackageForItsTimeServer(t *testing.T) {
	t.Parallel()
	l := open(t)
	early := func(said told) string {
		return lineWith(l.starter("debian-preseed", said), "d-i partman/early_command string")
	}
	l.has("with a time server", early(told{"ntp_server": "time.example.com"}),
		` ; if grep -q "RELEASE=.10 " /etc/lsb-release; then `+
			`debconf-set pkgsel/include "$(debconf-get pkgsel/include | sed 's/ systemd-timesyncd//')" ; fi ; `)
	l.hasNot("without one", early(nil), "timesyncd")
}

func TestNoTimeServerIsWrittenWhereNoneIsSet(t *testing.T) {
	t.Parallel()
	for line := range strings.SplitSeq(open(t).filled(`{% include "time-server" %}`, nil), "\n") {
		check.True(t, "a line that does nothing: "+line, line == "" || strings.HasPrefix(line, "#"))
	}
}

// ---- openSUSE ------------------------------------------------------------------------------

// profile is what Agama is given, which an installer reads and nobody else: one comma too many
// stops it with a question that nobody is there to answer.
func (l *lab) profile(said told) map[string]any {
	l.Helper()
	body := between(l, l.starter("opensuse-agama", said), "<<'PROFILE'\n", "\nPROFILE\n")
	var profile map[string]any
	if err := json.Unmarshal([]byte(body), &profile); err != nil {
		l.Fatalf("the profile is no JSON: %v\n%s", err, body)
	}
	return profile
}

func TestAgamaIsGivenAProfile(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.profile(nil)
	profile := l.profile(told{"packages": "vim  htop", "root_password_crypted": "$6$salt$hash", "domain": "lab.example", "keymap": "de"})
	at := func(path ...string) any {
		value := any(profile)
		for _, name := range path {
			value = value.(map[string]any)[name]
		}
		return value
	}
	check.Equal(t, "its hostname", at("hostname", "static"), any("web01.lab.example"))
	check.Equal(t, "its disk", at("storage", "drives").([]any)[0].(map[string]any)["search"], any("@@DISK@@"))
	packages := at("software", "packages").([]any)
	check.Equal(t, "what it installs besides", packages[len(packages)-2:], []any{"vim", "htop"})
	script := at("scripts", "post").([]any)[0].(map[string]any)["content"].(string)
	l.has("what it runs when it is done", script, "?root=$ROOT")

	first := at("network", "connections").([]any)[0].(map[string]any)
	check.Equal(t, "the gateway of its first card", first["gateway4"], any("10.20.0.1"))
	check.Equal(t, "its MTU", first["mtu"], any(9000.0))
}

// An installer stops at a word that it does not know. These are from profile.schema.json of
// Agama 17: a test that only looked for what the file says would be wrong in the same way.
func TestAgamaIsToldOnlyWhatItKnows(t *testing.T) {
	t.Parallel()
	profile := open(t).profile(told{"domain": "lab.example", "ntp_server": "time.example.com", "keymap": "de"})
	knows := func(where string, value any, words string) {
		t.Helper()
		for word := range value.(map[string]any) {
			check.True(t, "Agama knows "+word+" in "+where, slices.Contains(strings.Fields(words), word))
		}
	}
	knows("its profile", profile, "files scripts bootloader dasd zfcp hostname security software questions product network user root "+
		"localization storage legacyAutoyastStorage iscsi")
	knows("root", profile["root"], "password hashedPassword sshPublicKey")
	knows("hostname", profile["hostname"], "static transient")
	knows("bootloader", profile["bootloader"], "stopOnBootMenu timeout extraKernelParams")
	knows("localization", profile["localization"], "language keyboard timezone")
	// The other cards are set up when it is done, because there is no word for a way back by them.
	connections := profile["network"].(map[string]any)["connections"].([]any)
	check.Equal(t, "its connections", len(connections), 1)
	for _, connection := range connections {
		knows("a connection", connection, "addresses autoconnect bond bridge customMacAddress dnsSearchlist gateway4 gateway6 id ieee-8021x "+
			"ignoreAutoDns interface macAddress match method4 method6 mtu nameservers persistent status vlan wireless")
	}
}

// ---- Windows -------------------------------------------------------------------------------

// unattend is what Windows reads when it first starts. It would stop at anything but XML.
func (l *lab) unattend(said told) string {
	l.Helper()
	text := l.starter("windows-unattend", said)
	in := xml.NewDecoder(strings.NewReader(text))
	for {
		_, err := in.Token()
		if errors.Is(err, io.EOF) {
			return text
		}
		if err != nil {
			l.Fatalf("this is no XML: %v\n%s", err, text)
		}
	}
}

func TestWindowsIsAnsweredWhatItWouldAsk(t *testing.T) {
	t.Parallel()
	l := open(t)
	text := l.unattend(nil)
	l.has("one with nothing set", text, "<TimeZone>UTC</TimeZone>", "<UILanguage>en-US</UILanguage>", `processorArchitecture="amd64"`,
		"<Identifier>52-54-00-4a-10-0b</Identifier>", "<NextHopAddress>10.20.0.1</NextHopAddress>", ">10.20.0.53<", ">10.20.0.54<")
	l.hasNot("one with nothing set", text, "<AdministratorPassword>", "<ProductKey>")
	// Microsoft's reference has these there and no others.
	for _, settings := range regexp.MustCompile(`(?s)<Ipv4Settings>(.*?)</Ipv4Settings>`).FindAllStringSubmatch(text, -1) {
		for _, tag := range regexp.MustCompile(`<([A-Za-z0-9]+)>`).FindAllStringSubmatch(settings[1], -1) {
			check.True(t, "Windows knows "+tag[1], slices.Contains([]string{"DhcpEnabled", "Metric", "RouterDiscoveryEnabled"}, tag[1]))
		}
	}

	l.has("one with all set", l.unattend(told{
		"windows_admin_password": "a<b&c", "windows_product_key": "VK7JG-NPHTM-C97JM-9MPGT-3V66T", "windows_timezone": "Eastern Standard Time",
		"locale": "de_DE.UTF-8",
	}), "<Value>YQA8AGIAJgBjAEEAZABtAGkAbgBpAHMAdAByAGEAdABvAHIAUABhAHMAcwB3AG8AcgBkAA==</Value>", "<ProductKey>VK7JG-NPHTM-C97JM-9MPGT-3V66T</ProductKey>",
		"<TimeZone>Eastern Standard Time</TimeZone>", "<UILanguage>de-DE</UILanguage>")

	// It has room for 15 characters there, and stops at more.
	check.OK(t, l.db.Model(l.web01).UpdateColumn("hostname", "a-name-much-longer-than-windows-allows.example.com").Error)
	l.has("a long name", l.unattend(nil), "<ComputerName>a-name-much-lon</ComputerName>")
}

func TestWindowsPEDecidesWhichDiskBeforeItWipesOne(t *testing.T) {
	t.Parallel()
	l := open(t)
	for name, one := range map[string]struct {
		said     told
		has, not []string
	}{
		"nothing": {
			nil, []string{`Services\disk\Enum /v Count`, "set MEANT=1\r\n", "This+machine+has+%DISKS%+disks.+Say", "No+disk+was+found.", "there+may+be+disks+that+it+does+not+see"},
			[]string{`"Type"`, "%FOUND%+of+them"},
		},
		"a disk": {told{"windows_disk": "2"}, []string{"set DISK=2"}, []string{`Services\disk\Enum`, "it+does+not+see"}},
		"the one of a kind": {
			told{"disk_type": "nvme"},
			[]string{
				`in ('diskpart /s X:\netboot-look.txt') do (`, "set MEANT=\r\n", `if /i "%%A"=="Type" if /i "%%B"=="NVMe" set MEANT=1`,
				"This+machine+has+%DISKS%+disks,+and+%FOUND%+of+them+nvme.+Say", "there+may+be+disks+that+it+does+not+see",
			},
			nil,
		},
		"another kind": {
			told{"disk_type": "scsi"}, []string{`if /i "%%B"=="SATA" set`, `if /i "%%B"=="SAS" set`, `if /i "%%B"=="SCSI" set`}, []string{`"NVMe"`},
		},
	} {
		text := l.windowsPE(one.said)
		l.has("when told "+name, text, one.has...)
		l.hasNot("when told "+name, text, one.not...)
		decided, wiped := strings.Index(text, "set DISK="), strings.Index(text, "diskpart /s %LAYOUT%")
		check.True(t, "it knows which before it wipes one, when told "+name, decided >= 0 && decided < wiped)
		// Which it cannot have without a network, nor with a mistake in it.
		has := strings.Index(text, `get "http://10.20.0.5:8080/autoinstall/T0KEN" X:\netboot-unattend.xml`)
		check.True(t, "it has its answer file before that, when told "+name, has >= 0 && has < decided)
	}
}

func TestWindowsPEInstallsWhatItIsTold(t *testing.T) {
	t.Parallel()
	l := open(t)
	text := l.windowsPE(nil)
	l.has("what it runs", text,
		// A driver that comes any later than that is refused.
		"\r\n%FETCH% unpack X:\\Windows\\System32\\netboot-drivers.zip X:\\Windows\r\n"+
			"if exist X:\\Windows\\netboot-drivers.reg reg import X:\\Windows\\netboot-drivers.reg\r\nwpeinit\r\n",
		// What people have added, which goes into both of them.
		`for /r %DRIVERS%\first %%I in (*.inf) do drvload "%%I"`, `dism /Image:W:\ /Add-Driver /Driver:%DRIVERS% /Recurse`,
		`get "http://10.20.0.5:8080/media/windows/sources/install.wim"`, `get "http://10.20.0.5:8080/media/windows/sources/install.esd"`,
		// Or a disk on SAS or SCSI cannot be written on.
		"select disk %DISK%\r\n>> %LAYOUT% echo online disk noerr\r\n>> %LAYOUT% echo attributes disk clear readonly noerr\r\n>> %LAYOUT% echo clean\r\n",
		// Or it depends on the size of the disk which of the two it gets.
		"echo convert gpt\r\n  >> %LAYOUT% echo create partition efi", "echo convert mbr noerr\r\n  >> %LAYOUT% echo create partition primary",
		"/Index:1 ", `bcdboot W:\Windows /s S: /f UEFI`, `bcdboot W:\Windows /s S: /f BIOS`,
		`get "http://10.20.0.5:8080/autoinstall/T0KEN"`, `post "http://10.20.0.5:8080/install/T0KEN/done?root=disk+%DISK%"`, "wpeutil reboot",
		`/install/T0KEN/failed?reason=Windows+PE+could+not+%STEP: =+%.`,
		// Or it never comes back to Netboot, at once or from when Windows has first started.
		"in ('%FETCH% network-first') do (", "copy %FETCH% W:\\Windows\\Setup\\Scripts\\netboot-fetch.exe",
		`>> %FIRST% echo "%%~dp0netboot-fetch.exe" network-first %NETWORK%`,
		// Or an edition with a desktop asks for a key when it first starts.
		`reg load HKLM\NETBOOT W:\Windows\System32\config\SOFTWARE`, "/v SetupDisplayedProductKey /t REG_DWORD /d 1 /f", `reg unload HKLM\NETBOOT`)
	l.hasNot("what it runs", text, "sshd", "w32tm")

	l.hasNot("where nobody could sign in", text, "SkipMachineOOBE") // so that it asks somebody
	l.has("where Administrator can", l.windowsPE(told{"windows_admin_password": "secret"}), `if "%%A"=="Client" (`, "/v SkipMachineOOBE", "/v SkipUserOOBE")
	l.has("with more to do", l.windowsPE(told{
		"windows_image": "4", "ntp_server": "time.example.com", "root_authorized_keys": "ssh-ed25519 AAAA one\nssh-ed25519 BBBB two",
	}), "/Index:4 ", `w32tm /config /manualpeerlist:"time.example.com" /syncfromflags:manual /update`,
		"administrators_authorized_keys echo ssh-ed25519 AAAA one", "administrators_authorized_keys echo ssh-ed25519 BBBB two",
		// Or sshd does not start, in many of its versions.
		`"%%ProgramData%%\ssh" /inheritance:r`,
		// Those before Windows Server 2025 do not have it.
		"sc query sshd ^|^| dism /Online /Add-Capability /CapabilityName:OpenSSH.Server~~~~0.0.1.0", "net start sshd")

	// What means something to a batch file is written so that it does not.
	l.has("a key with options", l.windowsPE(told{"root_authorized_keys": `from="10.0.0.0/8" ssh-ed25519 AAAA R&D <100%> Alice's^`}),
		`administrators_authorized_keys echo from=^"10.0.0.0/8^" ssh-ed25519 AAAA R^&D ^<100%%^> Alice's^^`+"\r\n")
}

// Windows PE has little in it. What comes after a pipe to something that it does not have is
// never run, and nothing says so: the machine starts again, and nobody knows why.
func TestWindowsPERunsOnlyWhatItHas(t *testing.T) {
	t.Parallel()
	l := open(t)
	for _, said := range []told{nil, {"disk_type": "nvme"}, {"disk_type": "scsi"}, {"windows_disk": "1"}, {"ntp_server": "time.example.com"}} {
		for line := range strings.SplitSeq(l.windowsPE(said), "\r\n") {
			line = strings.TrimSpace(line)
			// What is only written down here is run by Windows itself.
			if !strings.HasPrefix(line, "rem ") && !strings.HasPrefix(line, ">> %FIRST%") {
				l.hasNot("a line of its", line, "findstr", "find ", "powershell", "more ", "sort ", " | ")
			}
		}
	}
}

// Diskpart and DISM end with numbers below zero when something is wrong, and “errorlevel 1” is only
// for those from 1 on. An install went on without a disk to install onto.
func TestWindowsPENoticesWhatGoesWrong(t *testing.T) {
	t.Parallel()
	l := open(t)
	runs := regexp.MustCompile(`^(?:if .*\()?(diskpart|dism|bcdboot|copy|reg) `)
	ran := map[string]bool{}
	was := ""
	for line := range strings.SplitSeq(l.windowsPE(nil), "\r\n") {
		if strings.HasPrefix(line, "rem ") || line == "" {
			continue
		}
		if strings.HasPrefix(line, "if errorlevel ") {
			check.True(t, was+" ends with nothing below zero", strings.HasPrefix(was, "%FETCH% ") || was == ":fetched")
		}
		if tool := runs.FindStringSubmatch(was); tool != nil {
			ran[tool[1]] = true
			check.Equal(t, "what comes after "+was, line, "if %ERRORLEVEL% neq 0 goto failed")
		}
		was = line
	}
	check.Equal(t, "how many of them it runs", len(ran), 5)
}

// ---- all of them ---------------------------------------------------------------------------

// What nobody has set is empty, so a slip in a name would only be seen in a file with something
// missing. Whatever a file goes by is told by Netboot, or explained at the top of one.
func TestAFileUsesNoNameThatNobodyKnows(t *testing.T) {
	files := load(t)
	all := slices.Concat(files.Starters, files.Snippets)
	known := slices.Concat(variables.Filled, []string{"domain", "firmware", "filesystem"})
	for _, file := range all {
		for _, line := range regexp.MustCompile(`(?m)^#? +([a-z_]+) {2,}\S`).FindAllStringSubmatch(file.Text, -1) {
			known = append(known, line[1])
		}
	}
	for _, file := range all {
		here := slices.Clone(known)
		for _, set := range regexp.MustCompile(`{% (?:set|for) ([a-z_]+)`).FindAllStringSubmatch(file.Text, -1) {
			here = append(here, set[1], "loop")
		}
		for _, used := range regexp.MustCompile(`{{ *([a-z_]+)|{% (?:el)?if (?:not )?([a-z_]+)`).FindAllStringSubmatch(file.Text, -1) {
			name := used[1] + used[2]
			check.True(t, file.Name+" knows what "+name+" is", slices.Contains(here, name))
		}
	}
}
