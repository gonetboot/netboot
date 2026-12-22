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

//go:build conformance

package conformance

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/testsupport"
)

// release is an operating system that is installed here.
type release struct {
	system, version string
	name            string        // what it calls itself when it runs
	memory          int           // what its installer takes, in megabytes
	within          time.Duration // the longest that an install may take
}

var (
	debian10 = release{"debian", "10", "Debian GNU/Linux 10", 2048, 20 * time.Minute}
	debian11 = release{"debian", "11", "Debian GNU/Linux 11", 2048, 20 * time.Minute}
	debian12 = release{"debian", "12", "Debian GNU/Linux 12", 2048, 20 * time.Minute}
	debian13 = release{"debian", "13", "Debian GNU/Linux 13", 2048, 20 * time.Minute}
	ubuntu20 = release{"ubuntu", "20.04", "Ubuntu 20.04", 5120, 40 * time.Minute}
	ubuntu22 = release{"ubuntu", "22.04", "Ubuntu 22.04", 7168, 40 * time.Minute}
	ubuntu24 = release{"ubuntu", "24.04", "Ubuntu 24.04", 10240, 40 * time.Minute}
	ubuntu26 = release{"ubuntu", "26.04", "Ubuntu 26.04", 10240, 40 * time.Minute}
	rocky8   = release{"rocky", "8", "Rocky Linux 8", 4096, 30 * time.Minute}
	rocky9   = release{"rocky", "9", "Rocky Linux 9", 4096, 30 * time.Minute}
	rocky10  = release{"rocky", "10", "Rocky Linux 10", 4096, 30 * time.Minute}
	alma8    = release{"almalinux", "8", "AlmaLinux 8", 4096, 30 * time.Minute}
	alma9    = release{"almalinux", "9", "AlmaLinux 9", 4096, 30 * time.Minute}
	alma10   = release{"almalinux", "10", "AlmaLinux 10", 4096, 30 * time.Minute}
	centos7  = release{"centos", "7", "CentOS Linux 7", 4096, 30 * time.Minute}
	stream8  = release{"centos-stream", "8", "CentOS Stream 8", 4096, 30 * time.Minute}
	stream9  = release{"centos-stream", "9", "CentOS Stream 9", 4096, 30 * time.Minute}
	stream10 = release{"centos-stream", "10", "CentOS Stream 10", 4096, 30 * time.Minute}
	fedora43 = release{"fedora", "43", "Fedora Linux 43", 4096, 30 * time.Minute}
	fedora44 = release{"fedora", "44", "Fedora Linux 44", 4096, 30 * time.Minute}
	fedora45 = release{"fedora", "45", "Fedora Linux 45", 4096, 30 * time.Minute}
	leap160  = release{"opensuse", "16.0", "openSUSE Leap 16.0", 4096, 40 * time.Minute}
	leap161  = release{"opensuse", "16.1", "openSUSE Leap 16.1", 4096, 40 * time.Minute}
	leap156  = release{"leap-autoyast", "15.6", "openSUSE Leap 15.6", 4096, 40 * time.Minute}
	alpine21 = release{"alpine", "3.21", "Alpine Linux v3.21", 2048, 20 * time.Minute}
	alpine22 = release{"alpine", "3.22", "Alpine Linux v3.22", 2048, 20 * time.Minute}
	alpine23 = release{"alpine", "3.23", "Alpine Linux v3.23", 2048, 20 * time.Minute}
	alpine24 = release{"alpine", "3.24", "Alpine Linux v3.24", 2048, 20 * time.Minute}
	alpine25 = release{"alpine", "3.25", "Alpine Linux v3.25", 2048, 20 * time.Minute}
	arch     = release{"arch", "rolling", "Arch Linux", 4096, 20 * time.Minute}
	rhel8    = release{"rhel", "8", "Red Hat Enterprise Linux 8", 4096, 30 * time.Minute}
	rhel9    = release{"rhel", "9", "Red Hat Enterprise Linux 9", 4096, 30 * time.Minute}
	rhel10   = release{"rhel", "10", "Red Hat Enterprise Linux 10", 4096, 30 * time.Minute}

	server2019 = release{"windows-server", "2019", "Windows Server 2019", 6144, 2 * time.Hour}
	server2022 = release{"windows-server", "2022", "Windows Server 2022", 6144, 2 * time.Hour}
	server2025 = release{"windows-server", "2025", "Windows Server 2025", 6144, 2 * time.Hour}
	windows10  = release{"windows", "10", "Windows 10", 6144, 2 * time.Hour}
	windows11  = release{"windows", "11", "Windows 11", 6144, 2 * time.Hour}
)

func (r release) isWindows() bool { return strings.HasPrefix(r.system, "windows") }

