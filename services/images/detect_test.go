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

package images_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// Where each family has its kernel, and what it unpacks into memory.
var (
	casper  = map[string]string{"casper/vmlinuz": "k", "casper/initrd": "i"}
	pxeboot = map[string]string{"images/pxeboot/vmlinuz": "k", "images/pxeboot/initrd.img": "i", "BaseOS/repodata/repomd.xml": "r"}
	alpine  = map[string]string{"boot/vmlinuz-lts": "k", "boot/initramfs-lts": "i", "boot/modloop-lts": "m"}
	loader  = map[string]string{"boot/x86_64/loader/linux": "k", "boot/x86_64/loader/initrd": "i", "boot/x86_64/root": "r"}
	install = map[string]string{"install.amd/vmlinuz": "k", "install.amd/initrd.gz": "i"}
)

// with is these files and a few more, given as a name and what is in it.
func with(files map[string]string, more ...string) map[string]string {
	all := maps.Clone(files)
	for n := 0; n < len(more); n += 2 {
		all[more[n]] = more[n+1]
	}
	return all
}

const (
	amd64 = models.ArchX8664
	arm64 = models.ArchAArch64
)

func TestWhatAnImageOfLinuxIs(t *testing.T) {
	t.Parallel()
	const (
		x64      = "EFI/BOOT/BOOTX64.EFI"
		aa64     = "efi/boot/bootaa64.efi"
		infoFile = ".disk/info"
	)
	redHat := images.System{Family: "rhel", Method: "linux", Kernel: "images/pxeboot/vmlinuz", Initrd: "images/pxeboot/initrd.img", Cmdline: "inst.repo={here}"}
	debian := images.System{Family: "debian", Method: "linux", Kernel: "install.amd/vmlinuz", Initrd: "install.amd/initrd.gz", WantsDisc: true}
	signed := debian
	signed.Shim = "EFI/BOOT/BOOTX64.EFI"
	ubuntu := images.System{Family: "ubuntu", Method: "linux", Kernel: "casper/vmlinuz", Initrd: "casper/initrd", Cmdline: "ip=dhcp url={here}/image.iso"}
	suse := images.System{Family: "suse", Method: "linux", Kernel: "boot/x86_64/loader/linux", Initrd: "boot/x86_64/loader/initrd", Cmdline: "install={here}"}
	agama := suse
	agama.Cmdline = "root=live:{here}/LiveOS/squashfs.img rd.neednet=1 ip=dhcp"
	alpineLTS := images.System{
		Family: "alpine", Method: "linux", Kernel: "boot/vmlinuz-lts", Initrd: "boot/initramfs-lts",
		Cmdline: "ip=dhcp modloop={here}/boot/modloop-lts alpine_repo={here}/apks",
	}

	for name, c := range map[string]struct {
		files   map[string]string
		like    images.System
		version string
		arch    models.Arch
	}{
		// What these say of themselves is copied from the images.
		"Debian": {
			with(install, infoFile, `Debian GNU/Linux 13.8.0 "Trixie" - Official amd64 NETINST with firmware 20001121-09:46`, x64, disc.Shim),
			signed, "13.8.0", amd64,
		},
		"Debian of a time when it had no point releases": {
			with(install, infoFile, `Debian GNU/Linux 13 "Trixie" - Official amd64 NETINST 20000809-10:20`), debian, "13", amd64,
		},
		"Debian that is not released yet, and says only when it was made": {
			with(install, infoFile, `Debian GNU/Linux testing "Forky" - Official Snapshot amd64 NETINST 20001201-03:21`), debian, "", amd64,
		},
		"Ubuntu": {
			with(casper, infoFile, `Ubuntu-Server 24.04.5 LTS "Noble Numbat" - Release amd64 (20000909)`), ubuntu, "24.04.5", amd64,
		},
		"Ubuntu for Arm, whose files have the same names": {
			with(casper, infoFile, `Ubuntu-Server 24.04.5 LTS "Noble Numbat" - Release arm64 (20000908.2)`), ubuntu, "24.04.5", arm64,
		},
		"Ubuntu with an initrd of another name": {
			map[string]string{"casper/vmlinuz": "k", "casper/initrd.gz": "i", infoFile: `Ubuntu-Server 18.04 LTS "Bionic Beaver" - Release amd64 (20000426)`},
			images.System{Family: "ubuntu", Method: "linux", Kernel: "casper/vmlinuz", Initrd: "casper/initrd.gz", Cmdline: ubuntu.Cmdline}, "18.04", amd64,
		},
		"Ubuntu with Debian's installer in it too": {
			with(with(casper, infoFile, "Ubuntu-Server 24.04.3 LTS amd64"), "install.amd/vmlinuz", "k", "install.amd/initrd.gz", "i"),
			ubuntu, "24.04.3", amd64,
		},
		"what is made from Ubuntu, under a name of its own": {
			with(casper, infoFile, `Linux Mint 23 "Alfa" - Release amd64 20000720`), ubuntu, "23", amd64,
		},
		"what is made from Debian, under a name of its own": {
			with(install, infoFile, `Kali GNU/Linux 2026.4 "Kali-last-snapshot" - Official amd64 BD Binary-1`), debian, "2026.4", amd64,
		},
		"Rocky": {
			with(pxeboot, ".discinfo", "1795020203.400786\nRocky Linux 9.9\nx86_64\nALL\n",
				".treeinfo", "[general]\narch = x86_64\nversion = 9.9\n\n[header]\nversion = 1.2\n\n[release]\nversion = 9.9\n"),
			redHat, "9.9", amd64,
		},
		"Rocky with one of the two files": {
			with(pxeboot, ".discinfo", "1795020203.400786\n9.9\nx86_64\n"), redHat, "9.9", amd64,
		},
		"AlmaLinux, whose two files do not say the same": {
			with(pxeboot, ".discinfo", "1795112233.1\nAlmaLinux 10.3\nx86_64\nALL\n", ".treeinfo", "[release]\nversion = 10\n"), redHat, "10.3", amd64,
		},
		"what has only the other file, with the version of its header first": {
			with(pxeboot, ".treeinfo", "[header]\nversion = 1.2\n\n[release]\nname = Rocky Linux\nversion = 9.5\n\n[general]\nplatforms = aarch64,xen\n"),
			redHat, "9.5", arm64,
		},
		"a relative of Red Hat's that says nothing but its loader": {with(pxeboot, aa64, "e"), redHat, "", arm64},
		"openSUSE Leap 15": {
			with(loader, ".treeinfo", "[header]\nversion = 1.0\n\n[release]\nname = openSUSE Leap\nversion = 15.6\n\n[general]\narch = x86_64\n"),
			suse, "15.6", amd64,
		},
		"openSUSE Leap 16": {
			with(loader, "LiveOS/.info", "Build number:  Build12.16\nImage profile: Leap_16.0\nImage version: 17.0.0\n", "LiveOS/squashfs.img", "s"), agama, "16.0", amd64,
		},
		"openSUSE Tumbleweed, whose version is a day": {
			with(loader, ".treeinfo", "[release]\nname = openSUSE Tumbleweed\n\n[general]\narch = x86_64\n", "media.1/products", "/ openSUSE 20001222-0\n"),
			suse, "20001222", amd64,
		},
		"openSUSE as it was": {
			with(loader, "content", "DISTRO cpe:/o:opensuse:leap:15.6,openSUSE Leap 15.6\nVERSION 15.6\nDEFAULTBASE x86_64\n"), suse, "15.6", amd64,
		},
		"Alpine":                    {with(alpine, ".alpine-release", "alpine-standard-3.24.4 261105\n", x64, "e"), alpineLTS, "3.24.4", amd64},
		"Alpine for Arm":            {with(alpine, ".alpine-release", "alpine-standard-3.24.4 261105\n", aa64, "e"), alpineLTS, "3.24.4", arm64},
		"Alpine with a bare number": {with(alpine, ".alpine-release", "3.21.0\n", x64, "e"), alpineLTS, "3.21.0", amd64},
		"Alpine for virtual machines": {
			map[string]string{"boot/vmlinuz-virt": "k", "boot/initramfs-virt": "i", "boot/modloop-virt": "m"},
			images.System{
				Family: "alpine", Method: "linux", Kernel: "boot/vmlinuz-virt", Initrd: "boot/initramfs-virt",
				Cmdline: "ip=dhcp modloop={here}/boot/modloop-virt alpine_repo={here}/apks",
			}, "", amd64,
		},
		"Arch": {
			map[string]string{"arch/version": "2000.12.01\n", "arch/boot/x86_64/vmlinuz-linux": "k", "arch/boot/x86_64/initramfs-linux.img": "i"},
			images.System{
				Family: "arch", Method: "linux", Kernel: "arch/boot/x86_64/vmlinuz-linux", Initrd: "arch/boot/x86_64/initramfs-linux.img",
				Cmdline: "ip=dhcp net.ifnames=0 archisobasedir=arch archiso_http_srv={here}/",
			}, "2000.12.01", amd64,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := c.like
			want.Version, want.Arch = c.version, c.arch
			check.Equal(t, "in the image", images.Detect(open(t, disc.Linux.Image(c.files))), want)
			check.Equal(t, "in a folder", images.Detect(openPath(t, unpacked(t, c.files))), want)
		})
	}
}

