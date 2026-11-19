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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

// block is something that the kernel lists in /sys/block.
type block struct {
	name                     string
	gigabytes                int
	removable, readOnly, usb bool
}

func disks(names ...string) []block {
	var all []block
	for _, name := range names {
		all = append(all, block{name: name, gigabytes: 500})
	}
	return all
}

// sysBlock is a folder like /sys/block, with these in it, each a link into its bus.
func sysBlock(t *testing.T, has []block) string {
	t.Helper()
	root := t.TempDir()
	check.OK(t, os.Mkdir(filepath.Join(root, "block"), 0o750))
	flag := map[bool]string{true: "1", false: "0"}
	for _, b := range has {
		bus := "0000:00:01.0"
		if b.usb {
			bus = "0000:00:14.0/usb1/1-1"
		}
		folder := filepath.Join(root, "devices", bus, b.name)
		check.OK(t, os.MkdirAll(folder, 0o750))
		for name, says := range map[string]string{
			"size": fmt.Sprint(b.gigabytes * 1 << 21), "removable": flag[b.removable], "ro": flag[b.readOnly],
		} {
			check.OK(t, os.WriteFile(filepath.Join(folder, name), []byte(says+"\n"), 0o600))
		}
		check.OK(t, os.Symlink(folder, filepath.Join(root, "block", b.name)))
	}
	return filepath.Join(root, "block")
}

// run runs a script in which some commands are ours: each writes down how it was called, and
// does nothing. It returns what the script said, what was called, and whether it went through.
func run(t *testing.T, script string, ours ...string) (said, called string, through bool) {
	t.Helper()
	folder := t.TempDir()
	calls := filepath.Join(folder, "calls")
	for _, name := range ours {
		// Not with echo, which makes a line break of a \n in some shells and not in others.
		stub := fmt.Sprintf("#!/bin/sh\nset -- %s \"$@\"\nprintf '%%s\\n' \"$*\" >> '%s'\n", name, calls)
		check.OK(t, os.WriteFile(filepath.Join(folder, name), []byte(stub), 0o700))
	}
	cmd := exec.CommandContext(t.Context(), "sh", "-c", script)
	cmd.Env = append(os.Environ(), "PATH="+folder+string(os.PathListSeparator)+os.Getenv("PATH"), "DISK=")
	out, err := cmd.CombinedOutput()
	text, _ := os.ReadFile(calls)
	return string(out), string(text), err == nil
}

// looks runs what finds the disk, on a machine with these. It is tried as it is written, and
// on one line, which is how a preseed has it: both have to come to the same.
func (l *lab) looks(has []block, variables told) (found, reported string) {
	l.Helper()
	at := sysBlock(l.T, has)
	for i, body := range []string{`{% include "find-disk" %}`, `{% filter oneline %}{% include "find-disk" %}{% endfilter %}`} {
		script := strings.ReplaceAll(l.filled(body, variables), "/sys/block", at)
		if i > 0 {
			l.hasNot("what is to be on one line", strings.TrimSpace(script), "\n")
		}
		said, called, through := run(l.T, script+"\necho \"onto $DISK, called $DISK_NAME\"\n", "curl", "wget")
		onto := lineWith(said, "onto /dev")
		check.Equal(l, "it goes on only when it knows which", through, onto != "")
		if i > 0 {
			check.Equal(l, "on one line it finds", onto, found)
			check.Equal(l, "on one line it reports", called, reported)
		}
		found, reported = onto, called
	}
	return found, reported
}

