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

package variables_test

import (
	"crypto/ed25519"
	"maps"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport/check"
)

func clean(values map[string]string) (map[string]string, error) {
	wrong := apierr.Fields{}
	return variables.Clean(wrong, "variables", values), wrong.Err()
}

// publicKey is an SSH key as it is in a file that ends in .pub.
func publicKey(t *testing.T, comment string) string {
	t.Helper()
	public, _, err := ed25519.GenerateKey(nil)
	check.OK(t, err)
	key := check.Must[ssh.PublicKey](t)(ssh.NewPublicKey(public))
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))) + " " + comment
}

func TestWhoeverIsNearerToTheMachineHasTheLastWord(t *testing.T) {
	t.Parallel()
	got := variables.Merge(
		variables.Level{From: variables.FromServer, Values: map[string]string{"timezone": "UTC", "packages": "curl", "locale": "de_DE.UTF-8"}},
		variables.Level{From: variables.FromBootEntry, Values: nil},
		variables.Level{From: variables.FromGroup, Values: map[string]string{"packages": "nginx", "timezone": "Europe/Berlin"}},
		variables.Level{From: variables.FromMachine, Values: map[string]string{"packages": ""}},
	)
	check.Equal(t, "all of them", got, map[string]variables.Value{
		"locale":   {Value: "de_DE.UTF-8", From: variables.FromServer},
		"timezone": {Value: "Europe/Berlin", From: variables.FromGroup},
		"packages": {Value: "", From: variables.FromMachine}, // which wants none
	})
}

func TestWhereToLookForADiskIsMoreThanWhichOneItWas(t *testing.T) {
	t.Parallel()
	type values = map[string]string
	for said, want := range map[string]struct {
		levels []values
		disk   string
	}{
		"by nobody":                 {[]values{{}, {}}, "none"},
		"which one":                 {[]values{{"disk": "/dev/sda"}, {}}, "/dev/sda"},
		"which, and then where":     {[]values{{"disk": "/dev/sda"}, {"disk_type": "nvme"}}, "none"},
		"which, and then anywhere":  {[]values{{"disk": "/dev/sda"}, {"disk_type": "auto"}}, "none"},
		"where, and then which one": {[]values{{"disk_type": "nvme"}, {"disk": "/dev/sda"}}, "/dev/sda"},
		"both by one":               {[]values{{"disk": "/dev/sda"}, {"disk_type": "nvme", "disk": "/dev/sdb"}}, "/dev/sdb"},
		"which one, and further on": {[]values{{"disk_type": "nvme"}, {"disk": "/dev/sda"}, {"locale": "de_DE.UTF-8"}}, "/dev/sda"},
	} {
		for _, name := range []string{"disk", "windows_disk"} {
			var levels []variables.Level
			for _, level := range want.levels {
				told := maps.Clone(level)
				if disk, names := told["disk"]; names {
					delete(told, "disk")
					told[name] = disk
				}
				levels = append(levels, variables.Level{From: variables.FromGroup, Values: told})
			}
			disk, named := variables.Merge(levels...)[name]
			if !named {
				disk.Value = "none"
			}
			check.Equal(t, name+", said "+said, disk.Value, want.disk)
		}
	}
}

