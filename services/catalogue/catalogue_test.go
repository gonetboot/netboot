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
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

const (
	x64   = models.ArchX8664
	arm64 = models.ArchAArch64
)

func shipped(t testing.TB) *catalogue.Catalogue {
	t.Helper()
	return testsupport.Systems(t)
}

type files = map[string]catalogue.File

func find(t testing.TB, c *catalogue.Catalogue, system, version string) catalogue.Release {
	t.Helper()
	for _, s := range c.Systems() {
		for _, r := range s.Releases {
			if s.ID == system && r.Version == version {
				return r
			}
		}
	}
	t.Fatalf("there is no %s %s", system, version)
	return catalogue.Release{}
}

func fetched(t testing.TB, r catalogue.Release, arch models.Arch) catalogue.Download {
	t.Helper()
	d, published := r.Download(arch)
	check.True(t, r.Label+" is published for "+string(arch), published)
	return d
}

func TestTheCatalogueHasTheSystemsInOrder(t *testing.T) {
	t.Parallel()
	var labels []string
	for _, s := range shipped(t).Systems() {
		labels = append(labels, s.Label)
	}
	check.Equal(t, "the systems", labels, []string{
		"iPXE bootloaders", "Debian", "Ubuntu Server", "Rocky Linux", "AlmaLinux", "CentOS Stream", "CentOS Linux", "Fedora Server",
		"openSUSE Leap", "Alpine Linux", "Arch Linux", "Windows Server", "Windows", "Red Hat Enterprise Linux", "Something else",
	})
}

func TestEverybodyGetsAListOfTheirOwn(t *testing.T) {
	t.Parallel()
	c := shipped(t)
	mine := c.Systems()
	last := len(mine) - 1
	mine[last].Label = "Mine"
	check.Equal(t, "the list of somebody else", c.Systems()[last].Label, "Something else")
	check.Equal(t, "mine after that", mine[last].Label, "Mine")
}

// A mistake in what is compiled in would otherwise be found by whoever installs that system.
func TestEveryReleaseCanBeFetchedAndStarted(t *testing.T) {
	t.Parallel()
	for _, s := range shipped(t).Systems() {
		if s.ID == catalogue.Other {
			check.Equal(t, "the releases of anything else", len(s.Releases), 0)
			continue
		}
		check.True(t, s.ID+" has a name", s.Name != "")
		for _, r := range s.Releases {
			for _, arch := range r.Arches {
				what := s.ID + " " + r.Version + " for " + string(arch)
				d, published := r.Download(arch)
				check.True(t, what+" starts with a kernel and an initrd", (d.Kernel != "" && d.Initrd != "") == (published && !s.Bootloader && !d.Whole()))
				check.True(t, "somebody has measured "+what, (d.Bytes > 1e6 && d.Bytes < 4e9) == published)
				check.True(t, what+" is fetched in a way that nobody can change", strings.HasPrefix(d.URL, "https://") == published)
				for name, from := range d.Files {
					check.Lacks(t, name+from.URL+from.Inside, "{")
					check.True(t, what+" is fetched in a way that nobody can change", strings.HasPrefix(from.URL, "https://"))
				}
				ways := []catalogue.Boot{r.FromImage(arch, "")}
				if published {
					ways = append(ways, r.Boot(arch))
				}
				for _, b := range ways {
					check.True(t, what+" has a file that installs it", b.Template != "" || r.Ended(time.Now()) || s.Bootloader)
					for _, text := range b.Variables {
						check.Lacks(t, text, "{")
					}
				}
			}
		}
	}
}

// The day is forgotten easily when somebody writes a new one into the list.
func TestTheListSaysWhenEachReleaseEnds(t *testing.T) {
	t.Parallel()
	for _, s := range shipped(t).Systems() {
		if s.Bootloader || s.ID == "arch" || s.ID == "windows" {
			continue // Two never end, and with Windows 11 it depends on which one it is.
		}
		for at, r := range s.Releases {
			check.True(t, s.ID+" "+r.Version+" says when it ends", !r.EndOfLife.IsZero())
			check.True(t, s.ID+" "+r.Version+" ends before the one that came after it", at == 0 || r.EndOfLife.Before(s.Releases[at-1].EndOfLife))
		}
	}
}

