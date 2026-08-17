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

package directives_test

import (
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
)

// becomes checks what a text is with a directive in it. The values are name=value.
func becomes(t *testing.T, f *directives.Format, text, id, want string, values ...string) {
	t.Helper()
	given := map[string]string{}
	for _, v := range values {
		name, value, _ := strings.Cut(v, "=")
		given[name] = value
	}
	if got := with(t, f, text, id, given); got != want {
		t.Errorf("%s\n--- got\n%s\n--- want\n%s", id, got, want)
	}
}

// changed is a text with a part of it replaced, which has to be there.
func changed(t *testing.T, text, old, now string) string {
	t.Helper()
	if strings.Count(text, old) != 1 {
		t.Fatalf("%q is there %d times", old, strings.Count(text, old))
	}
	return strings.Replace(text, old, now, 1)
}

// ---- lines --------------------------------------------------------------------------------

func TestACommandGoesInBesideThoseOfItsPart(t *testing.T) {
	f := format(t, "kickstart")
	text := starter(t, "kickstart")

	after := lineOf(t, text, "rootpw ") + 1
	edit := check.Must[directives.Edit](t)(f.Place(text, "user", nil))
	check.Equal(t, "the account", edit, directives.Edit{Line: after, Found: after, Lines: []string{
		`user --name=admin --groups=wheel --iscrypted --password={{ user_password_crypted | default("*", true) }}`,
	}})

	// The condition above it is about the root password, and not about this.
	either := "{% if a %}\nrootpw --iscrypted b\n{% else %}\nrootpw --lock\n{% endif %}\n"
	becomes(t, f, either+"selinux --enforcing\n", "user", either+"user --name=a --iscrypted --password={{ user_password_crypted | default(\"*\", true) }}\nselinux --enforcing\n",
		"username=a", "wheel=false")

	becomes(t, f, "# Where\nlang en_US\n# When\ntimezone UTC\n", "keyboard", "# Where\nlang en_US\nkeyboard --xlayouts=gb\n# When\ntimezone UTC\n", "layout=gb")
	becomes(t, f, "# When\ntimezone UTC\n", "lang", "lang en_GB\n# When\ntimezone UTC\n", "lang=en_GB")
	becomes(t, f, "## Language\n# When\ntimezone UTC\n", "lang", "## Language\nlang en_GB\n# When\ntimezone UTC\n", "lang=en_GB")
	becomes(t, f, "## Disk\nautopart\n", "lang", "lang en_GB\n\n## Disk\nautopart\n", "lang=en_GB")
	becomes(t, f, "timezone UTC", "selinux", "timezone UTC\n\nselinux --enforcing")
	becomes(t, f, "eula --agreed\n", "lang", "eula --agreed\n\nlang en_GB\n", "lang=en_GB")
}

func TestACommandIsNeverPutAfterASection(t *testing.T) {
	f := format(t, "kickstart")
	becomes(t, f, "%packages\n@core\n%end\n", "lang", "lang en_GB\n\n%packages\n@core\n%end\n", "lang=en_GB")
	becomes(t, f, "text\n\n# What it gets\n%packages\n@core\n%end\n", "rootpw-locked",
		"text\n\nrootpw --lock\n\n# What it gets\n%packages\n@core\n%end\n")
	check.Equal(t, "a section after the others", read(t, f, with(t, f, "text\n%pre\ntrue\n%end\n", "post", nil)).Lines["post"], []int{6})
}

func TestWhatIsThereIsReplaced(t *testing.T) {
	f := format(t, "kickstart")
	becomes(t, f, "lang de_DE\nkeyboard de\n", "lang", "lang en_GB\nkeyboard de\n", "lang=en_GB")
	becomes(t, f, "%packages\n@core\n{% if packages %}\n{{ packages }}\n{% endif %}\n%end\nreboot\n", "reboot",
		"%packages\n@core\n{% if packages %}\n{{ packages }}\n{% endif %}\n%end\npoweroff\n", "action=poweroff", "eject=false")
	becomes(t, f, "timezone UTC \\\n  --utc\nlang C\n", "timezone", "timezone Asia/Tokyo --utc\nlang C\n", "zone=Asia/Tokyo")

	// The condition was about this alone, so it goes too. One about more than this stays.
	becomes(t, f, "{% if a %}\n# If it is\nlang C\n{% endif %}\ntext\n", "lang", "lang en_GB\ntext\n", "lang=en_GB")
	becomes(t, f, "{% if a %}\nlang C\ntext\n{% endif %}\n", "lang", "{% if a %}\nlang en_GB\ntext\n{% endif %}\n", "lang=en_GB")
	becomes(t, f, "{% if a %}\ntext\n# English\nlang C\n{% endif %}\n", "lang", "{% if a %}\ntext\n# English\nlang en_GB\n{% endif %}\n", "lang=en_GB")
	becomes(t, f, "{% if a %}\nlang C\n{% else %}\nlang B\n{% endif %}\n", "lang", "{% if a %}\nlang en_GB\n{% else %}\nlang B\n{% endif %}\n", "lang=en_GB")
	becomes(t, f, "{% if a %}\nlang C\n{% endif %}\nlang B\n", "lang", "{% if a %}\nlang C\n{% endif %}\nlang en_GB\n", "lang=en_GB")
}