func TestVariablesAreKeptAsTheyWereMeant(t *testing.T) {
	t.Parallel()
	one, two := publicKey(t, "alice@laptop"), publicKey(t, "ben@workstation")
	for name, each := range map[string]struct{ typed, kept string }{
		"packages":              {" htop,curl, \n@^minimal-environment\tpython3.12-devel  g++ ", "htop curl @^minimal-environment python3.12-devel g++"},
		"motd":                  {"One\r\nTwo\n\tThree\n", "One\nTwo\n\tThree"},
		"proxy":                 {"", ""},
		"disk":                  {"sdb", "/dev/sdb"},
		"disk_passphrase":       {`correct horse\battery "staple"`, `correct horse\battery "staple"`},
		"disk_type":             {"NVMe", "nvme"},
		"filesystem":            {"Ext4", "ext4"},
		"firmware":              {"BIOS", "bios"},
		"locale":                {"ca_ES.UTF-8@valencia", "ca_ES.UTF-8@valencia"},
		"ntp_server":            {"2001:db8::53", "2001:db8::53"},
		"root_authorized_keys":  {"\n " + one + "\r\n\n" + two + " \n", one + "\n" + two},
		"root_password_crypted": {"$6$rounds=5000$salt$ha/sh.", "$6$rounds=5000$salt$ha/sh."},
		"timezone":              {"America/Argentina/Buenos_Aires", "America/Argentina/Buenos_Aires"},
		"ubuntu_pro_token":      {"C123456789ABCDEFGHJKLMNP", "C123456789ABCDEFGHJKLMNP"},
		"user_password_crypted": {"$y$j9T$salt$hash", "$y$j9T$salt$hash"},
		"windows_disk":          {"0", "0"},
		"windows_product_key":   {"vk7jg-npHTM-c97jm-9mpgt-3v66t", "VK7JG-NPHTM-C97JM-9MPGT-3V66T"},
		"windows_timezone":      {"Eastern Standard Time (Mexico)", "Eastern Standard Time (Mexico)"},
		strings.Repeat("a", 64): {"1", "1"},
	} {
		got, err := clean(map[string]string{name: each.typed})
		check.OK(t, err)
		check.Equal(t, name, got, map[string]string{name: each.kept})
	}
	for _, disk := range []string{"/dev/disk/by-id/nvme-SAMSUNG_MZQL2960HCJR-00A07_S64FNE0R", "/dev/disk/by-path/pci-0000:00:1f.2-ata-1", "/dev/mapper/a+b"} {
		check.Equal(t, disk, check.Must[map[string]string](t)(clean(map[string]string{"disk": disk})), map[string]string{"disk": disk})
	}
}