func TestAFolderOfAKernelIsSurerThanALineForPeople(t *testing.T) {
	t.Parallel()
	const says = `Debian GNU/Linux 13 "Trixie" - Official amd64 NETINST`
	for folder, want := range map[string]models.Arch{"install.a64": arm64, "install.386": models.ArchI386, "install.amd": amd64} {
		is := images.Detect(openPath(t, unpacked(t, map[string]string{".disk/info": says, folder + "/vmlinuz": "k", folder + "/initrd.gz": "i"})))
		check.Equal(t, folder, is.Arch, want)
		check.Equal(t, folder, is.Kernel, folder+"/vmlinuz")
	}
	// SUSE's for Arm have the file of the others in them, and that says x86_64.
	is := images.Detect(openPath(t, unpacked(t, map[string]string{
		"boot/aarch64/linux": "k", "boot/aarch64/initrd": "i", "boot/aarch64/root": "r", ".treeinfo": "[general]\narch = x86_64\nversion = 15.6\n",
	})))
	check.Equal(t, "openSUSE for Arm", is, images.System{
		Family: "suse", Version: "15.6", Method: "linux", Arch: arm64, Kernel: "boot/aarch64/linux", Initrd: "boot/aarch64/initrd", Cmdline: "install={here}",
	})
	is = images.Detect(openPath(t, unpacked(t, map[string]string{
		"boot/aarch64/loader/linux": "k", "boot/aarch64/loader/initrd": "i", "LiveOS/squashfs.img": "s",
	})))
	check.Equal(t, "openSUSE for Arm since 16", is, images.System{
		Family: "suse", Method: "linux", Arch: arm64, Kernel: "boot/aarch64/loader/linux", Initrd: "boot/aarch64/loader/initrd",
		Cmdline: "root=live:{here}/LiveOS/squashfs.img rd.neednet=1 ip=dhcp",
	})
	is = images.Detect(openPath(t, unpacked(t, map[string]string{"linux": "k", "initrd.gz": "i", "EFI/boot/bootaa64.efi": "e"})))
	check.Equal(t, "what Debian has for the network", is, images.System{
		Family: "debian", Method: "linux", Arch: arm64, Kernel: "linux", Initrd: "initrd.gz", NoPackages: true, Note: none,
	})
}