func TestOneTakesTheOtherOut(t *testing.T) {
	f := format(t, "kickstart")
	becomes(t, f, "rootpw --iscrypted x\ntext\n", "rootpw-locked", "rootpw --lock\ntext\n")
	becomes(t, f, "autopart\n", "disk-layout", "reqpart\npart / --fstype={{ filesystem }} --size=1 --grow\n", "separate_boot=false")
	becomes(t, f, "text\nnetwork --bootproto=dhcp\n", "network-dhcp", "text\nnetwork --bootproto=dhcp --device=link --hostname={{ fqdn }} --activate --onboot=yes\n")

	// All of a layout goes, but not what keeps the installer off the other disks.
	const disk = "ignoredisk --only-use=sda\nclearpart --all\n"
	for _, layout := range []string{
		"part /boot --size=1024\npart pv.1 --grow\nvolgroup vg pv.1\nlogvol / --vgname=vg\n",
		"reqpart\npart / --size=1 --grow\n",
		"autopart --type=btrfs --nohome\n",
	} {
		becomes(t, f, disk+layout+"bootloader\n", "autopart", disk+"autopart --type=btrfs --nohome\nbootloader\n", "type=btrfs")
		becomes(t, f, disk+layout+"bootloader\n", "disk-layout", disk+`reqpart
part /boot --fstype={{ filesystem }} --size=512
part swap --fstype=swap --size=1024
part / --fstype={{ filesystem }} --size=1 --grow
bootloader
`, "boot_size=512", "swap=1024")
	}

	// Where each is in a branch of a condition, they are for different machines.
	text := "{% if a %}\nrootpw --iscrypted b\n{% else %}\nrootpw --lock\n{% endif %}\n"
	becomes(t, f, text, "rootpw-locked", text)
	text = starter(t, "kickstart")
	becomes(t, f, text, "network-static", text)
}

// The disk is named in one place and found in another, and neither is any good alone.
func TestADiskIsFoundBeforeItIsUsed(t *testing.T) {
	f := format(t, "kickstart")
	text := with(t, f, "bootloader\nautopart\n%packages\n@core\n%end\n", "disk", nil)
	check.Contains(t, text, "bootloader\n%include /tmp/netboot-disk.ks\nautopart\n")
	check.Contains(t, text, "%pre --erroronfail\n{% include \"find-disk\" %}\n")
	becomes(t, f, text, "disk", text)

	// What says by hand which disk it is goes.
	text = with(t, f, "ignoredisk --only-use=sda\nclearpart --all\nautopart\n", "disk", nil)
	check.Contains(t, text, "%include /tmp/netboot-disk.ks\nautopart\n\n%pre")
}

func TestWhatIsThereTwiceIsThereOnce(t *testing.T) {
	f := format(t, "kickstart")
	becomes(t, f, "selinux --permissive\ntext\nselinux --disabled\n", "selinux", "selinux --enforcing\ntext\n")
	becomes(t, f, "autopart\nrootpw --lock\ntext\nrootpw x\n", "rootpw", "autopart\ntext\nrootpw --iscrypted {{ root_password_crypted | default(\"*\", true) }}\n")
	becomes(t, f, "selinux --permissive\n\nselinux --disabled\n\ntext\n", "selinux", "selinux --enforcing\n\ntext\n")

	// Another network card is not the same again.
	becomes(t, f, "network --device=a\nnetwork --device=b\n", "network-dhcp",
		"network --bootproto=dhcp --device=link --hostname={{ fqdn }} --activate --onboot=yes\nnetwork --device=b\n")
}