func TestTheOnlyDiskIsFoundOnAnyBus(t *testing.T) {
	t.Parallel()
	l := open(t)
	for of, one := range map[string]struct {
		has  []block
		want string
	}{
		"NVMe":                      {disks("nvme0n1"), "nvme0n1"},
		"SCSI, SATA or SAS":         {disks("sda"), "sda"},
		"virtio":                    {disks("vda"), "vda"},
		"Xen":                       {disks("xvda"), "xvda"},
		"eMMC, with its boot areas": {disks("mmcblk0", "mmcblk0boot0", "mmcblk0boot1", "mmcblk0rpmb"), "mmcblk0"},
		"NVMe over several paths":   {disks("nvme0n1", "nvme0c0n1", "nvme0c1n1"), "nvme0n1"},
		"one beside a USB stick":    {append(disks("nvme0n1"), block{name: "sda", gigabytes: 64, usb: true}), "nvme0n1"},
		"one beside a card reader":  {append(disks("sda"), block{name: "sdb", gigabytes: 64, removable: true}), "sda"},
		"one beside what a management card shows as a disk": {append(disks("sdb"), block{name: "sda", gigabytes: 16, readOnly: true}), "sdb"},
		"one beside a disk that is too small":               {append(disks("sdb"), block{name: "sda", gigabytes: 7}), "sdb"},
		"one beside what is no disk":                        {disks("vda", "loop0", "sr0", "dm-0", "md0", "zram0", "ram0"), "vda"},
	} {
		found, reported := l.looks(one.has, nil)
		check.Equal(t, of, found, "onto /dev/"+one.want+", called "+one.want)
		check.Equal(t, of+" reports", reported, "")
	}
}

// What comes after this wipes the disk.
func TestItStopsRatherThanGuessWhichDisk(t *testing.T) {
	t.Parallel()
	l := open(t)
	two := disks("nvme0n1", "sda")
	for of, one := range map[string]struct {
		has    []block
		said   told
		found  string
		report string
	}{
		"several": {disks("nvme0n1", "sda", "sdb"), nil, "", "This+machine+has+3+disks+it+could+install+onto:+nvme0n1+(500+GB),+sda+(500+GB),+sdb+(500+GB)." +
			"+Say+which+on+its+page,+and+install+it+again."},
		"none":                  {[]block{{name: "sda", gigabytes: 64, usb: true}}, nil, "", "No+disk+to+install+onto+was+found:+none+that+is+whole,+writable,+not+removable+and+at+least+8+GB."},
		"two, one of the kind":  {two, told{"disk_type": "nvme"}, "nvme0n1", ""},
		"two, one of the other": {two, told{"disk_type": "scsi"}, "sda", ""},
		"two, none of the kind": {two, told{"disk_type": "virtio"}, "", "No+virtio+disk+to+install+onto+was+found:+none+that+is+whole,+writable,+not+removable+and+at+least+8+GB."},
		"not the one it names":  {two, told{"disk": "/dev/nvme9n9"}, "", "There+is+no+disk+at+/dev/nvme9n9+on+this+machine."},
	} {
		found, reported := l.looks(one.has, one.said)
		if one.found != "" {
			one.found = "onto /dev/" + one.found + ", called " + one.found
		}
		check.Equal(t, of, found, one.found)
		if one.report != "" {
			one.report = "curl -fsS -X POST http://10.20.0.5:8080/install/T0KEN/failed?reason=" + one.report + "\n"
		}
		check.Equal(t, of+" reports", reported, one.report)
	}
}

// What wipes the disk may be in a file without what finds it, by somebody's hand.
func TestNothingIsWipedWithoutADisk(t *testing.T) {
	t.Parallel()
	_, called, through := run(t, open(t).filled(`{% include "wipe-disk" %}`, nil), "vgchange", "mdadm", "wipefs", "sgdisk", "dd", "blockdev")
	check.Equal(t, "what it called", called, "")
	check.True(t, "it stops", !through)
}

// Alpine starts without its drivers when their download is cut off, and then has no disk to be found.
func TestAlpineLooksForADiskOnlyWithItsDrivers(t *testing.T) {
	t.Parallel()
	_, script, _ := strings.Cut(open(t).starter("alpine-install", nil), "\nTRIES=0\n")
	script, _, found := strings.Cut(script, "\n# Decide which disk")
	check.True(t, "it gets them before it looks", found)
	const again = "rm -f /lib/modloop-*\n-q modloop start\n"
	for fails, want := range map[int]string{
		0: "-q modloop start\n-q hwdrivers restart\n",
		1: "-q modloop start\n" + again + "-q hwdrivers restart\n",
		4: "-q modloop start\n" + strings.Repeat(again, 4) + "-q hwdrivers restart\n",
		5: "-q modloop start\n" + strings.Repeat(again, 4) + "Alpine could not fetch its drivers, and the console says why.\n",
	} {
		said, _, through := run(t, fmt.Sprintf("TRIES=0\nFAILS=%d\n", fails)+`service() { echo "$*"; [ "$2" != modloop ] || { FAILS=$((FAILS - 1)); [ $FAILS -lt 0 ]; }; }
sleep() { :; }
rm() { echo "rm $*"; }
stop() { echo "$1"; exit 1; }
`+strings.ReplaceAll(script, "rc-service", "service"))
		check.Equal(t, fmt.Sprintf("after %d that failed", fails), said, want)
		check.Equal(t, "it goes on", through, fails < 5)
	}
}

