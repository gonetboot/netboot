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

package catalogue_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/testsupport/check"
)

var quiet = slog.New(slog.DiscardHandler)

// file is a folder with a second file that has this in it.
func file(t testing.TB, text string) (folder string) {
	t.Helper()
	folder = t.TempDir()
	check.OK(t, os.WriteFile(filepath.Join(folder, "catalogue.yaml"), []byte(text), 0o600))
	return folder
}

func loaded(t testing.TB, folder string) *catalogue.Catalogue {
	t.Helper()
	return check.Must[*catalogue.Catalogue](t)(catalogue.Load(folder, quiet))
}

func with(t testing.TB, text string) *catalogue.Catalogue {
	t.Helper()
	return loaded(t, file(t, text))
}

// versions is each system with its versions, in order.
func versions(c *catalogue.Catalogue) map[string]string {
	all := map[string]string{}
	for _, s := range c.Systems() {
		var list []string
		for _, r := range s.Releases {
			list = append(list, r.Version)
		}
		all[s.ID] = strings.Join(list, " ")
	}
	return all
}

func TestASecondFileAddsReleasesAndSystems(t *testing.T) {
	t.Parallel()
	c := with(t, `
families:
  - id: debian
    releases:
      - version: 14
        label: 14 (Forky)
        arches: [x86_64, aarch64]
        mirror_url: https://deb.debian.org/debian/dists/forky/{arch}/
        sync_files: {boot/vmlinuz: linux, boot/initrd.gz: initrd.gz}
      - version: "13"
        label: 13 (Trixie, from nearer)
        arches: [x86_64]
        megabytes: {x86_64: 51}
        mirror_url: http://mirror.example.net/trixie
        sync_files: {boot/vmlinuz: linux}
  - id: talos
    name: Talos
    releases:
      - version: 1.10
        arches: [x86_64]
`)
	want := versions(shipped(t))
	debians := want["debian"]
	want["debian"], want["talos"] = "14 "+debians, "1.10"
	check.Equal(t, "what there is", versions(c), want)

	forky := find(t, c, "debian", "14")
	d := fetched(t, forky, arm64)
	check.Equal(t, "where a new one is", d.Files["boot/vmlinuz"].URL, "https://deb.debian.org/debian/dists/forky/arm64/linux")
	check.Equal(t, "nobody has measured it", d.Bytes, int64(0))
	check.Equal(t, "it is installed as the others are", forky.Boot(x64), find(t, c, "debian", "12").Boot(x64))
	nearer := find(t, c, "debian", "13")
	check.Equal(t, "one that was there is another one now", nearer.Codename, "Trixie, from nearer")
	check.Equal(t, "nothing is left of the old one", len(nearer.Arches), 1)
	check.Equal(t, "who publishes it", fetched(t, nearer, x64).Host(), "mirror.example.net")
	check.Equal(t, "how large it is", fetched(t, nearer, x64).Bytes, int64(51_000_000))

	systems := c.Systems()
	check.Equal(t, "a new system is after the others", systems[len(systems)-2].Label, "Talos")
	check.Equal(t, "its version is what is written there", systems[len(systems)-2].Releases[0].Label, "1.10")
	check.Equal(t, "what is compiled in is as it was", versions(shipped(t))["debian"], debians)
}

func TestSomeFilesOfAReleaseCanBeInsideOfOthers(t *testing.T) {
	t.Parallel()
	c := with(t, `
families:
  - id: talos
    name: Talos
    releases:
      - version: "1"
        arches: [x86_64]
        mirror_url: https://m.example.net/{arch}
        sync_files:
          linux: linux
          initrd: https://n.example.net/{arch}.tar.gz#boot/initrd-{arch}
          rest: more.iso#all/of it
        shim: {x86_64: "{arch}.efi"}
`)
	check.Equal(t, "where each is", fetched(t, find(t, c, "talos", "1"), x64).Files, files{
		"linux":  {URL: "https://m.example.net/x86_64/linux"},
		"initrd": {"https://n.example.net/x86_64.tar.gz", "boot/initrd-x86_64"},
		"rest":   {"https://m.example.net/x86_64/more.iso", "all/of it"},

		"boot/shim.efi": {URL: "https://m.example.net/x86_64/x86_64.efi"},
	})
}