// A condition that a directive has round its line is a part of the line. Anybody else's is not.
func TestALineTakesItsOwnConditionAlong(t *testing.T) {
	f := format(t, "preseed")
	const (
		clock  = "d-i clock-setup/ntp boolean true\n"
		server = "d-i clock-setup/ntp-server string {{ ntp_server }}\n"
	)
	ours := clock + "{% if ntp_server %}\n" + server + "{% endif %}\n"
	becomes(t, f, "", "ntp", ours)
	becomes(t, f, ours, "ntp", ours)
	becomes(t, f, clock+"d-i clock-setup/ntp-server string 10.0.0.1\n", "ntp", ours)
	becomes(t, f, "{% if ntp_server %}\n"+server+"{% endif %}\ntasksel tasksel/first multiselect none\n"+clock, "ntp",
		"{% if ntp_server %}\n"+server+"{% endif %}\ntasksel tasksel/first multiselect none\n"+clock)
	theirs := "{% if a %}\n" + server + "{% endif %}\n"
	becomes(t, f, clock+theirs, "ntp", ours+theirs)
	becomes(t, f, clock+"{% if ntp_server %}\n"+server+"{% else %}\n"+server+"{% endif %}\n", "ntp",
		ours+"{% if ntp_server %}\n"+server+"{% else %}\n"+server+"{% endif %}\n")

	// With several lines in it, all of them go when nothing needs them any more.
	text := with(t, f, "", "partition-method", map[string]string{"method": "crypto"})
	check.Contains(t, text, "{% if disk_passphrase %}\nd-i partman-crypto/passphrase password {{ disk_passphrase }}\nd-i partman-crypto/passphrase-again password {{ disk_passphrase }}\n{% endif %}\n")
	becomes(t, f, text, "partition-method", text, "method=crypto")
	becomes(t, f, text, "partition-method", "d-i partman-auto/method string regular\n")
}

func TestALoopThatADirectiveWritesIsItsOwn(t *testing.T) {
	f := format(t, "kickstart")
	keys := with(t, f, "", "sshkey", nil)
	check.Contains(t, keys, "{% for key in root_authorized_keys.splitlines() %}\nsshkey --username=root '{{ key.strip() | replace(")
	check.Contains(t, keys, "}}'\n{% endfor %}\n")
	becomes(t, f, keys, "sshkey", keys)
	becomes(t, f, "sshkey --username=root \"ssh-rsa A\"\ntext\n", "sshkey", keys+"text\n")
}

func TestSeveralAnswersStayTogether(t *testing.T) {
	f := format(t, "preseed")
	static := `d-i netcfg/choose_interface select {{ primary_interface }}
d-i netcfg/disable_autoconfig boolean true
d-i netcfg/dhcp_options select Configure network manually
d-i netcfg/get_ipaddress string {{ primary.ip_address }}
d-i netcfg/get_netmask string {{ primary.netmask }}
d-i netcfg/get_gateway string {{ gateway | default("none", true) }}
d-i netcfg/get_nameservers string {{ name_servers | join(" ") }}
d-i netcfg/confirm_static boolean true
`
	dhcp := "d-i netcfg/choose_interface select auto\nd-i netcfg/use_autoconfig boolean true\n"
	becomes(t, f, "", "network-static", static)
	becomes(t, f, static, "network-dhcp", dhcp)
	becomes(t, f, dhcp, "network-static", static)

	// What they say that the file says already stays where it is, and is not said again.
	becomes(t, f, "d-i netcfg/choose_interface select eth0\n\n# By hand\nd-i netcfg/get_hostname string a\n", "network-dhcp",
		"d-i netcfg/choose_interface select auto\nd-i netcfg/use_autoconfig boolean true\n\n# By hand\nd-i netcfg/get_hostname string a\n")
	user := `d-i passwd/make-user boolean true
d-i passwd/user-fullname string Operations
d-i passwd/username string ops
d-i passwd/user-password-crypted password {{ user_password_crypted | default("*", true) }}
d-i passwd/user-default-groups string`
	becomes(t, f, "d-i passwd/make-user boolean false\n", "user", user+" sudo\n")
	becomes(t, f, user+" sudo\n", "user", user+"\n", "sudo=false")
	becomes(t, f, "d-i time/zone string A\ntext\nd-i time/zone string B\n", "timezone", "d-i clock-setup/utc boolean true\nd-i time/zone string C\ntext\n", "zone=C")
}