// Alpine's kernel starts mdev for every device that comes or goes, side by side. By BIOS and on a disk
// of more than 2 TB, one that was late took a new partition away 85 times out of 150.
func TestNobodyTakesNewPartitionsAwayFromAlpine(t *testing.T) {
	t.Parallel()
	before, _, found := strings.Cut(open(t).starter("alpine-install", nil), "\nERASE_DISKS=")
	check.True(t, "it partitions the disk", found)
	check.True(t, "and has mdev left out by then", strings.Contains(before, "\necho > /proc/sys/kernel/hotplug\n"))
}

// Of a larger one Alpine would leave the rest alone, on a machine that was booted by BIOS.
func TestAlpineUsesAllOfADiskOverTwoTerabytes(t *testing.T) {
	t.Parallel()
	label := lineWith(open(t).starter("alpine-install", nil), "DISKLABEL")
	for gigabytes, want := range map[int]string{16: "", 2047: "", 2048: "gpt", 20000: "gpt"} {
		at := sysBlock(t, []block{{name: "sda", gigabytes: gigabytes}})
		said, _, _ := run(t, "DISK_NAME=sda\n"+strings.ReplaceAll(label, "/sys/class/block", at)+"\necho \"asks for $DISKLABEL\"\n")
		check.Equal(t, fmt.Sprintf("with %d GB", gigabytes), said, "asks for "+want+"\n")
	}
}

// A key can have options before it, and any words behind it. The commands of a preseed stand
// between quotes, and one more of those ended them: nothing that came after was run, and the
// install never said that it was done.
func TestEveryKeyArrivesAsItIs(t *testing.T) {
	t.Parallel()
	l := open(t)
	keys := strings.Join([]string{
		"ssh-ed25519 AAAAC3Nz+/= alice@example.net", "ssh-ed25519 AAAAC3Nz Alice's laptop, 100% `hers`",
		`from="10.0.0.0/8",command="/usr/bin/backup $HOME" ssh-ed25519 AAAAC3Nz backup`,
	}, "\n")
	const include = `{% include "ssh-authorized-keys" %}`
	for _, body := range []string{include, `sh -c '{% filter oneline %}` + include + `{% endfilter %}'`} {
		home := t.TempDir()
		_, _, through := run(t, strings.ReplaceAll(l.filled(body, told{"root_authorized_keys": keys}), "/root/", home+"/"))
		check.True(t, "it goes on", through)
		check.Equal(t, "the keys", string(check.Must[[]byte](t)(os.ReadFile(filepath.Join(home, ".ssh", "authorized_keys")))), keys+"\n")
	}

	// A kickstart can have them by a command of its own, which is read by the rules of a shell.
	line := lineWith(l.filled("sshkey '{{ root_authorized_keys | replace(\"'\", \"'\\\"'\\\"'\") }}'", told{"root_authorized_keys": strings.Split(keys, "\n")[1]}), "sshkey")
	_, called, _ := run(t, line, "sshkey")
	check.Equal(t, "the key", called, "sshkey "+strings.Split(keys, "\n")[1]+"\n")
}

// The hash of a password is full of dollars, and behind each the shell sees the name of a variable
// that nobody has set. What was left of it let nobody in.
func TestArchGetsThePasswordAsItIs(t *testing.T) {
	t.Parallel()
	const hash, from, to = "$6$k3yS4lt$QvJ9wPzR0s1t2u3v4w5x6y7z8", "arch-chroot /mnt /bin/bash -e <<", "\nCHROOT\n"
	text := open(t).starter("arch-install", told{"root_password_crypted": hash})
	block := from + between(t, text, from, to) + to
	out, err := exec.CommandContext(t.Context(), "/bin/bash", "-c", "arch-chroot() { cat; }\n"+block).CombinedOutput()
	check.OK(t, err)
	check.Equal(t, "what is run in the new system", lineWith(string(out), "usermod"), "usermod -p '"+hash+"' root")
}