// none is what is said of an image that has only an installer.
const none = "There are no packages in this image, so its installer has to get them from somewhere else."

func TestTheShimOfAnImageIsWhatMicrosoftHasSigned(t *testing.T) {
	t.Parallel()
	const x64, aa64 = "EFI/BOOT/BOOTX64.EFI", "efi/boot/bootaa64.efi"
	replaced := func(at int, with string) string { return disc.Shim[:at] + with + disc.Shim[at+len(with):] }
	const tables, sections = 64 + 24 + 112, 64 + 24 + 112 + 6*8
	broken := disc.OldKernel[:tables+4*8] + "\x00\x00\x00\x00\x40\x00\x00\x00" + disc.OldKernel[tables+5*8:sections+20]
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"for Arm, in letters of another case": {with(pxeboot, aa64, disc.Shim), "EFI/BOOT/BOOTAA64.EFI"},
		"by its newer certificate": {
			with(pxeboot, x64, disc.Loader("shim", 4, "SUSE Linux Enterprise Secure Boot CA", "Microsoft UEFI CA 2023")), x64,
		},
		"for a kernel that they have signed": {
			with(pxeboot, x64, disc.Shim, "images/pxeboot/vmlinuz", disc.Program("Fedora Secure Boot CA 20200709")), x64,
		},
		"for one that they have not signed": {with(pxeboot, x64, disc.Shim, "images/pxeboot/vmlinuz", disc.Program()), ""},
		"for one that it does not start":    {with(pxeboot, x64, disc.Shim, "images/pxeboot/vmlinuz", disc.OldKernel), ""},
		"for one that ends in its sections": {with(pxeboot, x64, disc.Shim, "images/pxeboot/vmlinuz", broken), x64},

		"there is none":                            {pxeboot, ""},
		"nobody has signed it":                     {with(pxeboot, x64, disc.Program()), ""},
		"only whoever made the system":             {with(pxeboot, x64, disc.Program("CentOS Secure Boot CA 8")), ""},
		"for another architecture than the kernel": {with(install, aa64, disc.Shim), ""},
		"for one of 32 bits, where nothing of ours starts": {
			map[string]string{"install.386/vmlinuz": "k", "install.386/initrd.gz": "i", x64: disc.Shim, "EFI/BOOT/BOOTIA32.EFI": disc.Shim}, "",
		},
		"it is empty":                         {with(pxeboot, x64, ""), ""},
		"it is no program":                    {with(pxeboot, x64, replaced(0, "ZM")), ""},
		"it is one for DOS":                   {with(pxeboot, x64, replaced(64, "NE")), ""},
		"it is one of 32 bits":                {with(pxeboot, x64, replaced(88, "\x0B\x01")), ""},
		"its second header is somewhere else": {with(pxeboot, x64, replaced(60, "\xFF\xFF\xFF\xFF")), ""},
		"its signatures are somewhere else":   {with(pxeboot, x64, replaced(88+112+4*8, "\xFF\xFF\xFF\xFF")), ""},
		"it ends in its header":               {with(pxeboot, x64, disc.Shim[:100]), ""},
	} {
		check.Equal(t, name, images.Detect(openPath(t, unpacked(t, c.files))).Shim, c.want)
	}
}