// Debian's own example says which of its recipes to take.
func TestARecipeOfDebianIsOneToo(t *testing.T) {
	f := format(t, "preseed")
	text := "d-i partman-auto/method string regular\nd-i partman-auto/choose_recipe select atomic\n"
	check.Equal(t, "the recipe", read(t, f, text).Lines["recipe"], []int{2})
	once := with(t, f, text, "recipe", nil)
	check.Lacks(t, once, "choose_recipe")
	check.Contains(t, once, "d-i partman-auto/method string regular\nd-i partman-efi/non_efi_system boolean true\nd-i partman-auto/expert_recipe string")
}

func TestALineThatEndsInATagDoesNotTakeTheNext(t *testing.T) {
	f := format(t, "preseed")
	packages := "d-i pkgsel/include string openssh-server sudo python3 ca-certificates{% if packages %} {{ packages }}{% endif %}{% if ntp_server %} systemd-timesyncd{% endif %}\n"
	upgrade := "d-i pkgsel/upgrade select safe-upgrade\n"
	becomes(t, f, upgrade, "packages", packages+"\n"+upgrade)
	becomes(t, f, "d-i pkgsel/include string a\n"+upgrade, "packages", packages+"\n"+upgrade)
	becomes(t, f, "d-i pkgsel/include string a\n\n"+upgrade, "packages", packages+"\n"+upgrade)
	becomes(t, f, packages, "upgrade", packages+"\n"+upgrade)
}

func TestWindowsLineEndsStay(t *testing.T) {
	f := format(t, "kickstart")
	becomes(t, f, "text\r\nlang C\r\n", "keyboard", "text\r\nlang C\r\nkeyboard --xlayouts=gb\r\n", "layout=gb")
	becomes(t, f, "lang C\r\nkeyboard de", "keyboard", "lang C\r\nkeyboard --xlayouts=gb", "layout=gb")
	becomes(t, f, "text\r\nlang C", "keyboard", "text\r\nlang C\r\nkeyboard --xlayouts=gb", "layout=gb")
}

// ---- XML ----------------------------------------------------------------------------------

const windows = `<?xml version="1.0" encoding="utf-8"?>
{% set processor = "amd64" %}
<unattend xmlns="urn:schemas-microsoft-com:unattend">
  <settings pass="specialize">
    <component name="Microsoft-Windows-Shell-Setup" processorArchitecture="{{ processor }}">
      <ComputerName>{{ hostname }}</ComputerName>
{% if windows_product_key %}
      <ProductKey>{{ windows_product_key | e }}</ProductKey>
{% endif %}
    </component>
  </settings>
  <settings pass="oobeSystem">
  </settings>
</unattend>
`

const owner = "      <RegisteredOwner>IT</RegisteredOwner>\n"

func TestASettingGoesIntoItsComponent(t *testing.T) {
	f := format(t, "unattend")
	becomes(t, f, windows, "owner", changed(t, windows, "{% if", owner+"{% if"))
	becomes(t, f, windows, "time-zone", changed(t, windows, "{% endif %}\n", "{% endif %}\n      <TimeZone>{{ windows_timezone | default(\"UTC\", true) | e }}</TimeZone>\n"))

	// Nothing that is listed before it is there, so it goes before what is, and its condition.
	without := changed(t, windows, "      <ComputerName>{{ hostname }}</ComputerName>\n", "")
	becomes(t, f, without, "owner", changed(t, without, "{% if", owner+"{% if"))
}

func TestWhatASettingNeedsAroundItIsMade(t *testing.T) {
	f := format(t, "unattend")
	component := `    <component name="Microsoft-Windows-ErrorReportingCore" processorArchitecture="{{ "arm64" if arch == "aarch64" else "amd64" }}" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS">
      <DisableWER>1</DisableWER>
    </component>
`
	becomes(t, f, windows, "no-error-reporting", changed(t, windows, "    </component>\n", "    </component>\n"+component))

	// A pass that is not there goes between those that are, in the order that Windows runs them.
	pass := "  <settings pass=\"specialize\">\n" + component + "  </settings>\n"
	around := "<unattend>\n  <settings pass=\"windowsPE\">\n  </settings>\n  <settings pass=\"oobeSystem\">\n  </settings>\n</unattend>"
	becomes(t, f, around, "no-error-reporting", changed(t, around, "  <settings pass=\"oobe", pass+"  <settings pass=\"oobe"))
	becomes(t, f, "<unattend>\n</unattend>", "no-error-reporting", "<unattend>\n"+pass+"</unattend>")

	// Neither goes into the condition of another.
	one := "<unattend>\n{% if a %}\n  <settings pass=\"windowsPE\">\n  </settings>\n{% endif %}\n</unattend>"
	becomes(t, f, one, "no-error-reporting", changed(t, one, "{% endif %}\n", "{% endif %}\n"+pass))
	one = "<unattend>\n{% if a %}\n  <settings pass=\"oobeSystem\">\n  </settings>\n{% endif %}\n</unattend>"
	becomes(t, f, one, "no-error-reporting", changed(t, one, "{% if a %}\n", pass+"{% if a %}\n"))
}