// install is a machine, and what is to become of it.
type install struct {
	release

	arch string // of the system, where only that will do
	bios bool
	both bool // there is another like it for PCs, called the same with "-bios" behind it: see withBIOS
	// secure has Secure Boot on in its UEFI, if somebody has signed the system. One is there for
	// each release, and the others show that it can just as well be off.
	secure bool
	// always has it installed again whenever the server is another one, and not only when that sends
	// something else. There is one like this for each installer.
	always bool
	// image is how the name of an image begins that the system is taken out of, instead of being
	// fetched from who makes it. Such a machine is on a network that leads nowhere, so that it is
	// seen when anything is not in the image.
	image  string
	online bool // unless not all of it is meant to be in there
	// added has the server have the drivers of virtio, out of the image virtio-win.iso beside the
	// others. The card of such a machine is one that no Windows knows without them.
	added bool

	disks []disk            // it has one of 16 GB on SCSI when none are named
	onto  string            // how the name of what the system is on has to begin, when it matters
	with  map[string]string // variables that it has besides those that all have

	// Of a machine with several disks, found is what it says that it has when it stops because of
	// them, tell what it is told then, and chosen the disk that this means.
	found  []string
	tell   map[string]string
	chosen int
	stops  string // what it says when it cannot be installed at all

	fixed bool // it has its address for good, and not from DHCP
	two   bool // it has a second card, with addresses for good on a network that leads out as well
	again bool // it is installed once more, over what is there
	// switched is the same for one with a BIOS, which is switched to UEFI for that, and to Secure Boot.
	switched bool

	// Its answer file is the one that its system comes with, unless a new one is begun on the page
	// with some choices. That is of a format of its own where the system comes with none.
	begun  map[string]string
	format string
	placed []placed // put into its answer file, as they are on the page
	zone   string   // the time zone that it has by that, if not UTC
	asked  []question
}

// placed is a directive, and what somebody filled in.
type placed struct {
	directive string
	values    map[string]string
}

// question is something that an installed machine is asked, and what has to be in its answer.
type question struct{ about, command, want string }