func TestASecondFileChangesASystem(t *testing.T) {
	t.Parallel()
	c := with(t, `
families:
  - id: rocky
    label: Rocky Linux, of ours
    boot:
      cmdline: inst.ks={{autoinstall_url}} on={{arch}} for={arch}
      template: our-kickstart
  - id: almalinux
    name: Alma
  - id: ipxe
    directory: loaders
  - id: arch
    kind: bootloader
    directory: arch
`)
	for _, s := range c.Systems() {
		switch s.ID {
		case "rocky":
			check.Equal(t, "what it is called", s.Name+", "+s.Label, "Rocky, Rocky Linux, of ours")
			check.Equal(t, "how all of it is installed", s.Releases[2].Boot(x64), catalogue.Boot{
				Cmdline: "inst.ks={{autoinstall_url}} on={{arch}} for=x86_64", Template: "our-kickstart", Variables: map[string]string{},
			})
		case "almalinux":
			check.Equal(t, "what it is called", s.Name+", "+s.Label, "Alma, AlmaLinux")
		case "ipxe", "arch":
			check.Equal(t, "where the bootloaders are", s.Folder, map[string]string{"ipxe": "loaders", "arch": "arch"}[s.ID])
			check.True(t, "that is what it has", s.Bootloader)
		}
	}
	check.Equal(t, "what there is", versions(c), versions(shipped(t)))
}

func TestASecondFileSaysHowAnImageStarts(t *testing.T) {
	t.Parallel()
	c := with(t, `
families:
  - id: rocky
    boot: {cmdline: ours}
  - id: almalinux
    image: {cmdline: ours}
  - id: fedora
    boot: {cmdline: ours}
    image: {cmdline: ours from an image}
    releases:
      - version: "46"
        arches: [x86_64]
      - version: "47"
        arches: [x86_64]
        boot: {cmdline: its own}
      - version: "48"
        arches: [x86_64]
        image: {cmdline: its own}
`)
	said := map[string][2]string{}
	for of, version := range map[string]string{"rocky": "9", "almalinux": "9", "fedora": "46", "fedora ": "47", "fedora  ": "48"} {
		r := find(t, c, strings.TrimSpace(of), version)
		said[strings.TrimSpace(of)+" "+version] = [2]string{r.Boot(x64).Cmdline, r.FromImage(x64, "").Cmdline}
	}
	check.Equal(t, "how each starts, and how from an image", said, map[string][2]string{
		"rocky 9":     {"ours", "ours"},
		"almalinux 9": {"inst.repo={{ repo_url }} inst.ks={{ autoinstall_url }} inst.text", "ours"},
		"fedora 46":   {"ours", "ours from an image"},
		"fedora 47":   {"its own", "its own"},
		"fedora 48":   {"ours", "its own"},
	})
}

func TestTheNearestVariableCounts(t *testing.T) {
	t.Parallel()
	r := find(t, with(t, `
families:
  - id: x
    name: X
    boot:
      variables: {a: of all, b: of all, c: of all}
    releases:
      - version: "1"
        arches: [x86_64, aarch64]
        variables: {b: of this one, c: of this one}
        arch_variables:
          aarch64: {c: for Arm}
`), "x", "1")
	check.Equal(t, "for Arm", r.Boot(arm64).Variables, map[string]string{"a": "of all", "b": "of this one", "c": "for Arm"})
	check.Equal(t, "for the others", r.Boot(x64).Variables, map[string]string{"a": "of all", "b": "of this one", "c": "of this one"})
}

func TestASecondFileHidesWhatNobodyWants(t *testing.T) {
	t.Parallel()
	c := with(t, `
families:
  - id: arch
    hidden: true
  - id: fedora
    releases:
      - {version: "45", hidden: true}
  - id: windows
    releases:
      - {version: "10", hidden: true}
      - {version: "11", hidden: true}
`)
	want := versions(shipped(t))
	delete(want, "arch")
	delete(want, "windows") // nothing is left of it
	want["fedora"] = strings.TrimPrefix(want["fedora"], "45 ")
	check.Equal(t, "what there is", versions(c), want)
	_, _, err := c.Find("arch", "rolling", x64)
	check.Field(t, err, "system", "does not know")
}

func TestASecondFileMayBeInSeveralParts(t *testing.T) {
	t.Parallel()
	c := with(t, "families: [{id: arch, hidden: true}]\n---\nfamilies: [{id: alpine, hidden: true}]\n")
	want := versions(shipped(t))
	delete(want, "arch")
	delete(want, "alpine")
	check.Equal(t, "what there is", versions(c), want)
}