func TestAnElementOnOneLineIsOpened(t *testing.T) {
	f := format(t, "unattend")
	names := strings.NewReplacer("COMPONENT", "Microsoft-Windows-Shell-Setup")
	want := names.Replace("<unattend>\n  <settings pass=\"specialize\">\n    <component name=\"COMPONENT\">\n" + owner + "    </component>\n  </settings>\n</unattend>")
	for _, empty := range []string{`<component name="COMPONENT"/>`, `<component name="COMPONENT" />`, `<component name="COMPONENT"></component>`, "<component name=\"COMPONENT\">\n    </component>"} {
		becomes(t, f, names.Replace("<unattend>\n  <settings pass=\"specialize\">\n    "+empty+"\n  </settings>\n</unattend>"), "owner", want)
	}
	becomes(t, f, names.Replace(`<unattend><settings pass="specialize"><component name="COMPONENT"/></settings></unattend>`), "owner",
		names.Replace("<unattend><settings pass=\"specialize\"><component name=\"COMPONENT\">\n  <RegisteredOwner>IT</RegisteredOwner>\n</component></settings></unattend>"))
}

func TestOneOfSeveralOnALineIsReplacedOrGoneBefore(t *testing.T) {
	f := format(t, "unattend")
	line := func(in string) string {
		return `<unattend><settings pass='specialize'><component name='Microsoft-Windows-Shell-Setup'>` + in + `</component></settings></unattend>`
	}
	becomes(t, f, line("<RegisteredOwner>A</RegisteredOwner><TimeZone>B</TimeZone>"), "owner",
		line("<RegisteredOwner>IT</RegisteredOwner><TimeZone>B</TimeZone>"))
	becomes(t, f, line("<TimeZone>B</TimeZone>"), "owner", line("\n  <RegisteredOwner>IT</RegisteredOwner>\n<TimeZone>B</TimeZone>"))
}

func TestAFileKeepsItsOwnIndentation(t *testing.T) {
	f := format(t, "unattend")
	for _, step := range []string{"    ", "\t", " "} {
		in := func(text string) string { return strings.ReplaceAll(text, "  ", step) }
		text := in("<unattend>\n  <settings pass=\"specialize\">\n    <component name=\"Microsoft-Windows-Shell-Setup\">\n    </component>\n  </settings>\n  <settings pass=\"oobeSystem\">\n    <component name=\"Microsoft-Windows-Shell-Setup\">\n    </component>\n  </settings>\n</unattend>\n")
		becomes(t, f, text, "admin-password", in("<unattend>\n  <settings pass=\"specialize\">\n    <component name=\"Microsoft-Windows-Shell-Setup\">\n    </component>\n  </settings>\n  <settings pass=\"oobeSystem\">\n    <component name=\"Microsoft-Windows-Shell-Setup\">\n      <UserAccounts>\n{% if windows_admin_password %}\n        <AdministratorPassword>\n          <Value>{{ windows_admin_password | e }}</Value>\n          <PlainText>true</PlainText>\n        </AdministratorPassword>\n{% endif %}\n      </UserAccounts>\n    </component>\n  </settings>\n</unattend>\n"))
	}
}

func TestASettingInTheWrongPassIsMoved(t *testing.T) {
	f := format(t, "unattend")
	name := "      <ComputerName>old</ComputerName>\n"
	without := changed(t, windows, "      <ComputerName>{{ hostname }}</ComputerName>\n", "")
	shell := "    <component name=\"Microsoft-Windows-Shell-Setup\">\n"
	there := changed(t, without, "oobeSystem\">\n", "oobeSystem\">\n"+shell+name+"    </component>\n")
	left := changed(t, without, "oobeSystem\">\n", "oobeSystem\">\n"+shell+"    </component>\n")
	becomes(t, f, there, "computer-name", changed(t, left, "{% if", "      <ComputerName>{{ hostname.split(\".\")[0][:15] | e }}</ComputerName>\n{% if"))

	// A time zone is read there as well, so it is where it may be.
	zone := changed(t, there, "ComputerName>old</ComputerName", "TimeZone>UTC</TimeZone")
	becomes(t, f, zone, "time-zone", changed(t, zone, ">UTC<", ">{{ windows_timezone | default(\"UTC\", true) | e }}<"))
}