// installs are all there are, by name. A release is here with a BIOS and with UEFI, which
// TestFirmwares sees to. A system is on every bus, with and without a fixed address, but not in
// every combination of them.
var installs = withBIOS(map[string]install{
	"debian-10":       {release: debian10, both: true},
	"debian-11":       {release: debian11, both: true},
	"debian-11-image": {release: debian11, image: "debian-11"},
	// Its GRUB for Arm crashes with Secure Boot on if the firmware runs nothing that is data, as
	// newer firmware does: https://bugs.debian.org/1103906. Older firmware starts it, and PCs do.
	"debian-12":        {release: debian12, arch: "aarch64"},
	"debian-12-bios":   {release: debian12, arch: "x86_64", bios: true, switched: true},
	"debian-12-image":  {release: debian12, image: "debian-12"},
	"debian-11-i386":   {release: debian11, arch: "i386", asked: for32Bits, both: true},
	"debian-12-i386":   {release: debian12, arch: "i386", asked: for32Bits, both: true},
	"debian-13":        {release: debian13, onto: "/dev/sda", both: true, always: true},
	"debian-13-fixed":  {release: debian13, fixed: true},
	"debian-13-nvme":   {release: debian13, disks: []disk{{"nvme", 16}, {"usb", 16}}, onto: "/dev/nvme0n1p", secure: true, again: true},
	"debian-13-virtio": {release: debian13, disks: []disk{{"virtio", 16}}, onto: "/dev/vda"},
	// QEMU's firmware for Arm has no driver for SATA, so what is installed there cannot be started.
	"debian-13-sata": {release: debian13, arch: "x86_64", disks: []disk{{"sata", 16}}, onto: "/dev/sda"},
	"debian-13-two-disks": {
		release: debian13, disks: []disk{{"nvme", 16}, {"scsi", 24}}, onto: "/dev/nvme0n1p",
		found: []string{"nvme0n1 (16 GB)", "sda (24 GB)"}, tell: map[string]string{"disk_type": "nvme"},
	},
	"debian-13-bios-large":      {release: debian13, arch: "x86_64", bios: true, disks: large, onto: "/dev/sda", asked: usesAllOfIt},
	"debian-13-two-cards":       {release: debian13, two: true},
	"debian-13-two-cards-fixed": {release: debian13, two: true, fixed: true},
	"debian-13-image":           {release: debian13, image: "debian-13", both: true},
	"debian-13-image-fixed":     {release: debian13, image: "debian-13", fixed: true},
	"debian-12-i386-image":      {release: debian12, arch: "i386", image: "debian-12", asked: for32Bits, both: true},
	"debian-13-new-file":        {release: debian13, begun: map[string]string{"filesystem": "ext4", "swap": "1024", "separate_boot": "false"}, asked: onExt4WithSwap},
	"debian-13-directives": {
		release: debian13, both: true, onto: "/dev/mapper/", zone: "Europe/London", fixed: true, with: map[string]string{"user_password_crypted": someHash, "packages": "tmux"},
		placed: []placed{
			{"locale", map[string]string{"locale": "en_GB.UTF-8"}},
			{"keymap", map[string]string{"keymap": "gb"}},
			{"mirror", nil},
			{"proxy", nil},
			{"apt-nonfree", nil},
			{"root-locked", nil},
			{"user", nil},
			{"timezone", map[string]string{"zone": "Europe/London"}},
			{"ntp", nil},
			{"partition-method", map[string]string{"method": "lvm"}},
			{"recipe", map[string]string{"swap": "1024"}},
			{"packages", map[string]string{"packages": "openssh-server, sudo python3 ca-certificates htop"}},
			{"upgrade", map[string]string{"upgrade": "full-upgrade"}},
			{"kernel-options", nil},
			{"late-command", nil},
		},
		asked: append([]question{
			{"language", "cat /etc/default/locale", "en_GB.UTF-8"},
			{"keyboard", "cat /etc/default/keyboard", `XKBLAYOUT="gb"`},
			{"kernel's own partition, which cannot be on LVM", "findmnt -no SOURCE /boot", "/dev/sda"},
			{"swap, which is on LVM", "swapon --show=NAME,SIZE --noheadings; ls -l /dev/mapper", "swap"},
			{"package that was typed", "dpkg-query -W -f='${Status}' htop", "install ok installed"},
			{"package of its own", "dpkg-query -W -f='${Status}' tmux", "install ok installed"},
			{"other parts of the archive", "grep -rhs '^deb\\|^Components' /etc/apt", "non-free"},
		}, accountOf("ops", "sudo")...),
	},

	"ubuntu-20.04":                 {release: ubuntu20, both: true},
	"ubuntu-22.04":                 {release: ubuntu22, arch: "aarch64"}, // see debian-12
	"ubuntu-22.04-bios":            {release: ubuntu22, arch: "x86_64", bios: true, switched: true},
	"ubuntu-24.04":                 {release: ubuntu24, secure: true, always: true},
	"ubuntu-24.04-fixed":           {release: ubuntu24, fixed: true},
	"ubuntu-24.04-nvme":            {release: ubuntu24, disks: []disk{{"nvme", 24}}, onto: "/dev/nvme0n1p"},
	"ubuntu-24.04-bios":            {release: ubuntu24, arch: "x86_64", bios: true, switched: true, disks: large, onto: "/dev/sda", asked: usesAllOfIt},
	"ubuntu-24.04-two-cards":       {release: ubuntu24, two: true},
	"ubuntu-26.04":                 {release: ubuntu26, both: true},
	"ubuntu-26.04-two-cards-fixed": {release: ubuntu26, two: true, fixed: true},
	"ubuntu-24.04-image":           {release: ubuntu24, image: "ubuntu-24.04", both: true},
	"ubuntu-24.04-image-fixed":     {release: ubuntu24, image: "ubuntu-24.04", fixed: true},
	"ubuntu-24.04-directives": {
		release: ubuntu24, zone: "Europe/London",
		placed: []placed{
			{"locale", map[string]string{"locale": "en_GB.UTF-8"}},
			{"timezone", map[string]string{"zone": "Europe/London"}},
			{"packages", map[string]string{"packages": "curl htop"}},
			{"updates", map[string]string{"which": "security"}},
			{"mirror", nil},
			{"late-command", map[string]string{"command": "curtin in-target -- touch /root/netboot-late-command"}},
		},
		asked: []question{
			{"language", "cat /etc/default/locale", "en_GB.UTF-8"},
			{"package that was asked for", "dpkg-query -W -f='${Status}' htop", "install ok installed"},
			{"mirror", "grep -rhs '^URIs' /etc/apt/sources.list.d", "ubuntu.com"},
			{"command at the end", "ls /root/netboot-late-command", "/root/netboot-late-command"},
		},
	},
	"ubuntu-24.04-account": {
		release: ubuntu24, both: true, onto: "/dev/mapper/", with: map[string]string{"packages": "tmux"},
		placed: []placed{
			{"source", map[string]string{"id": "ubuntu-server-minimal"}},
			{"kernel", map[string]string{"flavor": "hwe"}},
			{"locale", map[string]string{"locale": "en_GB.UTF-8"}},
			{"keyboard", map[string]string{"layout": "gb"}},
			{"network-dhcp", nil},
			{"proxy", nil},
			{"storage", map[string]string{"layout": "lvm"}},
			{"identity", nil},
			{"ssh", nil},
			{"packages", nil},
			{"ubuntu-pro", nil},
			{"finish", nil},
			{"report-failure", nil},
		},
		asked: append([]question{
			{"language, of which this one has none", "cat /etc/default/locale", "C.UTF-8"},
			{"keyboard", "cat /etc/default/keyboard", `XKBLAYOUT="gb"`},
			{"package of its own", "dpkg-query -W -f='${Status}' tmux", "install ok installed"},
			{"kernel, which is the newer one", "dpkg-query -W -f='${Package} ${Status}\\n' 'linux-*hwe*'", "install ok installed"},
			{"password of the account, which nobody can have", "getent shadow ubuntu", "ubuntu:*:"},
		}, question{"account", "id -nG ubuntu", "sudo"}),
	},

	// Its kernel for Arm has pages of 64 KB, and Apple's processors have none of those.
	"rocky-8":       {release: rocky8, arch: "x86_64", both: true},
	"rocky-9":       {release: rocky9, secure: true, always: true},
	"rocky-9-fixed": {release: rocky9, fixed: true},
	"rocky-9-nvme":  {release: rocky9, disks: []disk{{"nvme", 16}}, onto: "/dev/nvme0n1p", again: true},
	"rocky-9-named-disk": {
		release: rocky9, disks: []disk{{"virtio", 16}, {"scsi", 24}}, onto: "/dev/sda",
		found: []string{"sda (24 GB)", "vda (16 GB)"}, tell: map[string]string{"disk": "/dev/sda"}, chosen: 1,
	},
	"rocky-9-bios":             {release: rocky9, arch: "x86_64", bios: true, switched: true, disks: large, onto: "/dev/sda", asked: usesAllOfIt},
	"rocky-9-image":            {release: rocky9, image: "Rocky-9", both: true},
	"rocky-9-image-fixed":      {release: rocky9, image: "Rocky-9", fixed: true},
	"rocky-9-two-cards":        {release: rocky9, two: true},
	"rocky-10":                 {release: rocky10, both: true},
	"rocky-10-two-cards-fixed": {release: rocky10, two: true, fixed: true},
	"rocky-10-image":           {release: rocky10, image: "Rocky-10*-dvd"}, // which is how Red Hat's own is arranged
	"rocky-9-new-file":         {release: rocky9, begun: map[string]string{"filesystem": "ext4", "swap": "1024", "separate_boot": "false"}, asked: onExt4WithSwap},
	"rocky-9-layout": {
		release: rocky9, both: true, with: map[string]string{"packages": "tmux"},
		placed: []placed{
			{"extra-repo", nil},
			{"network-dhcp", nil},
			{"disk", nil},
			{"disk-layout", map[string]string{"boot_size": "600", "swap": "2048"}},
			{"packages", map[string]string{"packages": "openssh-server python3, curl chrony\nhtop"}},
			{"authselect", nil},
			{"post", nil},
			{"report-failure", nil},
		},
		asked: []question{
			{"swap", "cat /proc/swaps", "partition"},
			{"kernel's own partition", "df -P /boot | tail -n 1", "/dev/sda"},
			{"package that is only in the other repository", "rpm -q htop", "htop-"},
			{"package of its own", "rpm -q tmux", "tmux-"},
			{"way of making homes", "authselect current", "with-mkhomedir"},
		},
	},
	"rocky-10-directives": {
		release: rocky10, both: true, zone: "Europe/London", fixed: true, disks: []disk{{"scsi", 24}, {"virtio", 16}}, onto: "/dev/mapper/", chosen: 1,
		with: map[string]string{"user_password_crypted": someHash, "disk_type": "virtio"}, // QEMU's BIOS does not see each NVMe
		placed: []placed{
			{"url", nil},
			{"lang", map[string]string{"lang": "en_GB.UTF-8"}},
			{"keyboard", map[string]string{"layout": "gb"}},
			{"timezone", map[string]string{"zone": "Europe/London"}},
			{"network-static", nil},
			{"rootpw-locked", nil},
			{"user", nil},
			{"sshkey", nil},
			{"selinux", map[string]string{"mode": "permissive"}},
			{"firewall", map[string]string{"services": "ssh http, https"}},
			{"services", map[string]string{"enabled": "sshd, chronyd"}},
			{"firstboot", nil},
			{"disk", nil},
			{"autopart", nil},
			{"bootloader", nil},
			{"packages", nil},
		},
		asked: append([]question{
			{"language", "cat /etc/locale.conf", "en_GB.UTF-8"},
			{"keyboard", "cat /etc/vconsole.conf", "gb"},
			{"guard", "getenforce", "Permissive"},
			{"firewall", "firewall-cmd --list-services", "http https"},
			{"disk", "pvs --noheadings -o pv_name", "/dev/vda"},
		}, accountOf("admin", "wheel")...),
	},
	"almalinux-8":      {release: alma8, arch: "x86_64", both: true},
	"almalinux-9":      {release: alma9, both: true},
	"almalinux-10":     {release: alma10, both: true},
	"centos-7":         {release: centos7, arch: "x86_64", both: true},
	"centos-stream-8":  {release: stream8, arch: "x86_64", both: true}, // see rocky-8
	"centos-stream-9":  {release: stream9, both: true},
	"centos-stream-10": {release: stream10, both: true},
	"fedora-43":        {release: fedora43, both: true},
	"fedora-44":        {release: fedora44, both: true},
	"fedora-45":        {release: fedora45, both: true},
	"fedora-45-image":  {release: fedora45, image: "Fedora-Server-dvd"},
	"rhel-8-image":     {release: rhel8, arch: "x86_64", image: "rhel-8*-dvd", both: true},
	"rhel-9-image":     {release: rhel9, image: "rhel-*9.*-dvd", both: true}, // that of 9.0 is called rhel-baseos-9.0
	"rhel-10-image":    {release: rhel10, image: "rhel-10*-dvd", both: true},

	"opensuse-16.0":                 {release: leap160, both: true},
	"opensuse-16.0-fixed":           {release: leap160, fixed: true},
	"opensuse-16.1":                 {release: leap161, disks: []disk{{"nvme", 24}}, onto: "/dev/nvme0n1p", secure: true, always: true},
	"opensuse-16.1-two-cards":       {release: leap161, two: true},
	"opensuse-16.0-two-cards-fixed": {release: leap160, two: true, fixed: true},
	"opensuse-16.1-image":           {release: leap161, image: "agama-installer", online: true},
	"opensuse-16.1-bios":            {release: leap161, arch: "x86_64", bios: true, switched: true, disks: large, onto: "/dev/sda", asked: usesAllOfIt},
	// Its installer is AutoYaST, which SUSE's enterprise system has as well. It comes with no
	// answer file, and gets one that is made on the page.
	"opensuse-15.6-new-file": {
		release: leap156, begun: map[string]string{}, format: "autoyast", disks: []disk{{"nvme", 24}, {"scsi", 16}}, onto: "/dev/nvme0n1p", secure: true, always: true,
		with: map[string]string{"packages": "tmux", "locale": "en_GB.UTF-8", "keymap": "gb", "disk_type": "nvme", "timezone": "Europe/London"}, zone: "Europe/London",
		placed: []placed{{"user", nil}, {"post-script", map[string]string{"command": "touch /root/netboot-post"}}},
		asked: []question{
			{"language", "cat /etc/locale.conf", "en_GB.UTF-8"},
			{"keyboard", "cat /etc/vconsole.conf", "gb"},
			{"package of its own", "rpm -q tmux", "tmux-"},
			{"firewall", "firewall-cmd --list-services", "ssh"},
			{"command at its first start", "ls /root/netboot-post", "/root/netboot-post"},
			{"password of root, which nobody can have", "getent shadow root", "root:*:"},
			{"password of the account, which nobody can have", "getent shadow ops", "ops:*:"},
		},
	},

	"opensuse-15.6-bios": {
		release: leap156, begun: map[string]string{}, format: "autoyast", arch: "x86_64", bios: true, disks: large, onto: "/dev/sda",
		placed: []placed{{"kdump", map[string]string{"dumps": "true"}}},
		asked: append(slices.Clone(usesAllOfIt),
			question{"memory for a kernel that comes when the first one crashes", "cat /proc/cmdline", "crashkernel="},
			question{"other kernel", "cat /sys/kernel/kexec_crash_loaded", "1"},
			// The first time that it is asked, it crashes. It is asked again until it is back.
			question{"memory as it was then", "ls /var/crash/*/vmcore 2>/dev/null || { echo 1 > /proc/sys/kernel/sysrq; sync; echo c > /proc/sysrq-trigger; }", "/vmcore"},
		),
	},

	"alpine-3.21":                 {release: alpine21, both: true},
	"alpine-3.25":                 {release: alpine25, both: true},
	"alpine-3.22":                 {release: alpine22, both: true},
	"alpine-3.23":                 {release: alpine23, both: true},
	"alpine-3.24":                 {release: alpine24, both: true, always: true},
	"alpine-3.24-fixed":           {release: alpine24, fixed: true},
	"alpine-3.24-nvme":            {release: alpine24, disks: []disk{{"nvme", 16}}},
	"alpine-3.24-two-cards":       {release: alpine24, two: true},
	"alpine-3.24-two-cards-fixed": {release: alpine24, two: true, fixed: true},
	"alpine-3.24-image":           {release: alpine24, image: "alpine-standard-3.24", online: true},
	"alpine-3.24-bios-large":      {release: alpine24, arch: "x86_64", bios: true, disks: large, asked: usesAllOfIt},

	"arch":           {release: arch, arch: "x86_64", onto: "/dev/sda", always: true},
	"arch-fixed":     {release: arch, arch: "x86_64", onto: "/dev/sda", fixed: true},
	"arch-image":     {release: arch, arch: "x86_64", image: "archlinux", online: true},
	"arch-two-cards": {release: arch, arch: "x86_64", two: true},
	"arch-nvme":      {release: arch, arch: "x86_64", disks: []disk{{"nvme", 16}}, onto: "/dev/nvme0n1p"},
	"arch-bios":      {release: arch, arch: "x86_64", bios: true, switched: true, disks: large, onto: "/dev/sda", asked: usesAllOfIt},

	// These two have no SSH in them, and get it from Microsoft.
	"windows-server-2019": {
		release: server2019, arch: "x86_64", image: "Windows-Server-2019", online: true, disks: []disk{{"sata", 64}}, fixed: true, secure: true,
	},
	"windows-server-2022": {
		release: server2022, arch: "x86_64", image: "Windows-Server-2022", online: true, disks: []disk{{"usb", 16}, {"nvme", 64}}, chosen: 1, fixed: true, secure: true,
	},
	// The disks of VMware, one on each of its controllers. The BIOS of QEMU knows both, and its UEFI
	// neither. Of the paravirtual one the Windows PE of 2019 knows nothing.
	"windows-server-2019-bios": {
		release: server2019, arch: "x86_64", image: "Windows-Server-2019", online: true, disks: []disk{{"mptsas1068", 64}}, bios: true,
	},
	"windows-server-2022-bios": {
		release: server2022, arch: "x86_64", image: "Windows-Server-2022", online: true, disks: []disk{{"pvscsi", 64}}, bios: true,
	},
	"windows-server-2019-pvscsi": {
		release: server2019, arch: "x86_64", image: "Windows-Server-2019", disks: []disk{{"pvscsi", 64}}, stops: "No disk was found.",
	},
	// The one that it sees could be anything: one with data on it, or one that others have as well.
	"windows-server-2019-unseen-disk": {
		release: server2019, arch: "x86_64", image: "Windows-Server-2019", disks: []disk{{"pvscsi", 64}, {"sata", 64}},
		stops: "Windows PE has no driver for one of the disk controllers of this machine",
	},
	"windows-server-2019-directives": {
		release: server2019, arch: "x86_64", image: "Windows-Server-2019", online: true, disks: []disk{{"sata", 64}}, fixed: true,
		with: forDirectives, zone: "GMT Standard Time", placed: directivesOfWindows, asked: whatThoseDo,
	},
	// It puts itself first when it first starts, and only comes back when somebody picks the network.
	"windows-server-2025": {
		release: server2025, arch: "x86_64", image: "Windows-Server-2025", disks: []disk{{"nvme", 64}}, fixed: true, secure: true, always: true, again: true,
		asked: []question{{"edition, which is the first one of the image", whichEdition, "ServerStandard"}, {"kind, which has no desktop", whichKind, "Server Core"}},
	},
	// No Windows starts by a BIOS from the kind of partition table that goes beyond 2 TB.
	"windows-server-2025-bios": {
		release: server2025, arch: "x86_64", image: "Windows-Server-2025", disks: []disk{{"sata", 3 << 10}}, bios: true, switched: true,
	},
	// One with a desktop has a first start of its own to get through.
	"windows-server-2025-desktop": {
		release: server2025, arch: "x86_64", image: "Windows-Server-2025", disks: []disk{{"nvme", 64}}, with: map[string]string{"windows_image": "ServerDataCenter"},
		asked: []question{{"edition", whichEdition, "ServerDatacenter"}, {"kind", whichKind, "REG_SZ    Server\r"}},
	},
	"windows-server-2025-two-disks": {
		release: server2025, arch: "x86_64", image: "Windows-Server-2025", disks: []disk{{"sata", 40}, {"nvme", 64}},
		tell: map[string]string{"disk_type": "nvme"}, chosen: 1,
	},
	// Neither the Windows that installs this one nor the one that is installed knows its card or its
	// disk by itself.
	"windows-11-virtio": {release: windows11, arch: "x86_64", image: "Windows-11", online: true, added: true, disks: []disk{{"virtio", 64}}},
	"windows-10":        {release: windows10, arch: "x86_64", image: "Windows-10", online: true, disks: []disk{{"sata", 64}}, both: true},
	"windows-11":        {release: windows11, arch: "x86_64", image: "Windows-11", online: true, disks: []disk{{"sata", 64}}, both: true},
	"windows-server-2025-directives": {
		release: server2025, arch: "x86_64", image: "Windows-Server-2025", disks: []disk{{"nvme", 64}}, fixed: true,
		with: forDirectives, zone: "GMT Standard Time", placed: directivesOfWindows, asked: whatThoseDo,
	},
})