// What it installs would not start from its disk, and by then nothing of what was there is left.
func TestAnImageWhoseBootloaderIsRetiredGetsNoShim(t *testing.T) {
	t.Parallel()
	const (
		x64, grub = "EFI/BOOT/BOOTX64.EFI", "EFI/BOOT/grubx64.efi"
		retired   = "Secure Boot no longer takes the bootloader in this image, which is too old. A newer image may have a newer one."
	)
	small := with(pxeboot, x64, disc.Shim, grub, disc.Loader("grub", 3))
	delete(small, "BaseOS/repodata/repomd.xml")
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"its GRUB is new enough":                                    {with(pxeboot, x64, disc.Shim, grub, disc.Loader("grub", 4)), []string{x64, ""}},
		"its GRUB is newer":                                         {with(pxeboot, x64, disc.Shim, grub, disc.Loader("grub", 11)), []string{x64, ""}},
		"its GRUB is older":                                         {with(pxeboot, x64, disc.Shim, grub, disc.Loader("grub", 3)), []string{"", retired}},
		"its GRUB is from before they said so":                      {with(pxeboot, x64, disc.Shim, grub, disc.Program("Red Hat Secure Boot CA 8")), []string{"", retired}},
		"its shim is older":                                         {with(pxeboot, x64, disc.Loader("shim", 1, "Microsoft Corporation UEFI CA 2011")), []string{"", retired}},
		"what it has there is no program":                           {with(pxeboot, x64, disc.Shim, grub, "menuentry"), []string{x64, ""}},
		"its packages, and with them its GRUB, come from elsewhere": {small, []string{x64, none}},
		"no shim starts its kernel either": {
			with(pxeboot, x64, disc.Shim, grub, disc.Loader("grub", 3), "images/pxeboot/vmlinuz", disc.OldKernel), []string{"", ""},
		},
	} {
		is := images.Detect(openPath(t, unpacked(t, c.files)))
		check.Equal(t, name, []string{is.Shim, is.Note}, c.want)
	}
}