func TestCommandsOfWindowsAreNumbered(t *testing.T) {
	f := format(t, "unattend")
	text := with(t, f, with(t, f, "", "winrm", nil), "setup-command", nil)
	check.Contains(t, text, "<Order>1</Order>\n          <Path>powershell")
	check.Contains(t, text, "<Order>2</Order>\n          <Path>cmd")

	// One that is replaced keeps its number, and one that is added has one of its own.
	becomes(t, f, text, "winrm", text)
	text = changed(t, text, "<Order>2</Order>", "<Order> 17 </Order>")
	check.Contains(t, with(t, f, text, "power-plan", nil), "<Order>18</Order>\n          <Path>powercfg")
}

func TestASettingThatIsEmptyGoesOut(t *testing.T) {
	f := format(t, "unattend")
	both := changed(t, windows, "{% if", owner+"      <RegisteredOrganization>Example</RegisteredOrganization>\n{% if")
	becomes(t, f, windows, "owner", both, "organisation=Example")
	becomes(t, f, both, "owner", changed(t, both, "      <RegisteredOrganization>Example</RegisteredOrganization>\n", ""))
}

func TestWhatIsNotAnElementIsNotTakenForOne(t *testing.T) {
	f := format(t, "autoyast")
	text := `<profile>
  <!-- <timezone> goes here -->
  <scripts>
    <init-scripts config:type="list">
      <script>
        <source><![CDATA[
echo "<timezone></scripts>" > /tmp/x
]]></source>
      </script>
    </init-scripts>
  </scripts>
</profile>
`
	check.Equal(t, "what is in it", read(t, f, text).Lines, map[string][]int{})
	becomes(t, f, text, "language", changed(t, text, "  </scripts>\n</profile>", "  </scripts>\n  <language>\n    <language>de_DE</language>\n  </language>\n</profile>"), "language=de_DE")

	// What a script says stays as it is written, wherever its element is.
	becomes(t, f, "<profile>\n</profile>\n", "post-script", `<profile>
  <scripts>
    <post-scripts config:type="list">
      <script>
        <filename>netboot-post.sh</filename>
        <interpreter>shell</interpreter>
        <source><![CDATA[
systemctl enable fstrim.timer
]]></source>
      </script>
    </post-scripts>
  </scripts>
</profile>
`)
}

// YaST takes the first disk there is when it is not told of one. So a file that has found none
// names one that there cannot be, and its scripts stand at its end, whatever put them there.
func TestAProfileFindsItsDisk(t *testing.T) {
	f := format(t, "autoyast")
	text := with(t, f, check.Must[string](t)(f.Start(nil)), "post-script", nil)
	check.Contains(t, text, "<device>@@DISK@@</device>")
	check.Contains(t, text, `</firewall>
  <scripts>
    <pre-scripts config:type="list">
      <script>
        <filename>netboot-disk.sh</filename>
        <source><![CDATA[
{% include "find-disk" %}
{% include "wipe-disk" %}
sed "s|@@DISK@@|$DISK|" /tmp/profile/autoinst.xml > /tmp/profile/modified.xml
]]></source>
      </script>
    </pre-scripts>
`)
	becomes(t, f, text, "partitioning", text)
	becomes(t, f, text, "finish", text)
}

// YaST has a mind of its own about this when a profile says nothing.
func TestAProfileSaysWhetherTheKernelIsToWriteDumps(t *testing.T) {
	f := format(t, "autoyast")
	text := check.Must[string](t)(f.Start(nil))
	const off, on = `<add_crash_kernel config:type="boolean">false</`, `<add_crash_kernel config:type="boolean">true</`
	check.Contains(t, text, "</services-manager>\n  <kdump>\n    "+off+"add_crash_kernel>\n    <crash_kernel>1G-64G:384M,64G-:512M</crash_kernel>\n  </kdump>\n  <firewall>\n")
	becomes(t, f, text, "kdump", changed(t, text, off, on), "dumps=true")
}