// withBIOS adds the PCs. Each is installed with a BIOS, then switched to UEFI and installed again.
// So it is one machine for both, and shows that what was there before is in nobody's way.
func withBIOS(all map[string]install) map[string]install {
	for name, c := range maps.Clone(all) {
		c.secure = c.secure || c.both || c.switched
		all[name] = c
		if c.both {
			c.arch, c.both, c.bios, c.switched = cmp.Or(c.arch, "x86_64"), false, true, true
			all[name+"-bios"] = c
		}
	}
	return all
}

// someHash is that of a password, for an account that a file makes.
const someHash = "$6$conformance$ZJVfcUREsNmKrCFj/oS4ZIViSlHRdJy/xur8gtq/vOwdnvi9TkHxv8Thm0f.Q4s4271bv15Mp8s/5jqVSCkZs0"

// accountOf is what there is to see of an account that has that password.
func accountOf(name, group string) []question {
	return []question{
		{"account", "id -nG " + name, group},
		{"password of the account", "getent shadow " + name, name + ":" + someHash + ":"},
		{"password of root, which nobody can have", "getent shadow root | cut -d: -f2 | grep -c '^[*!]'", "1"},
	}
}

// large is a disk of 3 TB, and usesAllOfIt whether a system does. The kind of partition table that
// a BIOS has always known ends after 2 TB. With the other kind it needs a place for its bootloader.
var (
	large       = []disk{{"scsi", 3 << 10}}
	usesAllOfIt = []question{
		{"kind of partition table", "dd if=/dev/sda bs=1 skip=512 count=8 2> /dev/null", "EFI PART"},
		{"size of its disk", "df -Pk / | awk 'NR == 2 && $2 > 2900000000 { print \"all of it\" }'", "all of it"},
	}
)