func TestAnImageCanHaveAnInstallerAndNothingToInstall(t *testing.T) {
	t.Parallel()
	const repository = "repodata/repomd.xml"
	starts := with(pxeboot, ".discinfo", "1794524859.565394\n10.3\nx86_64\n", "images/install.img", "the installer")
	delete(starts, "BaseOS/"+repository)
	for name, c := range map[string]struct {
		files map[string]string
		lacks bool
	}{
		"Red Hat's boot image":                    {starts, true},
		"one that says where it has none":         {with(starts, ".treeinfo", "[variant-BaseOS]\nrepository = BaseOS\n"), true},
		"the DVD":                                 {with(starts, "BaseOS/"+repository, "r"), false},
		"the DVD of Fedora, which has no folders": {with(starts, repository, "r"), false},
		"one with a folder that only it has": {
			with(starts, "Minimal/"+repository, "r", ".treeinfo", "[variant-Minimal]\nid = Minimal\npackages = Minimal/Packages\nrepository = Minimal\n"), false,
		},
		"SUSE's": {loader, false},
		"SUSE's small one, which has all of the installer in its initrd": {
			map[string]string{"boot/x86_64/loader/linux": "k", "boot/x86_64/loader/initrd": "i"}, true,
		},
		"another system, which nothing is known of there": {casper, false},
	} {
		is := images.Detect(openPath(t, unpacked(t, c.files)))
		check.Equal(t, name, []any{is.NoPackages, is.Note == none}, []any{c.lacks, c.lacks})
	}
}

func TestWhatAnImageSaysIsSurerThanItsLoader(t *testing.T) {
	t.Parallel()
	// A machine of 64 bits can start one for 32, and so there is a loader for it.
	is := images.Detect(openPath(t, unpacked(t, map[string]string{
		".disk/info": `Debian GNU/Linux 12.5.0 "Bookworm" - Official i386 NETINST`, "linux": "k", "initrd.gz": "i", "EFI/BOOT/BOOTX64.EFI": "e",
	})))
	check.Equal(t, "what it is for", is.Arch, models.ArchI386)
}

func TestTheFirstFileThatSaysSomethingHasItRight(t *testing.T) {
	t.Parallel()
	is := images.Detect(openPath(t, unpacked(t, with(pxeboot,
		".discinfo", "1795112233.1\nAlmaLinux 10.3\naarch64\nALL\n", ".treeinfo", "[general]\narch = x86_64\n[release]\nversion = 10\n"))))
	check.Equal(t, "what it is", is.Version+" "+string(is.Arch), "10.3 aarch64")
}

func TestOnlyTheBeginningOfALongFileIsRead(t *testing.T) {
	t.Parallel()
	is := images.Detect(openPath(t, unpacked(t, with(install, ".disk/info", "Debian GNU/Linux"+strings.Repeat(" ", 64<<10)+"13.8.0"))))
	check.Equal(t, "what it is", string(is.Family)+is.Version, "debian")
}