func TestAProfileInstallsTheFirewallThatItSetsUp(t *testing.T) {
	f := format(t, "autoyast")
	becomes(t, f, check.Must[string](t)(f.Start(nil)), "firewall", check.Must[string](t)(f.Start(nil)))
	const named = "      <package>firewalld</package>\n"
	without := with(t, f, "", "software", map[string]string{"packages": "openssh"})
	check.Lacks(t, without, named)
	becomes(t, f, without, "firewall", with(t, f, changed(t, without, "    </packages>\n", named+"    </packages>\n"), "firewall", nil))
	alone := with(t, f, "", "firewall", nil)
	check.Contains(t, alone, "  <software>\n    <packages config:type=\"list\">\n"+named+"    </packages>\n  </software>\n")
	becomes(t, f, alone, "firewall", alone)
}

func TestARemarkStaysWithWhatItIsAbout(t *testing.T) {
	f := format(t, "unattend")
	text := changed(t, windows, "{{ processor }}\">", "{{ processor }}\"> <!-- the shell -->")
	text = changed(t, text, "      <ComputerName>{{ hostname }}</ComputerName>\n{% if", "      <!-- As bought -->\n{% if")
	becomes(t, f, text, "computer-name", changed(t, text, "      <!-- As", "      <ComputerName>{{ hostname.split(\".\")[0][:15] | e }}</ComputerName>\n      <!-- As"))
	becomes(t, f, changed(t, text, "</ProductKey>\n{% endif %}", "</ProductKey>\n{% endif %} <!-- or none -->"), "time-zone",
		changed(t, text, "</ProductKey>\n{% endif %}\n", "</ProductKey>\n{% endif %} <!-- or none -->\n      <TimeZone>{{ windows_timezone | default(\"UTC\", true) | e }}</TimeZone>\n"))
}

// ---- YAML ---------------------------------------------------------------------------------

const ubuntu = `#cloud-config
autoinstall:
  version: 1
  # Before anything else
  early-commands:
    - |
      sh -c 'echo
      storage: not a key, but text
      '
  ssh:
    install-server: true
    allow-pw: false
{% if packages %}
  packages:
    - curl
{% endif %}
`

func TestAKeyGoesInWhereTheListHasIt(t *testing.T) {
	f := format(t, "cloud-init")
	becomes(t, f, ubuntu, "shutdown", changed(t, ubuntu, "  version: 1\n", "  version: 1\n  shutdown: reboot\n"))
	becomes(t, f, ubuntu, "report-failure", ubuntu+"  error-commands:\n    - curl -fsS -X POST \"{{ report_failed_url }}\" || true\n")
	becomes(t, f, ubuntu, "updates", ubuntu+"  updates: security\n", "which=security")
	becomes(t, f, "", "version", "#cloud-config\nautoinstall:\n  version: 1\n")
	becomes(t, f, "#cloud-config\nautoinstall:\n", "version", "#cloud-config\nautoinstall:\n  version: 1\n")
	becomes(t, f, "autoinstall: # Ubuntu\n    locale: C", "version", "autoinstall: # Ubuntu\n    version: 1\n    locale: C")
}

func TestAKeyIsReplacedWithAllThatItHolds(t *testing.T) {
	f := format(t, "cloud-init")
	becomes(t, f, ubuntu, "ssh", changed(t, ubuntu, "allow-pw: false", "allow-pw: true"), "passwords=true")
	packages := "  packages:\n    - curl\n{% if packages %}\n{% for package in packages.split(\" \") %}\n{% if package %}\n    - {{ package }}\n{% endif %}\n{% endfor %}\n{% endif %}\n"
	becomes(t, f, "autoinstall:\n  packages:\n{% for name in names %}\n    - {{ name }}\n{% endfor %}\n  # Last\n  version: 1\n", "packages", "autoinstall:\n"+packages+"  # Last\n  version: 1\n")
	becomes(t, f, "autoinstall:\n  packages:\n  - a\n  - b\n  version: 1\n", "packages", "autoinstall:\n"+packages+"  version: 1\n")
	becomes(t, f, "autoinstall:\n  network:\n    version: 1\n", "network-dhcp", "autoinstall:\n  network:\n    version: 2\n    ethernets:\n      wired:\n        match:\n          name: \"e*\"\n        dhcp4: true\n")
}

