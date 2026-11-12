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

package images

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

// Family is a group of systems that are laid out and installed in the same way.
type Family string

// The families.
const (
	FamilyAlpine        Family = "alpine"
	FamilyArch          Family = "arch"
	FamilyDebian        Family = "debian"
	FamilyRHEL          Family = "rhel" // Fedora too, and everything that is made from the two
	FamilySUSE          Family = "suse"
	FamilyUbuntu        Family = "ubuntu"
	FamilyWindows       Family = "windows"
	FamilyWindowsServer Family = "windows-server"
)

// System is what an image turned out to be. The files that it names are in the tree, and what
// nothing in the image says is empty.
type System struct {
	Family  Family
	Version string      // as the image writes it
	Arch    models.Arch // empty also where Netboot starts no machine of that kind

	Method models.Method
	Kernel string
	Initrd string
	Files  map[string]string // where the files are that wimboot has names for

	// Shim vouches for the kernel where Secure Boot is on, if Microsoft has signed one for
	// whoever made the system.
	Shim string

	// Cmdline is how the kernel finds the rest of the system, without which nothing comes of it.
	// {here} in it is the address of the folder that the files of the image are in, or of the one
	// that has the whole of it as image.iso.
	Cmdline string

	// WantsDisc is set where the installer looks for what it installs in a drive. DiscInMemory
	// is how that gets to a machine that has none.
	WantsDisc bool

	// NoPackages is set where there is an installer in an image, and nothing for it to install.
	// It would look for that elsewhere, and nobody has told it where.
	NoPackages bool

	// Note is what somebody has to know who wants to use it, in whole sentences. Where
	// nothing was found, it says so.
	Note string
}

// layout is where a family has what a machine starts from.
type layout struct {
	family Family
	called string // in a sentence
	marker string // a file that only this family has, even where there is no kernel
	says   string // what has to be in the marker, if another family has that file too
	starts []start
	finds  []finds
	clues  []clue
	bare   func(Tree) bool // whether there are no packages, for a family that has such images
}

// start is a kernel, and what it unpacks into memory.
type start struct {
	kernel, initrd string
	arch           models.Arch // empty where the names are the same for all of them
	wantsDisc      bool
	bare           bool
}

// finds is how a kernel is told where the rest of its system is. The first counts whose file is
// there, for a family that has more than one way.
type finds struct{ file, cmdline string }