// The live system runs the script as soon as there is a console, and goes on starting beside it.
func TestArchWaitsForTheKeysThatPackagesAreCheckedWith(t *testing.T) {
	t.Parallel()
	text := open(t).starter("arch-install", nil)
	check.Contains(t, between(t, text, "\nmount -t ", "\npacstrap "), "\ntimeout 600 systemctl start pacman-init.service\n")
}

// What a system has to say it with depends on what was installed.
func TestAnInstallThatIsDoneIsReportedWithWhatThereIs(t *testing.T) {
	t.Parallel()
	l := open(t)
	for _, body := range []string{`{% include "install-report" %}`, `{% filter oneline %}{% include "install-report" %}{% endfilter %}`} {
		script := l.filled(body, nil)
		for without, with := range map[string]string{
			"":                         "curl -fsS -X POST ",
			"curl() { return 127; }\n": "wget -q -O /dev/null ",
			"curl() { return 127; }\nwget() { return 127; }\n": "python3 -c import sys, urllib.request; urllib.request.urlopen(sys.argv[1]) ",
		} {
			_, called, through := run(t, without+script, "curl", "wget", "python3")
			check.True(t, "it goes on", through)
			check.Equal(t, "how often it is reported", strings.Count(called, "\n"), 1)
			l.has("the report", called, with+"http://10.20.0.5:8080/install/T0KEN/done?root=")
		}
	}
	_, _, through := run(t, "curl() { return 1; }\nwget() { return 1; }\npython3() { return 1; }\n"+l.filled(`{% include "install-report" %}`, nil))
	check.True(t, "one that nobody hears of stops nothing", through)
}

// Whatever is installed puts itself first in the list of UEFI, which is two files here.
func TestAMachineGoesOnAskingNetbootWhenItStarts(t *testing.T) {
	t.Parallel()
	l := open(t)
	const id, attributes = "-8be4df61-93ca-11d2-aa0d-00e098032b8c", "\x07\x00\x00\x00"
	for _, body := range []string{`{% include "network-first" %}`, `{% filter oneline %}{% include "network-first" %}{% endfilter %}`} {
		for name, c := range map[string]struct{ from, before, after string }{
			"behind what was installed":    {"\x03\x00", "\x06\x00\x00\x00\x03\x00\x01\x00", "\x03\x00\x06\x00\x00\x00\x01\x00"},
			"first already":                {"\x03\x00", "\x03\x00\x00\x00", "\x03\x00\x00\x00"},
			"nowhere":                      {"\x03\x00", "\x06\x00", "\x03\x00\x06\x00"},
			"with a number of two bytes":   {"\x0a\x20", "\x04\x00\xff\x21\x0a\x20", "\x0a\x20\x04\x00\xff\x21"},
			"of which nothing was written": {"", "\x06\x00\x03\x00", "\x06\x00\x03\x00"},
		} {
			folder := t.TempDir()
			list := filepath.Join(folder, "BootOrder"+id)
			check.OK(t, os.WriteFile(list, []byte(attributes+c.before), 0o600))
			if c.from != "" {
				check.OK(t, os.WriteFile(filepath.Join(folder, "BootCurrent"+id), []byte(attributes+c.from), 0o600))
			}
			said, called, through := run(t, strings.ReplaceAll(l.filled(body, nil), "/sys/firmware/efi/efivars", folder), "mount", "umount")
			check.True(t, "it goes on", through)
			check.Equal(t, "what it says, and what it mounts", said+called, "")
			check.Equal(t, "what it was started from, "+name, string(check.Must[[]byte](t)(os.ReadFile(list))), attributes+c.after)
		}

		empty := t.TempDir()
		_, called, through := run(t, strings.ReplaceAll(l.filled(body, nil), "/sys/firmware/efi/efivars", empty), "mount", "umount")
		check.True(t, "it goes on where the installer keeps the list to itself", through)
		check.Equal(t, "what it mounts there", called, "mount -t efivarfs efivarfs "+empty+"\numount "+empty+"\n")

		said, called, through := run(t, strings.ReplaceAll(l.filled(body, nil), "/sys/firmware/efi/efivars", filepath.Join(empty, "none")), "mount", "umount")
		check.True(t, "it goes on with a BIOS", through)
		check.Equal(t, "what it does there", said+called, "")
	}
}