var for32Bits = []question{{"architecture", "dpkg --print-architecture", "i386"}}

var onExt4WithSwap = []question{
	{"filesystem", "findmnt -no FSTYPE /", "ext4"},
	{"swap", "cat /proc/swaps", "partition"},
	{"kernels, which are not on a partition of their own", "df -P /boot | tail -n 1", "% /\n"},
}

// What the machines are told, to see that it arrives. Nothing has these names, and nothing has
// to: that a system wrote them down where it reads them is all there is to see.
const (
	domain     = "lab.netboot.invalid"
	timeServer = "time.netboot.invalid"
)

// TestInstall takes machines from an empty disk to where somebody signs in on them.
//
// What an operator does goes through the API. All that comes after that has to happen by itself:
// a machine asks what to boot, installs with nobody in front of it, says that it is done, starts
// again from its own disk, and is there under the name and with the key that it was given.
func TestInstall(t *testing.T) {
	names := slices.Sorted(maps.Keys(installs))
	for i, name := range names {
		t.Run(name, func(t *testing.T) { installs[name].run(t, name, i+20) })
	}
}

// TestFirmwares is that every release of the catalogue is installed on a PC with a BIOS and on one
// with UEFI, and with Secure Boot on wherever it has a shim for that. That one of them works says
// nothing of the others: each starts a system in its own way, from a place that only its own layout
// of the disk has, and Secure Boot wants all of that signed.
func TestFirmwares(t *testing.T) {
	all := testsupport.Systems(t)
	type tried struct{ system, version, arch, firmware string }
	some := map[tried]bool{}
	const bios, uefi, secure = "a BIOS", "UEFI", "Secure Boot"
	for _, c := range installs {
		// The catalogue has no answer file for the openSUSE before Agama, so that is one of their own.
		system, hasUEFI := strings.Replace(c.system, "leap-autoyast", "opensuse", 1), !c.bios || c.switched
		for firmware, is := range map[string]bool{bios: c.bios, uefi: hasUEFI, secure: hasUEFI && c.secure} {
			for _, arch := range []string{"x86_64", "aarch64"} { // An install that names none can be on either.
				if is {
					some[tried{system, c.version, cmp.Or(c.arch, arch), firmware}] = true
				}
			}
		}
	}
	for _, system := range all.Systems() {
		for _, r := range system.Releases {
			for _, arch := range r.Arches {
				from, _ := r.Download(arch)
				var wants []string
				switch {
				case system.Bootloader:
				case arch != models.ArchAArch64:
					wants = []string{bios, uefi}
					if from.Shim != "" || strings.HasPrefix(system.ID, "windows") {
						wants = append(wants, secure)
					}
				case from.Shim != "" && !slices.Contains([]string{"8", "12"}, r.Version):
					wants = []string{secure} // There is no BIOS on Arm, and see rocky-8 and debian-12.
				}
				for _, firmware := range wants {
					if !some[tried{system.ID, r.Version, string(arch), firmware}] {
						t.Errorf("%s is not installed anywhere with %s", catalogue.Slug(system.Name, r.Version, arch), firmware)
					}
				}
			}
		}
	}
}