// layouts are tried in this order. An image of Ubuntu can have the installer of Debian in it
// too, and one of openSUSE describes itself in a file that is otherwise Red Hat’s.
var layouts = []layout{
	{
		family: FamilyUbuntu, called: "Ubuntu", marker: ".disk/info", says: "ubuntu",
		starts: []start{
			{kernel: "casper/vmlinuz", initrd: "casper/initrd"},
			{kernel: "casper/vmlinuz", initrd: "casper/initrd.gz"},
		},
		finds: []finds{{cmdline: "ip=dhcp url={here}/image.iso"}},
		clues: []clue{diskInfo},
	},
	{
		family: FamilyDebian, called: "Debian", marker: ".disk/info", says: "debian",
		starts: []start{
			{kernel: "install.amd/vmlinuz", initrd: "install.amd/initrd.gz", arch: models.ArchX8664, wantsDisc: true},
			{kernel: "install.a64/vmlinuz", initrd: "install.a64/initrd.gz", arch: models.ArchAArch64, wantsDisc: true},
			{kernel: "install.386/vmlinuz", initrd: "install.386/initrd.gz", arch: models.ArchI386, wantsDisc: true},
			{kernel: "linux", initrd: "initrd.gz", bare: true}, // the small one, which has nothing else on it
		},
		clues: []clue{diskInfo},
	},
	{
		family: FamilySUSE, called: "openSUSE", marker: "content",
		starts: []start{
			{kernel: "boot/x86_64/loader/linux", initrd: "boot/x86_64/loader/initrd", arch: models.ArchX8664},
			{kernel: "boot/aarch64/loader/linux", initrd: "boot/aarch64/loader/initrd", arch: models.ArchAArch64},
			{kernel: "boot/aarch64/linux", initrd: "boot/aarch64/initrd", arch: models.ArchAArch64}, // up to 15
		},
		finds: []finds{
			{"LiveOS/squashfs.img", "root=live:{here}/LiveOS/squashfs.img rd.neednet=1 ip=dhcp"}, // the installer of 16 is in a system that runs from memory
			{"boot/x86_64/root", "install={here}"},
			{"boot/aarch64/root", "install={here}"},
		},
		clues: []clue{suseContent, treeInfo, suseProducts, suseLive},
		bare:  noInstaller,
	},
	{
		family: FamilyRHEL, called: "a system of the Red Hat family", marker: ".treeinfo",
		starts: []start{{kernel: "images/pxeboot/vmlinuz", initrd: "images/pxeboot/initrd.img"}},
		finds:  []finds{{cmdline: "inst.repo={here}"}},
		clues:  []clue{discInfo, treeInfo}, // the first has 10.3 where the other may have 10
		bare:   noRepository,
	},
	{
		family: FamilyAlpine, called: "Alpine Linux", marker: ".alpine-release",
		starts: []start{
			{kernel: "boot/vmlinuz-lts", initrd: "boot/initramfs-lts"},
			{kernel: "boot/vmlinuz-virt", initrd: "boot/initramfs-virt"},
		},
		finds: []finds{
			{"boot/modloop-lts", "ip=dhcp modloop={here}/boot/modloop-lts alpine_repo={here}/apks"},
			{"boot/modloop-virt", "ip=dhcp modloop={here}/boot/modloop-virt alpine_repo={here}/apks"},
		},
		clues: []clue{alpineRelease},
	},
	{
		family: FamilyArch, called: "Arch Linux", marker: "arch/version",
		starts: []start{
			{kernel: "arch/boot/x86_64/vmlinuz-linux", initrd: "arch/boot/x86_64/initramfs-linux.img", arch: models.ArchX8664},
		},
		finds: []finds{{cmdline: "ip=dhcp net.ifnames=0 archisobasedir=arch archiso_http_srv={here}/"}},
		clues: []clue{archVersion},
	},
}

// Detect says what an image is and how it starts. It never fails: one that nothing is known
// of can still be started whole, which is how tools and appliances are meant to be.
func Detect(tree Tree) System {
	s := detect(tree)
	if s.Arch != "" && !slices.Contains(models.Arches, s.Arch) {
		s.Note = fmt.Sprintf("This image is for %s, and Netboot has nothing that starts a machine of that kind.", s.Arch)
		s.Arch = ""
	}
	return s
}

func detect(tree Tree) System {
	if has(tree, windowsFiles["boot.wim"]) {
		return detectWindows(tree)
	}
	for _, l := range layouts {
		if l.fits(tree) {
			return l.detect(tree)
		}
	}
	return System{
		Arch: loaderArch(tree), Method: models.MethodImage,
		Note: "Nothing in this image says which system it is, so it is started whole.",
	}
}

// fits goes by where the kernel is before it goes by a name: whoever makes a system of their own
// out of another one puts theirs into the marker, and leaves the rest where it was.
func (l layout) fits(tree Tree) bool {
	if _, found := l.start(tree); found {
		return true
	}
	return has(tree, l.marker) && strings.Contains(strings.ToLower(text(tree, l.marker)), l.says)
}

func (l layout) start(tree Tree) (start, bool) {
	for _, s := range l.starts {
		if has(tree, s.kernel) && has(tree, s.initrd) {
			return s, true
		}
	}
	return start{}, false
}