func TestTheArchitectureIsReadFromALineForPeople(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]models.Arch{
		"amd64": amd64, "x86_64": amd64, "arm64": arm64, "ARM64": arm64, "aarch64": arm64, "i386": models.ArchI386, "armhf": models.ArchARM,
	} {
		is := images.Detect(openPath(t, unpacked(t, map[string]string{".disk/info": "Debian GNU/Linux 13.8.0 - Official " + word + " DVD"})))
		check.Equal(t, word, is.Arch, want)
	}
}

func TestAnImageForAnotherKindOfMachineSaysSo(t *testing.T) {
	t.Parallel()
	for word, called := range map[string]string{"ppc64el": "ppc64le", "ppc64le": "ppc64le", "s390x": "s390x", "riscv64": "riscv64"} {
		is := images.Detect(openPath(t, unpacked(t, map[string]string{
			".disk/info": "Debian GNU/Linux 13.8.0 - Official " + word + " DVD", "linux": "k", "initrd.gz": "i",
		})))
		check.Equal(t, word, is, images.System{
			Family: "debian", Version: "13.8.0", Method: "linux", Kernel: "linux", Initrd: "initrd.gz", NoPackages: true,
			Note: "This image is for " + called + ", and Netboot has nothing that starts a machine of that kind.",
		})
	}
	is := images.Detect(openPath(t, unpacked(t, map[string]string{"EFI/BOOT/BOOTRISCV64.EFI": "x"})))
	check.Equal(t, "a loader", is, images.System{
		Method: "iso", Note: "This image is for riscv64, and Netboot has nothing that starts a machine of that kind.",
	})
}

func TestAnImageWithoutAKernelIsStartedWhole(t *testing.T) {
	t.Parallel()
	is := images.Detect(openPath(t, unpacked(t, map[string]string{
		".disk/info": `Debian GNU/Linux Live 13.8.0 "Trixie" - Official amd64`, "live/vmlinuz": "k", "install.amd/vmlinuz": "k",
	})))
	check.Equal(t, "what it is", is, images.System{
		Family: "debian", Version: "13.8.0", Arch: amd64, Method: "iso",
		Note: "This is Debian, but there is no kernel and no initrd where they should be, so the image is started whole.",
	})
	is = images.Detect(openPath(t, unpacked(t, map[string]string{".disk/info": "Ubuntu 24.04"})))
	check.Equal(t, "a command line is for a kernel", is.Cmdline, "")
}

func TestAnImageThatNothingIsKnownOfIsStartedWhole(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]models.Arch{
		"EFI/BOOT/BOOTX64.EFI": amd64, "efi/boot/bootaa64.efi": arm64, "EFI/BOOT/BOOTIA32.EFI": models.ArchI386, "README": "",
	} {
		check.Equal(t, file, images.Detect(openPath(t, unpacked(t, map[string]string{file: "x"}))), images.System{
			Arch: want, Method: "iso", Note: "Nothing in this image says which system it is, so it is started whole.",
		})
	}
	is := images.Detect(openPath(t, unpacked(t, map[string]string{"EFI/BOOT/BOOTX64.EFI": "x", "EFI/BOOT/BOOTIA32.EFI": "x"})))
	check.Equal(t, "one with loaders for both", is.Arch, amd64)
	is = images.Detect(openPath(t, unpacked(t, map[string]string{".disk/info": "Another Linux 1.0", "boot/vmlinuz": "k", "boot/initrd": "i"})))
	check.Equal(t, "one that says that it is something else, and is", is.Family, images.Family(""))
}

// windows is what is in an image of Windows, whose install.wim says this of itself.
func windows(description string) map[string]string {
	return map[string]string{
		"bootmgr": "b", "Boot/BCD": "c", "Boot/boot.sdi": "s", "sources/boot.wim": "w", "efi/boot/bootx64.efi": "e",
		"sources/install.wim": disc.WIM(description),
	}
}