// TestInstallsOnGitHub is that a workflow has all of them that take no image of somebody's own. It
// has a runner for each system, and there the machines whose names begin like that.
func TestInstallsOnGitHub(t *testing.T) {
	text, err := os.ReadFile("../.github/workflows/installs.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs struct {
			Install struct {
				Strategy struct{ Matrix struct{ System []string } }
			}
		}
	}
	if err := yaml.Unmarshal(text, &workflow); err != nil {
		t.Fatal(err)
	}
	systems := workflow.Jobs.Install.Strategy.Matrix.System
	for name, c := range installs {
		if c.image != "" && published[c.image] == nil {
			continue
		}
		if in := slices.DeleteFunc(slices.Clone(systems), func(system string) bool { return !strings.HasPrefix(name+"-", system+"-") }); len(in) != 1 {
			t.Errorf("%s belongs to %q there, and has to belong to one", name, in)
		}
	}
	for _, system := range systems {
		_, asks := somethingElse[system]
		if installs[system].system == "" && installs[system+"-bios"].system == "" && !asks {
			t.Errorf("%s has a runner there, and nothing is called like that", system)
		}
	}
}

// Installs share a server, so that each system is only fetched once. A system comes either from
// who makes it or out of an image, and one server does not have it both ways. Nor does the network
// of one lead both somewhere and nowhere.
var (
	withMirrors = sync.OnceValues(func() (*server, error) { return forInstalls("mirrors", true, false) })
	withImages  = sync.OnceValues(func() (*server, error) { return forInstalls("images", false, true) })
	withBoth    = sync.OnceValues(func() (*server, error) { return forInstalls("both", true, true) })
	withDrivers = sync.OnceValues(func() (*server, error) {
		s, err := forInstalls("drivers", true, true)
		if err == nil {
			err = s.send("/drivers", filepath.Join(imagesIn(), "virtio-win.iso"))
		}
		return s, err
	})
)