func (l layout) detect(tree Tree) System {
	version, arch := ask(tree, l.clues)
	from, found := l.start(tree)
	s := System{
		Family: l.family, Version: version, Method: models.MethodLinux,
		Kernel: from.kernel, Initrd: from.initrd, WantsDisc: from.wantsDisc,
		NoPackages: from.bare || (found && l.bare != nil && l.bare(tree)),
		// The folder that a kernel is in is named by whoever built it, which is surer than a
		// line written for people.
		Arch: cmp.Or(from.arch, arch, loaderArch(tree), models.ArchX8664),
	}
	if !found {
		s.Method = models.MethodImage
		s.Note = fmt.Sprintf("This is %s, but there is no kernel and no initrd where they should be, "+
			"so the image is started whole.", l.called)
		return s
	}
	s.Shim = shimIn(tree, s.Arch, s.Kernel)
	if s.NoPackages {
		s.Note = "There are no packages in this image, so its installer has to get them from somewhere else."
	}
	for _, f := range l.finds {
		if f.file == "" || has(tree, f.file) {
			s.Cmdline = f.cmdline
			break
		}
	}
	return s
}

// noRepository reports whether an image of the Red Hat family has no packages. Beside the DVD each
// of them has a small one, called boot or netinst, that is only there to start the installer.
func noRepository(tree Tree) bool {
	folders := []string{"", "BaseOS"}
	for _, said := range repositories.FindAllStringSubmatch(text(tree, ".treeinfo"), -1) {
		folders = append(folders, said[1])
	}
	return !slices.ContainsFunc(folders, func(folder string) bool { return has(tree, path.Join(folder, "repodata/repomd.xml")) })
}

// noInstaller reports whether an image of SUSE is the one called NET. It has all of the installer in
// its initrd, which then asks where the packages are.
func noInstaller(tree Tree) bool {
	return !has(tree, "LiveOS/squashfs.img") && !has(tree, "boot/x86_64/root") && !has(tree, "boot/aarch64/root")
}

// repositories is where an image says that its packages are.
var repositories = regexp.MustCompile(`(?mi)^repository *= *(\S+)`)

// windowsFiles is where an image of Windows has the files that wimboot starts it from. One for Arm
// has what its loader goes by only for UEFI, and one for a PC has that twice.
var windowsFiles = map[string]string{
	"bootmgr": "bootmgr", "bcd": "boot/bcd", "boot.sdi": "boot/boot.sdi", "boot.wim": "sources/boot.wim",
}

const bcdForArm = "efi/microsoft/boot/bcd"

// windowsVersion is in what each edition is called: Windows Server 2022 Standard, Windows 11 Pro.
var windowsVersion = regexp.MustCompile(`(?i)\bWindows (?:Server )?(\d{1,4}(?:\.\d)?)\b`)

func detectWindows(tree Tree) System {
	all, err := windowsImages(tree)
	s := System{
		Family: FamilyWindows, Method: models.MethodWindows, Files: map[string]string{},
		Arch: cmp.Or(loaderArch(tree), models.ArchX8664), NoPackages: len(all) == 0,
	}
	for _, one := range all {
		if strings.HasPrefix(one.Kind, "Server") || strings.Contains(one.title(), "Windows Server") {
			s.Family = FamilyWindowsServer
		}
		s.Version = cmp.Or(s.Version, find(windowsVersion, one.title()))
	}
	var lacks []string
	for _, name := range models.WindowsNeeds(s.Arch) {
		at := windowsFiles[name]
		if name == "bcd" && s.Arch == models.ArchAArch64 {
			at = bcdForArm
		}
		if has(tree, at) {
			s.Files[name] = at
		} else {
			lacks = append(lacks, name)
		}
	}

	switch {
	case len(lacks) > 0:
		// Without one of them it stops at a black screen with a number, which says nothing.
		s.Note = fmt.Sprintf("This is Windows, and of the files that it starts from the image lacks %s.", names.Some(lacks))
	case err != nil:
		s.Note = "This is Windows, but what it can install cannot be read, so the image may be broken."
	case len(all) > 1:
		s.Note = fmt.Sprintf("There are %d editions in it. Which one it installs is chosen on its boot entry.", len(all))
	}
	return s
}

// has reports whether a tree has a file.
func has(tree Tree, name string) bool {
	file, err := tree.Open(name)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}