func TestAReleaseEndsWhenItsLastDayIsOver(t *testing.T) {
	t.Parallel()
	c := with(t, `families: [{id: x, name: X, releases: [{version: 2, arches: [arm]}, {version: 1, arches: [arm], eol: 2000-08-31}]}]`)
	ends, never := find(t, c, "x", "1"), find(t, c, "x", "2")
	check.Equal(t, "its last day", ends.EndOfLife.Format(time.DateOnly), "2000-08-31")
	check.True(t, "it goes on until that is over", !ends.Ended(time.Date(2000, 8, 31, 23, 59, 59, 0, time.UTC)))
	check.True(t, "it has ended after that", ends.Ended(time.Date(2000, 9, 1, 0, 0, 0, 0, time.UTC)))
	check.True(t, "nobody has said so of this one", !never.Ended(time.Date(2100, 9, 1, 0, 0, 0, 0, time.UTC)))
}

func TestWhatIsFetchedForARelease(t *testing.T) {
	t.Parallel()
	c := shipped(t)
	const debian = "https://deb.debian.org/debian/dists/trixie/main/installer-arm64/current/images/netboot/debian-installer/arm64"
	check.Equal(t, "Debian, which has a name of its own for Arm", fetched(t, find(t, c, "debian", "13"), arm64), catalogue.Download{
		URL: debian,
		Files: files{
			"boot/vmlinuz": {URL: debian + "/linux"}, "boot/initrd.gz": {URL: debian + "/initrd.gz"}, "boot/shim.efi": {URL: debian + "/bootnetaa64.efi"},
		},
		Kernel: "boot/vmlinuz", Initrd: "boot/initrd.gz", Shim: "boot/shim.efi", Bytes: 81_000_000,
	})
	const rocky = "https://download.rockylinux.org/pub/rocky/9/BaseOS/aarch64/os"
	check.Equal(t, "Rocky, which has the usual one", fetched(t, find(t, c, "rocky", "9"), arm64), catalogue.Download{
		URL: rocky,
		Files: files{
			"boot/vmlinuz": {URL: rocky + "/images/pxeboot/vmlinuz"}, "boot/initrd.img": {URL: rocky + "/images/pxeboot/initrd.img"},
			"boot/shim.efi": {URL: rocky + "/EFI/BOOT/BOOTAA64.EFI"},
		},
		Kernel: "boot/vmlinuz", Initrd: "boot/initrd.img", Shim: "boot/shim.efi", Bytes: 223_000_000,
	})
	const leap = "https://download.opensuse.org/distribution/leap/16.1/installer/iso/agama-installer.aarch64-Leap_16.1.iso"
	check.Equal(t, "openSUSE, out of an image", fetched(t, find(t, c, "opensuse", "16.1"), arm64), catalogue.Download{
		URL: leap,
		Files: files{
			"boot/linux": {leap, "boot/aarch64/loader/linux"}, "boot/initrd": {leap, "boot/aarch64/loader/initrd"},
			"LiveOS/squashfs.img": {leap, "LiveOS/squashfs.img"}, "boot/shim.efi": {leap, "EFI/BOOT/bootaa64.efi"},
		},
		Kernel: "boot/linux", Initrd: "boot/initrd", Shim: "boot/shim.efi", Bytes: 776_000_000,
	})
	whole := fetched(t, find(t, c, "ubuntu", "22.04"), x64)
	check.True(t, "Ubuntu 22.04, of which there is only the whole image", whole.Whole() && strings.HasSuffix(whole.URL, "-live-server-amd64.iso"))
	const ubuntu = "https://cdimage.ubuntu.com/ubuntu/releases/24.04/release/ubuntu-24.04.5-netboot-arm64.tar.gz"
	check.Equal(t, "Ubuntu for Arm, out of an archive", fetched(t, find(t, c, "ubuntu", "24.04"), arm64).Files,
		files{"boot/vmlinuz": {ubuntu, "arm64/linux"}, "boot/initrd": {ubuntu, "arm64/initrd"}, "boot/shim.efi": {ubuntu, "arm64/bootaa64.efi"}})

	loaders := fetched(t, find(t, c, "ipxe", "current"), x64)
	check.Equal(t, "a file with an address of its own", loaders.Files["wimboot"], catalogue.File{URL: "https://github.com/ipxe/wimboot/releases/latest/download/wimboot"})
	check.Equal(t, "one that is below the mirror", loaders.Files["ipxe.efi"], catalogue.File{URL: "https://boot.ipxe.org/x86_64-efi/ipxe.efi"})
	check.Equal(t, "who publishes them", []string{loaders.Host(), loaders.Files["wimboot"].Host()}, []string{"boot.ipxe.org", "github.com"})
}