// ofTheirOwn is a catalogue beside that of Netboot, as somebody writes one who has a system that
// Netboot does not know, or knows in another way.
const ofTheirOwn = `families:
  - id: leap-autoyast
    name: Leap-AutoYaST
    boot:
      cmdline: install={{ repo_url }} autoyast={{ autoinstall_url }}
    releases:
      - version: "15.6"
        arches: [%[1]s]
        mirror_url: https://download.opensuse.org/distribution/leap/15.6/repo/oss
        sync_files:
          boot/linux: boot/{arch}/%[2]slinux
          boot/initrd: boot/{arch}/%[2]sinitrd
        shim: {aarch64: EFI/BOOT/bootaa64.efi}
        variables:
          repo_url: "{mirror}"
`

func forInstalls(name string, leadsOut, hasImages bool) (*server, error) {
	dir := filepath.Join(scratch, name)
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o750); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "catalogue.yaml"), fmt.Appendf(nil, ofTheirOwn, eitherArch(), map[string]string{"x86_64": "loader/"}[eitherArch()]), 0o600); err != nil {
		return nil, err
	}
	if hasImages {
		// They have many gigabytes, and stay where they are.
		images, err := filepath.Abs(imagesIn())
		if err = errors.Join(err, os.Symlink(images, filepath.Join(dir, "data", "iso"))); err != nil {
			return nil, err
		}
	}
	s, err := start(dir)
	if err != nil {
		return nil, err
	}
	// QEMU's own network. Every machine has one like it to itself.
	lab := map[string]any{"name": "Lab", "subnet": "10.0.2.0/24", "domain": domain, "mtu": 1400}
	if leadsOut {
		lab["gateway"], lab["name_servers"] = "10.0.2.2", []string{"10.0.2.3"}
	}
	// And one like this, when it has a second card.
	storage := map[string]any{"name": "Storage", "subnet": "10.30.0.0/24", "gateway": "10.30.0.2", "mtu": 1300}
	if err := errors.Join(s.do("POST", "/networks", lab, nil), s.do("POST", "/networks", storage, nil)); err != nil {
		return nil, err
	}
	return s, s.bootloaders()
}