func TestWithoutASecondFileThereIsWhatIsCompiledIn(t *testing.T) {
	t.Parallel()
	want := versions(shipped(t))
	check.Equal(t, "without one", versions(loaded(t, filepath.Join(t.TempDir(), "gone"))), want)
	for _, text := range []string{"", "# Nothing yet\n", "---\n", "families:\n", "families: []\n"} {
		check.Equal(t, text, versions(with(t, text)), want)
	}
	folder := t.TempDir()
	check.OK(t, os.Mkdir(filepath.Join(folder, "catalogue.yaml"), 0o700))
	_, err := catalogue.Load(folder, quiet)
	check.Fails(t, err, "read the catalogue")
}

func TestASecondFileThatMakesNoSenseIsAnError(t *testing.T) {
	t.Parallel()
	system := func(is string) string { return "families: [{" + is + "}]" }
	release := func(is string) string { return system("id: x, name: X, releases: [{" + is + "}]") }
	mirror := func(is string) string { return release("version: 1, arches: [arm], " + is) }
	for text, why := range map[string]string{
		"families: [[[": "yaml",
		"just a text":   "yaml",

		system("id: x, mirror-url: https://m"):     "field mirror-url not found",
		system(`id: " ", name: X`):                 "a family has no id",
		system("id: x"):                            "x has no name",
		system("id: other, name: X"):               `the id "other"`,
		system("id: x, name: X, kind: loader"):     `x is of the kind "loader"`,
		system("id: x, name: X, kind: bootloader"): "both a kind and a directory",
		system("id: x, name: X, directory: x"):     "both a kind and a directory",
		system("id: ipxe, directory: ../x"):        `ipxe cannot have the directory "../x"`,
		system("id: x, name: X, needs: 2"):         "x needs a newer Netboot",

		release(`version: " ", arches: [arm]`):                            "a release has no version",
		release("version: 1"):                                             "x 1: it is for no architecture",
		release("version: 1, arches: [arm], needs: 2"):                    "x 1: it needs a newer Netboot",
		release("version: 1, arches: [sparc]"):                            `x 1: there is no architecture "sparc"`,
		release("version: 1, arches: [arm], arch_variables: {pdp: {}}"):   `there is no architecture "pdp"`,
		release("version: 1, arches: [arm], megabytes: {pdp: 1}"):         `there is no architecture "pdp"`,
		release("version: 1, arches: [arm], shim: {pdp: s.efi}"):          `there is no architecture "pdp"`,
		release("version: 1, arches: [arm], shim: {arm: s.efi}"):          "does not say from which mirror",
		release("version: 1, arches: [arm], eol: soon"):                   `parsing time "soon"`,
		release("version: 1, arches: [arm]}, {version: 1, arches: [arm]"): "x has two releases 1",

		mirror("mirror_url: https://m"):                                     "does not say which files",
		mirror("mirror_url: m.example.net/x.iso"):                           `the mirror "m.example.net/x.iso" is no address`,
		mirror("sync_files: {linux: l}"):                                    "does not say from which mirror",
		mirror("sync_files: {linux: l}, mirror_urls: {pdp: https://m}"):     `there is no architecture "pdp"`,
		mirror("sync_files: {linux: l}, mirror_urls: {aarch64: https://m}"): "does not say from which mirror",
		mirror("sync_files: {linux: l}, mirror_url: m.example.net/os"):      `the mirror "m.example.net/os" is no address`,
		mirror(`sync_files: {linux: l}, mirror_url: "https:///os"`):         `the mirror "https:///os" is no address`,
		mirror(`sync_files: {linux: l}, mirror_url: "https://m/%zz"`):       `the mirror "https://m/%zz" is no address`,
		mirror("sync_files: {../linux: l}, mirror_url: https://m"):          `a file cannot be called "../linux"`,
		mirror("sync_files: {boot/bzImage: b}, mirror_url: https://m"):      "x 1: none of its files",
		mirror("sync_files: {linux: a.zip#l}, mirror_url: https://m"):       "linux is to be inside of https://m/a.zip, which is no .tar.gz and no .iso",
	} {
		folder := file(t, text)
		_, err := catalogue.Load(folder, quiet)
		check.Fails(t, err, "the catalogue in "+filepath.Join(folder, "catalogue.yaml"), why)
	}
}