func TestMostSystemsBringAShimForSecureBoot(t *testing.T) {
	t.Parallel()
	var without []string
	for _, s := range shipped(t).Systems() {
		var these []string
		has := false
		for _, r := range s.Releases {
			for _, arch := range r.Arches {
				d, published := r.Download(arch)
				if has = has || d.Shim != ""; published && !s.Bootloader && !d.Whole() && d.Shim == "" {
					these = append(these, s.ID+" "+r.Version+" "+string(arch))
				}
			}
		}
		if !has && these != nil {
			these = []string{s.ID} // whichever release it is
		}
		without = append(without, these...)
	}
	check.Equal(t, "those of which Microsoft has signed no shim, or whose kernel that does not start", without, []string{
		"debian 12 i386", "debian 11 x86_64", "debian 11 aarch64", "debian 11 i386", "debian 10 x86_64", "debian 10 aarch64", "almalinux 8 aarch64",
		"centos-stream 10 aarch64", "centos-stream 9 aarch64", "centos-stream 8 x86_64", "centos-stream 8 aarch64", "centos",
		"fedora 44 aarch64", "fedora 43 aarch64", "opensuse 15.6 x86_64", "alpine", "arch",
	})
}

func TestSomeReleasesNeedAnImage(t *testing.T) {
	t.Parallel()
	c := shipped(t)
	for system, version := range map[string]string{"windows-server": "2025", "windows": "11", "rhel": "9"} {
		_, published := find(t, c, system, version).Download(x64)
		check.True(t, system+" has no mirror", !published)
	}
	_, published := find(t, c, "debian", "13").Download(models.ArchI386)
	check.True(t, "nobody publishes what is made for no such machine", !published)
	check.Equal(t, "nobody publishes nothing", catalogue.Download{}.Host(), "")
}

func TestWhatABootEntryBeginsWith(t *testing.T) {
	t.Parallel()
	c := shipped(t)
	for _, is := range []struct {
		system, version string
		arch            models.Arch
		want            catalogue.Boot
	}{
		{"debian", "13", x64, catalogue.Boot{
			Cmdline:  "auto=true priority=critical url={{ autoinstall_url }} {{ debian_network_args }}",
			Template: "debian-preseed", Variables: map[string]string{},
		}},
		{"debian", "11", x64, catalogue.Boot{ // whose updates are only in the archive by now
			Cmdline:  "auto=true priority=critical url={{ autoinstall_url }} {{ debian_network_args }}",
			Template: "debian-preseed", Variables: map[string]string{"mirror_host": "archive.debian.org", "security_host": "archive.debian.org"},
		}},
		{"rocky", "9", arm64, catalogue.Boot{
			Cmdline:  "inst.repo={{ repo_url }} inst.ks={{ autoinstall_url }} inst.text",
			Template: "rhel-kickstart", Variables: map[string]string{"repo_url": "https://download.rockylinux.org/pub/rocky/9/BaseOS/aarch64/os"},
		}},
		{"opensuse", "16.1", x64, catalogue.Boot{
			Cmdline: "root=live:{{ base_url }}/media/opensuse-16.1-x86_64/LiveOS/squashfs.img rd.neednet=1 ip=dhcp " +
				"inst.script={{ autoinstall_url }} inst.auto=file:///tmp/netboot-profile.json",
			Template: "opensuse-agama", Variables: map[string]string{},
		}},
		{"opensuse", "15.6", x64, catalogue.Boot{ // not at all like the others of its system
			Cmdline: "install={{ repo_url }}", Variables: map[string]string{"repo_url": "https://download.opensuse.org/distribution/leap/15.6/repo/oss"},
		}},
		{"alpine", "3.24", arm64, catalogue.Boot{
			Cmdline: "ip=dhcp modloop=https://dl-cdn.alpinelinux.org/alpine/v3.24/releases/aarch64/netboot/modloop-lts " +
				"alpine_repo={{ repo_url }} apkovl={{ autoinstall_url }}/netboot.apkovl.tar.gz",
			Template: "alpine-install", Variables: map[string]string{"repo_url": "https://dl-cdn.alpinelinux.org/alpine/v3.24/main"},
		}},
		{"arch", "rolling", x64, catalogue.Boot{
			Cmdline: "ip=dhcp net.ifnames=0 archisobasedir=arch " +
				"archiso_http_srv=https://geo.mirror.pkgbuild.com/iso/latest/ script={{ autoinstall_url }}",
			Template: "arch-install", Variables: map[string]string{},
		}},
		{"windows-server", "2025", x64, catalogue.Boot{Template: "windows-unattend", Variables: map[string]string{}}},
		{"ipxe", "current", x64, catalogue.Boot{Variables: map[string]string{}}},
	} {
		check.Equal(t, is.system+" "+is.version, find(t, c, is.system, is.version).Boot(is.arch), is.want)
	}
}