func TestWhatAnImageOfWindowsIs(t *testing.T) {
	t.Parallel()
	want := images.System{
		Family: "windows", Arch: amd64, Method: "wimboot",
		Files: map[string]string{"bootmgr": "bootmgr", "bcd": "boot/bcd", "boot.sdi": "boot/boot.sdi", "boot.wim": "sources/boot.wim"},
	}
	oneEdition := windows(`<WIM><IMAGE INDEX="1"><NAME>Only</NAME></IMAGE></WIM>`)
	check.Equal(t, "with one edition", images.Detect(open(t, disc.Windows.Image(oneEdition))), want)
	delete(oneEdition, "efi/boot/bootx64.efi")
	check.Equal(t, "without a loader", images.Detect(open(t, disc.Windows.Image(oneEdition))), want)
	delete(oneEdition, "sources/install.wim")
	want.NoPackages = true
	check.Equal(t, "with none", images.Detect(open(t, disc.Windows.Image(oneEdition))), want)
	want.NoPackages = false
	oneEdition["efi/boot/bootaa64.efi"] = "e"
	forArm := images.Detect(open(t, disc.Windows.Image(oneEdition)))
	check.Equal(t, "for Arm", forArm.Arch, arm64)
	check.Contains(t, forArm.Note, "the image lacks bcd.") // where that is for it
	delete(oneEdition, "bootmgr")
	delete(oneEdition, "Boot/BCD")
	oneEdition["efi/microsoft/boot/bcd"] = "u"
	forArm = images.Detect(open(t, disc.Windows.Image(oneEdition)))
	check.Equal(t, "what one for Arm starts from", forArm.Files, map[string]string{"bcd": "efi/microsoft/boot/bcd", "boot.sdi": "boot/boot.sdi", "boot.wim": "sources/boot.wim"})
	check.Equal(t, "what is wrong with that", forArm.Note, "")

	want.Note = "This is Windows, but what it can install cannot be read, so the image may be broken."
	want.NoPackages = true
	check.Equal(t, "with something else in place of them", images.Detect(open(t, disc.Windows.Image(windows("no XML <")))), want)
	want.NoPackages = false

	want.Family, want.Version = "windows-server", "2025"
	want.Note = "There are 4 editions in it. Which one it installs is chosen on its boot entry."
	check.Equal(t, "with several", images.Detect(open(t, disc.Windows.Image(windows(disc.WindowsServer)))), want)

	files := windows(disc.WindowsServer)
	delete(files, "Boot/BCD")
	delete(files, "Boot/boot.sdi")
	want.Note = "This is Windows, and of the files that it starts from the image lacks bcd and boot.sdi."
	want.Files = map[string]string{"bootmgr": "bootmgr", "boot.wim": "sources/boot.wim"}
	check.Equal(t, "without two of its four files", images.Detect(open(t, disc.Windows.Image(files))), want)
	delete(files, "bootmgr")
	check.Contains(t, images.Detect(open(t, disc.Windows.Image(files))).Note, "lacks bootmgr, bcd and boot.sdi.")
}

func TestWhichWindowsAnImageIs(t *testing.T) {
	t.Parallel()
	one := func(name, kind string) string {
		return `<IMAGE INDEX="1"><NAME>` + name + `</NAME><WINDOWS><INSTALLATIONTYPE>` + kind + `</INSTALLATIONTYPE></WINDOWS></IMAGE>`
	}
	for says, want := range map[string]string{
		one("Windows 11 Pro", "Client"):                                          "windows 11",
		one("Windows 10 Enterprise LTSC 2021", "Client"):                         "windows 10",
		one("Windows 8.1 Pro", "Client"):                                         "windows 8.1",
		one("Windows Server 2019 SERVERSTANDARDCORE", "Server Core"):             "windows-server 2019",
		one("Windows Server 2012 R2 SERVERSTANDARD", "Server"):                   "windows-server 2012",
		one("Our own", "Server"):                                                 "windows-server ",
		one("Our own", "Client"):                                                 "windows ",
		one("Windows Server 2022 Standard", ""):                                  "windows-server 2022",
		one("Our own", "Server") + one("Windows Server 2022 Standard", "Server"): "windows-server 2022",
	} {
		is := images.Detect(openPath(t, unpacked(t, windows("<WIM>"+says+"</WIM>"))))
		check.Equal(t, says, string(is.Family)+" "+is.Version, want)
	}
}
