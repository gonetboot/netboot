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
	"io"
	"regexp"
	"strings"

	"github.com/gonetboot/netboot/models"
)

// clue is a file in which images say what they are. Each expression finds one thing in it,
// which is its group.
type clue struct {
	file    string
	version *regexp.Regexp
	arch    *regexp.Regexp
}

var (
	// diskInfo is a line for people: Debian GNU/Linux 13.1.0 "Trixie" - Official amd64 NETINST
	// 20250906-10:22. The version is in front of the name, and an image of what is to come has
	// none. What comes after is when it was made. Some call a version after its year.
	diskInfo = clue{".disk/info", regexp.MustCompile(`^[^"\d]*\b(\d{1,4}(?:\.\d{1,3})*)\b`), regexp.MustCompile(`(.*)`)}

	// treeInfo has sections, and several of them have a version. That of its header is the
	// version of how the file is written.
	treeInfo = clue{
		".treeinfo",
		regexp.MustCompile(`(?mi)^\[(?:release|general)\][^\[]*?^version *= *([\w.]{1,32})`),
		regexp.MustCompile(`(?mi)^(?:arch|platforms) *= *([\w-]+)`),
	}

	// discInfo is a line each for when it was made, what it is, and for which architecture.
	discInfo = clue{
		".discinfo",
		regexp.MustCompile(`^.*\n(?:.* )?(\d[\w.]{0,31})\s*\n`),
		regexp.MustCompile(`^.*\n.*\n(.*)`),
	}

	suseContent = clue{
		"content",
		regexp.MustCompile(`(?mi)^VERSION +([\w.]{1,32})`),
		regexp.MustCompile(`(?mi)^(?:DEFAULTBASE|BASEARCHS) +(\S+)`),
	}
	suseProducts = clue{"media.1/products", regexp.MustCompile(`^/ \S+ ([\w.]{1,32})`), nil}
	suseLive     = clue{"LiveOS/.info", regexp.MustCompile(`(?m)^Image profile:.*_(\d[\w.]{0,31})`), nil}

	alpineRelease = clue{".alpine-release", regexp.MustCompile(`^\S*?(\d{1,3}(?:\.\d{1,3})+)`), nil}
	archVersion   = clue{"arch/version", regexp.MustCompile(`^\s*([\w.]{1,32})`), nil}
)

// ask reads what an image says of itself. The first file that says something has it right.
func ask(tree Tree, clues []clue) (version string, arch models.Arch) {
	for _, c := range clues {
		said := text(tree, c.file)
		if version == "" {
			version = find(c.version, said)
		}
		if arch == "" {
			arch = archIn(find(c.arch, said))
		}
	}
	return version, arch
}

// text is what a file says in which an image describes itself, and nothing where there is none.
func text(tree Tree, name string) string {
	const most = 64 << 10 // bytes. All of them are shorter
	file, err := tree.Open(name)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	said, _ := io.ReadAll(io.LimitReader(file, most))
	return string(said)
}

func find(expression *regexp.Regexp, said string) string {
	if expression == nil {
		return ""
	}
	if found := expression.FindStringSubmatch(said); found != nil {
		return found[1]
	}
	return ""
}

// Linux is made for these too. They are known so that they are not taken for another one.
const (
	archPPC64LE models.Arch = "ppc64le"
	archRISCV64 models.Arch = "riscv64"
	archS390X   models.Arch = "s390x"
)

// archNames is what images call the architectures. None of the names is a part of another.
var archNames = []struct {
	name string
	arch models.Arch
}{
	{"aarch64", models.ArchAArch64},
	{"arm64", models.ArchAArch64},
	{"x86_64", models.ArchX8664},
	{"amd64", models.ArchX8664},
	{"i386", models.ArchI386},
	{"armhf", models.ArchARM},
	{"ppc64le", archPPC64LE},
	{"ppc64el", archPPC64LE},
	{"riscv64", archRISCV64},
	{"s390x", archS390X},
}

func archIn(said string) models.Arch {
	said = strings.ToLower(said)
	for _, a := range archNames {
		if strings.Contains(said, a.name) {
			return a.arch
		}
	}
	return ""
}

// loaders are what a machine with UEFI starts, whose names are fixed. Some images have one of
// 32 bits beside that of 64, for a few machines that need it.
var loaders = []struct {
	file string
	arch models.Arch
}{
	{"EFI/BOOT/BOOTX64.EFI", models.ArchX8664},
	{"EFI/BOOT/BOOTAA64.EFI", models.ArchAArch64},
	{"EFI/BOOT/BOOTIA32.EFI", models.ArchI386},
	{"EFI/BOOT/BOOTRISCV64.EFI", archRISCV64},
}

func loaderArch(tree Tree) models.Arch {
	for _, l := range loaders {
		if has(tree, l.file) {
			return l.arch
		}
	}
	return ""
}