// An image is of some day, and what its mirror has is of today. The one has the kernel, and the
// other would have what it needs next.
func TestWhatCameOutOfAnImageStartsWithWhatIsInThat(t *testing.T) {
	t.Parallel()
	const start = "rest=there"
	c := shipped(t)
	dvd := catalogue.Boot{Cmdline: start + " inst.ks={{ autoinstall_url }} inst.text", Template: "rhel-kickstart", Variables: map[string]string{}}
	for _, is := range []struct {
		system, version string
		arch            models.Arch
		want            catalogue.Boot
	}{
		{"rocky", "9", arm64, dvd},
		{"almalinux", "10", x64, dvd},
		{"centos-stream", "9", x64, dvd},
		{"fedora", "45", x64, dvd},
		{"rhel", "10", x64, dvd},
		{"debian", "13", x64, catalogue.Boot{ // which has all of it on its disc
			Cmdline:  "auto=true priority=critical url={{ autoinstall_url }} {{ debian_network_args }}",
			Template: "debian-preseed", Variables: map[string]string{"mirror_host": "none"},
		}},
		{"debian", "11", x64, catalogue.Boot{ // and so has one that would come from the archive
			Cmdline:  "auto=true priority=critical url={{ autoinstall_url }} {{ debian_network_args }}",
			Template: "debian-preseed", Variables: map[string]string{"mirror_host": "none"},
		}},
		{"ubuntu", "24.04", arm64, catalogue.Boot{
			Cmdline:  start + " autoinstall ds=nocloud-net;s={{ autoinstall_url }}/ cloud-config-url=/dev/null",
			Template: "ubuntu-autoinstall", Variables: map[string]string{},
		}},
		{"alpine", "3.24", x64, catalogue.Boot{ // which has the packages for itself in there, and installs those of the mirror
			Cmdline:  start + " apkovl={{ autoinstall_url }}/netboot.apkovl.tar.gz",
			Template: "alpine-install", Variables: map[string]string{"repo_url": "https://dl-cdn.alpinelinux.org/alpine/v3.24/main"},
		}},
		{"arch", "rolling", x64, catalogue.Boot{
			Cmdline: start + " script={{ autoinstall_url }}", Template: "arch-install", Variables: map[string]string{},
		}},
		{"opensuse", "15.6", x64, catalogue.Boot{Cmdline: start, Variables: map[string]string{}}},
	} {
		check.Equal(t, is.system+" "+is.version, find(t, c, is.system, is.version).FromImage(is.arch, start), is.want)
	}
	leap, windows := find(t, c, "opensuse", "16.1"), find(t, c, "windows", "11")
	check.Equal(t, "openSUSE starts the same from both", leap.FromImage(x64, start), leap.Boot(x64))
	check.Equal(t, "Windows has no kernel to tell", windows.FromImage(x64, ""), windows.Boot(x64))
	check.Equal(t, "what is not in here", catalogue.Release{}.FromImage(x64, start), catalogue.Boot{Cmdline: start, Variables: map[string]string{}})
}