func TestWhatWouldCostAnInstallIsSaidWhenItIsSaved(t *testing.T) {
	t.Parallel()
	key := publicKey(t, "alice@laptop")
	for _, each := range []struct{ name, value, why string }{
		{"", "x", "Each of them needs a name."},
		{"root password", "x", "“root password” can’t be the name of a variable."},
		{"2nd_disk", "x", "a letter first"},
		{"größe", "x", "can’t be the name"},
		{strings.Repeat("a", 65), "x", "64 characters at most"},
		{"hostname", "x", "hostname is what Netboot tells each machine by itself."},
		{"range", "x", "range means something else in an answer file."},
		{"packages", "a\x00b", "packages has a character in it that cannot be seen."},
		{"packages", "htop; reboot", "packages is the names of packages, with blanks between them"},
		{"packages", "curl \"wget\"", "is the names of packages"},
		{"packages", "a\xffb", "cannot be seen"},
		{"disk", "/dev/sda /dev/sdb", "disk is the name of a disk"},
		{"disk", "/sda", "/dev/sda"},
		{"disk", "sda; reboot", "is the name of a disk"},
		{"disk_passphrase", "one\ntwo", "disk_passphrase is a passphrase on one line"},
		{"disk_passphrase", `one\`, "does not end with a backslash"},
		{"disk_type", "ssd", "disk_type is auto, nvme, scsi, virtio, xen or emmc."},
		{"filesystem", "ext 4", "filesystem is the name of a filesystem, such as xfs, ext4 or btrfs."},
		{"firmware", "legacy", "firmware is uefi or bios."},
		{"locale", "German", "locale is a language and a country, such as en_US.UTF-8."},
		{"ntp_server", "ntp1.example.com ntp2.example.com", "ntp_server is the name or the address of one time server"},
		{"root_password_crypted", "correct horse battery", "is the hash of a password, and not the password."},
		{"root_password_crypted", "$6$salt$hash:0", "openssl passwd -6"},
		{"user_password_crypted", "correct horse battery", "user_password_crypted is the hash of a password, and not the password."},
		{"root_authorized_keys", "alice@laptop", "is public SSH keys, one to a line"},
		{"root_authorized_keys", key + "\n" + key[:60], "is public SSH keys, one to a line"},
		{"root_authorized_keys", "-----BEGIN OPENSSH PRIVATE KEY-----\nb3Blb…", "has a private key in it"},
		{"timezone", "New York", "timezone is the name of a time zone, such as Europe/Berlin."},
		{"ubuntu_pro_token", "C0123456789ABCDEFGHJKLMN", "is the token of a subscription to Ubuntu Pro"},
		{"ubuntu_pro_token", "C1234", "begins with a C and has 24 to 30 letters and digits"},
		{"windows_disk", "/dev/sda", "is a disk by its number"},
		{"windows_product_key", "VK7JG-NPHTM", "is five times five letters and digits"},
		{"windows_timezone", "Europe/Berlin", "is the name that Windows has for a time zone"},
	} {
		_, err := clean(map[string]string{each.name: each.value})
		check.Field(t, err, "variables", each.why)
	}

	_, err := clean(map[string]string{"zone": "a\x00", "firmware": "legacy", "timezone": "New York"})
	check.Field(t, err, "variables", "firmware is") // the first of them by its name
}

func TestAPrivateKeyIsNeitherKeptNorRepeated(t *testing.T) {
	t.Parallel()
	got, err := clean(map[string]string{"root_authorized_keys": "-----BEGIN RSA PRIVATE KEY-----\nMIIEow…"})
	check.Equal(t, "what is kept", got["root_authorized_keys"], "")
	check.Lacks(t, err.Error(), "MIIEow")
}

func TestWhatIsSecretIsToldByItsName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"root_password": true, "root_password_crypted": true, "WindowsAdminPassword": true, "vnc_passwd": true, "luks_passphrase": true,
		"client_secret": true, "ubuntu_pro_token": true, "domain_credentials": true, "wifi_psk": true,
		"windows_product_key": true, "LICENSE_KEY": true, "key": true,
		"root_authorized_keys": false, "keymap": false, "monkey": false, "timezone": false, "disk": false, "packages": false,
	} {
		check.Equal(t, name, variables.Secret(name), want)
	}
}

func TestWhoeverMayNotReadASecretIsToldThatItIsThere(t *testing.T) {
	t.Parallel()
	all := map[string]string{
		"timezone": "UTC", "windows_product_key": "VK7JG-NPHTM-C97JM-9MPGT-3V66T", "root_password_crypted": "$6$salt$hash",
		"root_authorized_keys": "ssh-ed25519 AAAA alice@laptop", "ubuntu_pro_token": "",
	}
	shown, hidden := variables.Shown(all, false)
	check.Equal(t, "what they read", shown, map[string]string{"timezone": "UTC", "root_authorized_keys": "ssh-ed25519 AAAA alice@laptop"})
	check.Equal(t, "what else there is", hidden, []string{"root_password_crypted", "ubuntu_pro_token", "windows_product_key"})

	shown, hidden = variables.Shown(all, true)
	check.Equal(t, "what others read", shown, all)
	check.Equal(t, "what is kept from them", hidden, []string{})

	for _, secrets := range []bool{false, true} {
		shown, hidden = variables.Shown(nil, secrets)
		check.Equal(t, "of none", shown, map[string]string{})
		check.Equal(t, "hidden of none", hidden, []string{})
	}
}

func TestThereIsRoomForSoMuch(t *testing.T) {
	t.Parallel()
	const around = len(`{"a":""}`)
	check.Must[map[string]string](t)(clean(map[string]string{"a": strings.Repeat("x", 1<<16-1-around)}))
	_, err := clean(map[string]string{"a": strings.Repeat("x", 1<<16-around)})
	check.Field(t, err, "variables", "There is room for 64 KB.")
}

func TestOptionsForAKernelAreOneLine(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{
		"": "", " quiet  splash ": "quiet splash", "console=tty0 \\\n  console=ttyS0,115200\u00a0quiet": "console=tty0 console=ttyS0,115200 quiet",
		"url={{ autoinstall_url }}": "url={{ autoinstall_url }}", strings.Repeat("ü", 2048): strings.Repeat("ü", 2048),
	} {
		wrong := apierr.Fields{}
		check.Equal(t, typed, variables.Cmdline(wrong, "cmdline", typed), want)
		check.OK(t, wrong.Err())
	}
	for typed, why := range map[string]string{strings.Repeat("a", 2049): "2048 characters", "a\x00b": "cannot be seen", "a\xffb": "cannot be seen"} {
		wrong := apierr.Fields{}
		variables.Cmdline(wrong, "cmdline", typed)
		check.Field(t, wrong.Err(), "cmdline", why)
	}
	check.Equal(t, "together", variables.JoinCmdline("quiet", "", "console=ttyS0,115200", ""), "quiet console=ttyS0,115200")
	check.Equal(t, "of nothing", variables.JoinCmdline("", ""), "")
}

func TestTheTypesOfDisksCanBeListed(t *testing.T) {
	t.Parallel()
	for _, kind := range variables.DiskTypes {
		check.Must[map[string]string](t)(clean(map[string]string{"disk_type": kind}))
	}
	check.True(t, "the names Netboot fills in are in order", slices.IsSorted(variables.Filled))
}