func TestTextInAFileOfKeysIsNotKeys(t *testing.T) {
	f := format(t, "cloud-init")
	check.Equal(t, "what is in it", read(t, f, ubuntu).Lines, map[string][]int{"version": {3}, "ssh": {10}, "packages": {14}})
	becomes(t, f, ubuntu, "proxy", changed(t, ubuntu, "  version: 1\n", "  version: 1\n  proxy: http://10.0.0.1:3128\n"), "proxy=http://10.0.0.1:3128")
}

func TestAKeyWithAValueHasNoRoomForMore(t *testing.T) {
	f := format(t, "cloud-init")
	for _, text := range []string{"autoinstall: {}\n", "autoinstall: {version: 1}\n", "autoinstall: |\n  version: 1\n"} {
		_, err := f.Place(text, "version", nil)
		check.Code(t, err, apierr.CodeConflict)
		check.Fails(t, err, "no room under autoinstall")
	}
	all, _ := load(t)
	json := check.Must[*directives.Format](t)(all.Format("ignition"))
	_, err := json.Place(`{"storage": []}`, "hostname", nil)
	check.Fails(t, err, "no room under storage")
	_, err = json.Place("nothing", "hostname", nil)
	check.Fails(t, err, "has to begin with a {")
}

func TestACommandIsAddedToItsList(t *testing.T) {
	f := format(t, "cloud-init")
	one := "autoinstall:\n  late-commands:\n    - |\n      true\n"
	two := one + "    - |\n      curtin in-target -- apt-get install --yes {{ packages }}\n"
	edit := check.Must[directives.Edit](t)(f.Place(one, "late-command", map[string]string{"command": "true"}))
	check.Equal(t, "where a second one goes", edit, directives.Edit{Line: 5, Found: 5, Lines: []string{"    - |", "      true"}})
	becomes(t, f, one, "late-command", two, "command=curtin in-target -- apt-get install --yes {{ packages }}")

	// It is known by what it says, wherever in the list it is.
	text := starter(t, "cloud-init")
	becomes(t, f, text, "finish", text)
}

// ---- JSON ---------------------------------------------------------------------------------

func TestAMemberGoesInWithItsCommas(t *testing.T) {
	f := format(t, "ignition")
	arguments := "  \"kernelArguments\": {\n    \"shouldExist\": [\"quiet\"]\n  }"
	put := func(text, want string) { t.Helper(); becomes(t, f, text, "kernel-arguments", want, "arguments=quiet") }
	put("", "{\n"+arguments+"\n}\n")
	put("{}", "{\n"+arguments+"\n}")
	put("{# For core #}\n{\n}\n", "{# For core #}\n{\n"+arguments+"\n}\n")
	put("{\n  \"a\": {{ count }}\n}", "{\n  \"a\": {{ count }},\n"+arguments+"\n}")
	put("{\n  \"systemd\": {\"units\": [{\"name\": \"netboot-report.service\"}]}\n}\n",
		"{\n"+arguments+",\n  \"systemd\": {\"units\": [{\"name\": \"netboot-report.service\"}]}\n}\n")
	put("{\n  \"ignition\": {\"version\": \"3.4.0\"},\n  \"systemd\": {\"units\": [{\"name\": \"netboot-report.service\"}]}\n}\n",
		"{\n  \"ignition\": {\"version\": \"3.4.0\"},\n"+arguments+",\n  \"systemd\": {\"units\": [{\"name\": \"netboot-report.service\"}]}\n}\n")
	put("{\n  \"kernelArguments\": {},\n  \"systemd\": {}\n}", "{\n"+arguments+",\n  \"systemd\": {}\n}")
}

func TestAListIsMadeOrOpened(t *testing.T) {
	f := format(t, "ignition")
	link := "{\n        \"path\": \"/etc/localtime\",\n        \"target\": \"../usr/share/zoneinfo/{{ timezone | default(\"UTC\", true) }}\",\n        \"overwrite\": true\n      }"
	want := "{\n  \"storage\": {\n    \"links\": [\n      " + link + "\n    ]\n  }\n}\n"
	becomes(t, f, "", "timezone", want)
	becomes(t, f, "{\n  \"storage\": {\n    \"links\": []\n  }\n}\n", "timezone", want)
	becomes(t, f, "{\n  \"storage\": {\n    \"links\": [\n      {\"path\": \"/a\"}\n    ]\n  }\n}\n", "timezone",
		changed(t, want, link, "{\"path\": \"/a\"},\n      "+link))
}