// Its kernel comes from one place and loads the image from another, and can only use one that
// was built with it. Nothing notices before a machine is in the middle of installing.
func TestUbuntusKernelAndImageAreOfTheSameBuild(t *testing.T) {
	t.Parallel()
	pointRelease := regexp.MustCompile(`ubuntu-(\d+\.\d+(?:\.\d+)?)-live-server-(amd64|arm64)\.iso$`)
	for _, s := range shipped(t).Systems() {
		if s.ID != "ubuntu" {
			continue
		}
		for _, r := range s.Releases {
			for _, arch := range r.Arches {
				d, image := fetched(t, r, arch), r.Boot(arch).Variables["iso_url"]
				if d.Whole() {
					continue // Then the kernel is out of that image.
				}
				found := pointRelease.FindStringSubmatch(image)
				check.Equal(t, "what is in the address of the image "+image, len(found), 3)
				check.Contains(t, d.URL, found[1])
				check.Equal(t, "whom the image is for", found[2], map[models.Arch]string{x64: "amd64", arm64: "arm64"}[arch])
				check.Lacks(t, d.URL+image, "largemem") // it needs a processor with pages of 64 KB
				// The folder that Ubuntu has for Arm is that build too, whatever it is called.
				check.Equal(t, "whether the kernel is in an archive", d.Files[d.Kernel].InArchive(), arch == arm64)
			}
		}
	}
}

func TestSystemVersionAndArchitectureGoTogether(t *testing.T) {
	t.Parallel()
	c := shipped(t)
	system, release, err := c.Find("debian", "13", arm64)
	check.OK(t, err)
	check.Equal(t, "what was chosen", system.Label+" "+release.Version+" "+release.Codename, "Debian 13 Trixie")
	check.Equal(t, "for whom it is", release.Arches, []models.Arch{x64, arm64})

	for _, no := range []struct {
		system, version string
		arch            models.Arch
		field, why      string
	}{
		{"plan9", "1", x64, "system", "Netboot does not know this system."},
		{"debian", "99", x64, "version", "Netboot does not know this version of Debian."},
		{"debian", "13", models.ArchI386, "arch", "There is no Debian 13 for this architecture."},
		{"debian", "13", "s390x", "arch", "There is no Debian 13 for this architecture."},
		{"", "", "", "system", "Netboot does not know this system."},
		{"other", " ", x64, "version", "Say which version it is."},
		{"other", "1", "sparc", "arch", "Netboot does not know this architecture."},
	} {
		_, _, err := c.Find(no.system, no.version, no.arch)
		check.Field(t, err, no.field, no.why)
	}
}

func TestAnythingElseHasAnyVersion(t *testing.T) {
	t.Parallel()
	system, release, err := shipped(t).Find(catalogue.Other, " 25.01 ", x64)
	check.OK(t, err)
	check.Equal(t, "what it is", system, catalogue.System{ID: "other", Label: "Something else"})
	check.Equal(t, "its version", release.Version+" "+release.Label, "25.01 25.01")
	_, published := release.Download(x64)
	check.True(t, "nobody publishes it", !published)
	check.Equal(t, "nobody knows how it starts", release.Boot(x64), catalogue.Boot{Variables: map[string]string{}})
}

func TestAReleaseIsCalledTheSameInEveryPath(t *testing.T) {
	t.Parallel()
	for _, is := range []struct {
		name, version string
		arch          models.Arch
		want          string
	}{
		{"Debian", "13", x64, "debian-13-x86_64"},
		{"Ubuntu", "24.04", arm64, "ubuntu-24.04-aarch64"},
		{"Windows-Server", "2022", x64, "windows-server-2022-x86_64"},
		// And whatever somebody calls something else.
		{"Other OS", "1.0 beta", x64, "other-os-1.0-beta-x86_64"},
		{"  Debian  ", " 13 ", x64, "debian-13-x86_64"},
		{"Foo/Bar", "1", x64, "foo-bar-1-x86_64"},
		{"../..", "", x64, "x86_64"},
	} {
		check.Equal(t, is.name, catalogue.Slug(is.name, is.version, is.arch), is.want)
	}
}