// sizeOfImage is an image by its name and its size, which is enough to tell it from another one.
func sizeOfImage(t *testing.T, image string) string {
	t.Helper()
	file, err := os.Stat(filepath.Join(imagesIn(), image))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s of %d bytes", image, file.Size())
}

// eitherArch is the architecture of those that can have any.
func eitherArch() string { return cmp.Or(os.Getenv("CONFORMANCE_ARCH"), thisArch()) }

func (c install) run(t *testing.T, name string, number int) {
	if c.arch == "" {
		c.arch = eitherArch()
	}
	if c.both && pcOf(c.arch) == "x86_64" {
		t.Skipf("%s-bios is installed with UEFI as well", name)
	}
	if !virtual(pcOf(c.arch)) {
		if os.Getenv("CONFORMANCE_EMULATED") == "" {
			t.Skip("CONFORMANCE_EMULATED=1 has it tried on this computer, which takes hours")
		}
		c.within *= 6
	}
	if c.arch == "i386" && virtual("x86_64") && isAMD() {
		t.Skip("in a virtual machine of 32 bits that is in another one, Linux restarts for ever on this processor")
	}
	if _, r, _ := testsupport.Systems(t).Find(c.system, c.version, models.Arch(c.arch)); r.Memory > 0 && c.image == "" {
		c.memory = r.Memory << 10 // as much as people are told that it takes
	}
	shared, image := withMirrors, ""
	if c.image != "" {
		image = imageOf(t, c.image, c.arch)
		if shared = withImages; c.online {
			shared = withBoth
		}
		if c.system == "debian" {
			c.memory = 4096 // The image is in it twice for a while, as the README says.
		}
	}
	if c.added {
		if !there(filepath.Join(imagesIn(), "virtio-win.iso")) {
			t.Skip("there is no virtio-win.iso in the folder CONFORMANCE_IMAGES")
		}
		shared = withDrivers
	}
	t.Parallel()

	s, err := shared()
	if err != nil {
		t.Fatal(err)
	}
	entry, err := s.fetched(c.system, c.version, c.arch, image)
	if err != nil {
		t.Fatal(err)
	}
	if c.placed != nil || c.begun != nil {
		entry = s.withFile(t, entry, name, c)
	}
	if c.disks == nil {
		c.disks = []disk{{"scsi", 16}}
	}
	kind, err := computerOf(c.arch, c.secure && s.isSigned(t, entry))
	if err != nil {
		t.Fatal(err)
	}
	on := &installing{install: c, server: s, name: "vm-" + strings.ReplaceAll(name, ".", "-")}
	h := hardware{computer: kind, bios: c.bios, memory: c.memory, disks: c.disks, first: c.chosen, cutOff: c.image != "" && !c.online}
	switch {
	case c.added:
		h.card = virtio
	case c.isWindows() && slices.Contains([]string{server2019.version, windows10.version, windows11.version}, c.version):
		h.card = "e1000e" // Not even the first Windows 11 has a driver for the other.
	case c.isWindows():
		h.card = "vmxnet3" // which Windows PE is given a driver for, out of the Windows that it installs
	}
	proof := on.proof(t, h, entry, image)
	proof.skipIfPassed(t)

	file, err := key()
	if err != nil {
		t.Fatal(err)
	}
	public, err := os.ReadFile(file + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	h = on.at(h, number)
	on.add(t, h, entry, strings.TrimSpace(string(public)))
	on.make(t, h)
	on.goes(t)
	proof.keep(t)
}