// A command that is no shell would only be found while a machine installs.
func TestEveryCommandOfTheStartersIsShell(t *testing.T) {
	t.Parallel()
	l := open(t)
	for _, said := range []told{nil, {"disk": "/dev/sdb", "ntp_server": "time.example.com", "root_authorized_keys": "ssh-ed25519 AAAA one"}} {
		file := map[string]string{}
		for _, name := range linux {
			file[name] = l.starter(name, said)
		}
		after := func(line, start string) string {
			_, rest, found := strings.Cut(line, start)
			check.True(t, start+" is there", found)
			return rest
		}
		preseed, autoinstall, kickstart := file["debian-preseed"], file["ubuntu-autoinstall"], file["rhel-kickstart"]
		for of, one := range map[string]struct{ shell, script string }{
			"the preseed's early command":     {"sh", after(lineWith(preseed, "d-i partman/early_command"), " string ")},
			"the preseed's late command":      {"sh", after(lineWith(preseed, "d-i preseed/late_command"), " string in-target ")},
			"the autoinstall's early command": {"sh", lineWith(autoinstall, "@@DISK@@|$DISK")},
			"the autoinstall's late command":  {"sh", after(lineWith(autoinstall, "curtin in-target"), "curtin in-target -- ")},
			"the kickstart's %pre":            {"sh", between(t, kickstart, "%pre --erroronfail\n", "%end")},
			"the kickstart's %post":           {"sh", between(t, kickstart, "%post --erroronfail --log=/root/netboot-post.log\n", "%end")},
			"the script for openSUSE":         {"sh", file["opensuse-agama"]},
			"the script for Alpine":           {"sh", file["alpine-install"]},
			"the script for Arch":             {"bash", file["arch-install"]},
		} {
			check.True(t, of+" is there", strings.TrimSpace(one.script) != "")
			if out, err := exec.CommandContext(t.Context(), one.shell, "-n", "-c", one.script).CombinedOutput(); err != nil {
				t.Errorf("%s is no shell: %v: %s\n%s", of, err, out, one.script)
			}
		}
	}
}

// One recipe is for every machine. With UEFI it begins with an EFI system partition. With a BIOS GRUB has a megabyte in
// the place of that, which the installer only makes on a disk that is too large for the label which it takes otherwise.
func TestDebianMakesWhatItsFirmwareStartsFrom(t *testing.T) {
	t.Parallel()
	file := open(t).starter("debian-preseed", nil)
	_, recipe, _ := strings.Cut(file, "d-i partman-auto/expert_recipe string")
	recipe, _, _ = strings.Cut(recipe, "\nd-i ")
	check.Lacks(t, recipe, "biosgrub")

	folder := t.TempDir()
	answers := "#!/bin/sh\ncat << 'END'\n" + strings.ReplaceAll(recipe, "\\\n", "") + "\nEND\n"
	check.OK(t, os.WriteFile(filepath.Join(folder, "debconf-get"), []byte(answers), 0o700))
	script := `PATH="` + folder + `:$PATH" ; ` + regexp.MustCompile(`if \[ ! -d /sys/firmware/efi \]; then .*? ; fi`).FindString(file)

	said, called, through := run(t, strings.ReplaceAll(script, "/sys/firmware/efi", folder), "debconf-set")
	check.True(t, "it goes on with UEFI", through)
	check.Equal(t, "what it does there", said+called, "")

	_, called, through = run(t, strings.ReplaceAll(script, "/sys/firmware/efi", filepath.Join(folder, "none")), "debconf-set")
	check.True(t, "it goes on with a BIOS", through)
	for _, has := range []string{"debconf-set partman-auto/expert_recipe", "1 1 1 free", "method{ biosgrub }", "mountpoint{ / }"} {
		check.Contains(t, called, has)
	}
	for _, not := range []string{"538", "method{ efi }"} {
		check.Lacks(t, called, not)
	}
}
