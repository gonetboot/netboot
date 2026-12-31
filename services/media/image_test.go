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

package media_test

import (
	"cmp"
	"context"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// What is in the images that these tests have.
var (
	debianDVD = texts{
		".disk/info": `Debian GNU/Linux 13.1.0 "Trixie" - Official amd64 DVD`, "install.amd/vmlinuz": "a kernel", "install.amd/initrd.gz": "an initrd",
		"pool/main/a.deb": "a package", "EFI/boot/bootx64.efi": disc.Shim,
	}
	ubuntuServer = texts{
		".disk/info": `Ubuntu-Server 24.04.3 LTS "Noble Numbat" - Release amd64`, "casper/vmlinuz": "a kernel", "casper/initrd": "an initrd", "casper/a.squashfs": "the rest",
	}
	rockyDVD = texts{
		".treeinfo": "[general]\nfamily = Rocky Linux\nversion = 9.6\narch = x86_64\n", "images/pxeboot/vmlinuz": "a kernel", "images/pxeboot/initrd.img": "an initrd",
		"BaseOS/repodata/repomd.xml": "the packages", "EFI/BOOT/BOOTX64.EFI": disc.Shim,
	}
	windowsServer = texts{
		"bootmgr": "a", "boot/BCD": "b", "boot/boot.sdi": "c", "sources/boot.wim": "d", "efi/boot/bootx64.efi": "e", "sources/install.wim": disc.WIM(disc.WindowsServer),
	}
)

// alpineFor is an image of Alpine with this kernel. There is one for virtual machines too.
func alpineFor(flavor string) texts {
	return texts{
		".alpine-release": "alpine-standard-3.24.4 261105\n", "boot/vmlinuz-" + flavor: "a kernel of " + flavor, "boot/initramfs-" + flavor: "its initrd",
		"boot/modloop-" + flavor: "its modules", "apks/x86_64/APKINDEX.tar.gz": "its packages",
	}
}

// byHand puts an image on the server, and is where it comes from then.
func (h *here) byHand(name string, image []byte) media.From {
	h.t.Helper()
	check.OK(h.t, os.WriteFile(filepath.Join(h.data, "iso", name), image, 0o600))
	return media.From{Source: models.MediaServer, What: name}
}

func other(name, version string, from media.From) media.Want {
	return media.Want{System: "other", Name: name, Version: version, Arch: models.ArchX8664, Icon: "other", From: from}
}

func TestAnImageIsUnpackedAndBootsWhatIsInIt(t *testing.T) {
	h := start(t)
	seed.Template(t, h.db, "rhel-kickstart")
	got := h.got(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664, From: h.byHand("rocky.iso", disc.Linux.Image(rockyDVD))})
	h.is(got, models.MediaReady, "")
	want := texts{}
	for name, body := range rockyDVD {
		want["rocky-9-x86_64/"+name] = body
	}
	check.Equal(t, "what machines can fetch", h.files(), want)
	check.Equal(t, "how many files that is", got.Files, len(rockyDVD))
	check.Equal(t, "nothing is odd about it", got.Note, "")
	entry := h.entry(got.EntryID)
	check.Equal(t, "what machines load", []any{entry.Kernel, entry.Initrds}, []any{"/media/rocky-9-x86_64/images/pxeboot/vmlinuz", []string{"/media/rocky-9-x86_64/images/pxeboot/initrd.img"}})
	check.Equal(t, "what vouches for its kernel", entry.Shim, "/media/rocky-9-x86_64/EFI/BOOT/BOOTX64.EFI")
	check.Equal(t, "what the kernel is told", entry.Cmdline, "inst.repo={{ base_url }}/media/rocky-9-x86_64 inst.ks={{ autoinstall_url }} inst.text")
	check.Equal(t, "its answer file", entry.Template.Name, "rhel-kickstart")
	check.Equal(t, "its variables", entry.Variables, texts{})
	_, err := os.Stat(filepath.Join(h.data, "iso", "rocky.iso"))
	check.OK(t, err) // It is somebody's own, and stays.
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})
}

func TestUbuntuHasItsImageKeptWhole(t *testing.T) {
	h := start(t)
	image := disc.Linux.Image(ubuntuServer)
	got := h.got(media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: h.byHand("ubuntu.iso", image)})
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what machines can fetch", h.files(), texts{
		"ubuntu-24.04-x86_64/casper/vmlinuz": "a kernel", "ubuntu-24.04-x86_64/casper/initrd": "an initrd", "ubuntu-24.04-x86_64/image.iso": string(image),
	})
	check.Equal(t, "how much that is", []int64{int64(got.Files), got.Bytes}, []int64{3, int64(len(image)) + 17})
	check.Contains(t, h.entry(got.EntryID).Cmdline, "url={{ base_url }}/media/ubuntu-24.04-x86_64/image.iso ")
}

// Its installer looks for the disc in a drive, and machines that start from the network have none.
// Of some releases a mirror has only that. Machines then install from what is here of it, and not
// from the mirror.
func TestAMirrorCanHaveNothingButTheWholeImage(t *testing.T) {
	h := start(t)
	seed.Template(t, h.db, "ubuntu-autoinstall")
	image := string(disc.Linux.Image(ubuntuServer))
	h.mirror.files["/whole.iso"] = image
	got := h.got(media.Want{System: "ubuntu", Version: "22.04", Arch: models.ArchX8664, From: media.From{Source: models.MediaMirror}})
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what machines can fetch", h.files(), texts{
		"ubuntu-22.04-x86_64/casper/vmlinuz": "a kernel", "ubuntu-22.04-x86_64/casper/initrd": "an initrd", "ubuntu-22.04-x86_64/image.iso": image,
	})
	entry := h.entry(got.EntryID)
	check.Contains(t, entry.Cmdline, "url={{ base_url }}/media/ubuntu-22.04-x86_64/image.iso autoinstall ")
	check.Equal(t, "its answer file", entry.Template.Name, "ubuntu-autoinstall")
	check.Equal(t, "whether it has ended", []any{got.Ended, got.EndOfLife.Format(time.DateOnly)}, []any{true, "2000-06-01"})
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})

	done := h.installs("web01", *got.EntryID)
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.waits(got.ID, "web01")
	done()
	h.is(h.ended(got.ID), models.MediaReady, "")
	own := h.byHand("ubuntu.iso", []byte(image))
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, &own)) // which is arranged the same
	h.is(h.ended(got.ID), models.MediaReady, "")
}

func TestDebianHasItsDiscComeAlong(t *testing.T) {
	h := start(t)
	seed.Template(t, h.db, "debian-preseed")
	got := h.got(media.Want{System: "debian", Version: "13", Arch: models.ArchX8664, From: h.byHand("debian.iso", disc.Linux.Image(debianDVD))})
	h.is(got, models.MediaReady, "")
	files := h.files()
	packed := files["debian-13-x86_64/disc.cpio"]
	check.Contains(t, packed, "cdrom/pool/main/a.deb\x00a package")
	check.Equal(t, "what machines can fetch", files, texts{
		"debian-13-x86_64/install.amd/vmlinuz": "a kernel", "debian-13-x86_64/install.amd/initrd.gz": "an initrd", "debian-13-x86_64/disc.cpio": packed,
		"debian-13-x86_64/EFI/BOOT/BOOTX64.EFI": disc.Shim,
	})
	check.Equal(t, "how much that is", []int64{int64(got.Files), got.Bytes}, []int64{4, int64(len(packed)+len(disc.Shim)) + 17})
	check.Equal(t, "nothing is odd about it", got.Note, "")
	entry := h.entry(got.EntryID)
	check.Equal(t, "what machines load", entry.Initrds, []string{"/media/debian-13-x86_64/install.amd/initrd.gz", "/media/debian-13-x86_64/disc.cpio"})
	check.Equal(t, "what vouches for its kernel", entry.Shim, "/media/debian-13-x86_64/EFI/BOOT/BOOTX64.EFI")
	check.Equal(t, "what the kernel is told", entry.Cmdline, "auto=true priority=critical url={{ autoinstall_url }} {{ debian_network_args }} rootfstype=ramfs")
	check.Equal(t, "its answer file", entry.Template.Name, "debian-preseed")
	check.Equal(t, "its variables", entry.Variables, texts{"mirror_host": "none", "suite": "trixie"})

	// The disc has less room beside a kernel of 32 bits.
	small := h.got(media.Want{System: "debian", Version: "12", Arch: models.ArchI386, From: h.byHand("small.iso", disc.Linux.Image(texts{
		".disk/info": `Debian GNU/Linux 12.15.0 "Bookworm" - Official i386 NETINST`, "install.386/vmlinuz": "a kernel", "install.386/initrd.gz": "an initrd",
	}))})
	h.is(small, models.MediaReady, "")
	check.Equal(t, "what a kernel of 32 bits is told", h.entry(small.EntryID).Cmdline, entry.Cmdline+" nokaslr")
}

// A kernel that comes over the network has nothing but its initrd, and is told where the rest is.
// That does not take an answer file: the installer of what is not in the catalogue asks instead.
func TestAKernelIsToldWhereTheRestOfItsImageIs(t *testing.T) {
	h := start(t)
	suse := texts{"boot/x86_64/loader/linux": "a kernel", "boot/x86_64/loader/initrd": "an initrd", "boot/x86_64/root": "the installer"}
	agama := maps.Clone(suse)
	agama["LiveOS/squashfs.img"] = "a system that has an installer"
	for _, is := range []struct {
		system, version string
		image           texts
		start, answers  string
	}{
		{"rocky", "9", rockyDVD, "inst.repo=HERE", " inst.ks={{ autoinstall_url }} inst.text"},
		{"rhel", "9", rockyDVD, "inst.repo=HERE", " inst.ks={{ autoinstall_url }} inst.text"},
		{"ubuntu", "24.04", ubuntuServer, "ip=dhcp url=HERE/image.iso", " autoinstall ds=nocloud-net;s={{ autoinstall_url }}/ cloud-config-url=/dev/null"},
		{"alpine", "3.24", alpineFor("lts"), "ip=dhcp modloop=HERE/boot/modloop-lts alpine_repo=HERE/apks", " apkovl={{ autoinstall_url }}/netboot.apkovl.tar.gz"},
		{"alpine", "3.23", alpineFor("virt"), "ip=dhcp modloop=HERE/boot/modloop-virt alpine_repo=HERE/apks", " apkovl={{ autoinstall_url }}/netboot.apkovl.tar.gz"},
		{
			"arch", "rolling", texts{"arch/boot/x86_64/vmlinuz-linux": "a kernel", "arch/boot/x86_64/initramfs-linux.img": "an initrd"},
			"ip=dhcp net.ifnames=0 archisobasedir=arch archiso_http_srv=HERE/", " script={{ autoinstall_url }}",
		},
		{"opensuse", "15.6", suse, "install=HERE", ""},
		{"opensuse", "16.1", agama, "root=live:HERE/LiveOS/squashfs.img rd.neednet=1 ip=dhcp", " inst.script={{ autoinstall_url }} inst.auto=file:///tmp/netboot-profile.json"},
	} {
		from := h.byHand(is.system+is.version+".iso", disc.Linux.Image(is.image))
		known := h.got(media.Want{System: is.system, Version: is.version, Arch: models.ArchX8664, From: from})
		h.is(known, models.MediaReady, "")
		check.Equal(t, known.Name, h.entry(known.EntryID).Cmdline, strings.ReplaceAll(is.start, "HERE", "{{ base_url }}/media/"+known.Slug)+is.answers)

		relative := h.got(other("Relative of "+is.system, is.version, from))
		h.is(relative, models.MediaReady, "")
		check.Equal(t, relative.Name, h.entry(relative.EntryID).Cmdline, strings.ReplaceAll(is.start, "HERE", "{{ base_url }}/media/"+relative.Slug))
		if _, whole := h.files()[relative.Slug+"/image.iso"]; whole != strings.Contains(is.start, "/image.iso") {
			t.Errorf("%s: that its image is kept whole is %v", relative.Name, whole)
		}
	}
}

func TestHowMuchMemoryAnImageTakesThatGoesIntoIt(t *testing.T) {
	t.Parallel()
	for bytes, gigabytes := range map[int64]int{1: 3, 737_456_128: 4, 1 << 30: 4, 1<<30 + 1: 5, 3_825_512_448: 10} {
		check.Equal(t, strconv.FormatInt(bytes, 10)+" bytes", media.InMemory(bytes), gigabytes)
	}
}

func TestWindowsStartsFromFourFilesOfItsImage(t *testing.T) {
	h := start(t)
	seed.Template(t, h.db, "windows-unattend")
	got := h.got(media.Want{System: "windows-server", Version: "2025", Arch: models.ArchX8664, From: h.byHand("server.iso", disc.Windows.Image(windowsServer))})
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what there is to know of it", got.Note, "There are 4 editions in it. Which one it installs is chosen on its boot entry.")
	entry := h.entry(got.EntryID)
	check.Equal(t, "its boot entry", []any{entry.Method, entry.Icon, entry.Template.Name}, []any{models.MethodWindows, "windows", "windows-unattend"})
	check.Equal(t, "what machines load", entry.Files, texts{
		"bootmgr": "/media/windows-server-2025-x86_64/bootmgr", "bcd": "/media/windows-server-2025-x86_64/boot/bcd",
		"boot.sdi": "/media/windows-server-2025-x86_64/boot/boot.sdi", "boot.wim": "/media/windows-server-2025-x86_64/sources/boot.wim",
	})
	for _, file := range entry.Files {
		opened, err := h.Store.Open(strings.TrimPrefix(file, "/media/"))
		check.OK(t, err)
		check.OK(t, opened.Close())
	}
	editions, err := h.Store.Editions(entry.Files["boot.wim"])
	check.OK(t, err)
	check.Equal(t, "what can be installed", len(editions), 4)

	older := h.got(media.Want{System: "windows-server", Version: "2022", Arch: models.ArchX8664, From: h.byHand("server.iso", disc.Windows.Image(windowsServer))})
	h.is(older, models.MediaReady, "")
	check.Equal(t, "of another release than was chosen", older.Note, "Its image says that it is version 2025. "+got.Note)
}

func TestWhatNothingIsKnownOfIsStartedWhole(t *testing.T) {
	h := start(t)
	image := string(disc.Linux.Image(texts{"memtest": "a tool"}))
	tool := h.got(other("Memtest86+", "7", h.byHand("memtest.iso", []byte(image))))
	h.is(tool, models.MediaReady, "")
	check.Equal(t, "what machines can fetch", h.files(), texts{"memtest86-7-x86_64/image.iso": image})
	check.Equal(t, "what there is to know of it", tool.Note, "Nothing in this image says which system it is, so it is started whole.")
	entry := h.entry(tool.EntryID)
	check.Equal(t, "its boot entry", []any{entry.Name, entry.Method, entry.Image, entry.TemplateID}, []any{"Memtest86+ 7", models.MethodImage, "/media/memtest86-7-x86_64/image.iso", (*uint64)(nil)})

	raw := h.got(other("A stick", "1", h.byHand("stick.img", []byte("no image of a disc"))))
	h.is(raw, models.MediaReady, "")
	check.Equal(t, "one that cannot be read", raw.Note, "Netboot can’t look into this image, so it is started whole.")

	// What it is may still be known, though nobody has it in a catalogue.
	seed.Template(t, h.db, "somebody’s own")
	live := h.got(other("Our Debian", "13", h.byHand("our.iso", disc.Linux.Image(debianDVD))))
	h.is(live, models.MediaReady, "")
	entry = h.entry(live.EntryID)
	check.Equal(t, "it boots as what it is", []any{entry.Method, entry.Kernel, entry.Cmdline}, []any{models.MethodLinux, "/media/our-debian-13-x86_64/install.amd/vmlinuz", "rootfstype=ramfs"})
	check.Equal(t, "with its disc", entry.Initrds[1:], []string{"/media/our-debian-13-x86_64/disc.cpio"})
	check.True(t, "with no answer file", entry.TemplateID == nil)
}

func TestAnImageThatIsFetchedOrUploadedIsKeptWholeToo(t *testing.T) {
	h := start(t)
	image := disc.Linux.Image(texts{"memtest": "a tool"})
	h.mirror.files["/memtest.iso"] = string(image)
	h.mirror.vague = true
	fetched := h.got(other("Fetched", "7", media.From{Source: models.MediaAddress, What: h.mirror.URL + "/memtest.iso"}))
	h.is(fetched, models.MediaReady, "")

	sent := h.announce(other("Sent", "7", media.From{}), "memtest.iso", len(image))
	body := newSending()
	go func() {
		body.parts <- image
		close(body.parts)
	}()
	check.OK(t, h.Receive(h.as("alice"), sent.ID, int64(len(image)), body))
	h.is(h.ended(sent.ID), models.MediaReady, "")
	check.Equal(t, "what machines can fetch", h.files(), texts{"fetched-7-x86_64/image.iso": string(image), "sent-7-x86_64/image.iso": string(image)})
	check.Equal(t, "what is left beside them", h.onItsWay(), texts{})
	check.Equal(t, "how much each is", []int64{fetched.Bytes, h.now(sent.ID).Bytes}, []int64{int64(len(image)), int64(len(image))})
}

func TestItSaysThatAnImageIsBeingUnpacked(t *testing.T) {
	h := start(t)
	var seen []media.Progress
	h.Store.Room(func(string) (int64, int64, error) { // which is asked before each part of it
		for _, s := range check.Must[[]media.System](t)(h.List(t.Context())) {
			seen = append(seen, *s.Progress)
		}
		return 1 << 40, 1 << 40, nil
	})
	h.is(h.got(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664, From: h.byHand("rocky.iso", disc.Linux.Image(rockyDVD))}), models.MediaReady, "")
	all := int64(0)
	for _, body := range rockyDVD {
		all += int64(len(body))
	}
	check.True(t, "it was looked at meanwhile", len(seen) > 0)
	last := seen[len(seen)-1]
	check.Equal(t, "what it says", []any{last.Unpacking, last.All, last.Came <= all}, []any{true, all, true})
}

func TestAnImageThatIsNotWhatWasChosenIsRefused(t *testing.T) {
	h := start(t)
	debianImage := disc.Linux.Image(debianDVD)
	starts := maps.Clone(windowsServer)
	delete(starts, "sources/install.wim")
	broken := maps.Clone(windowsServer)
	broken["sources/install.wim"] = "no file of Windows images"
	bootOnly := disc.Linux.Image(texts{
		".discinfo": "1794524859.565394\n10.3\nx86_64\n", "images/pxeboot/vmlinuz": "a kernel", "images/pxeboot/initrd.img": "an initrd", "images/install.img": "its installer",
	})
	for name, c := range map[string]struct {
		want media.Want
		says string
	}{
		"nothing to install": {
			media.Want{System: "rocky", Version: "10", Arch: models.ArchX8664, From: h.byHand("boot.iso", bootOnly)},
			"There are no packages in this image, so nothing can be installed from it. Take a larger one, such as the DVD, or get it from its mirror.",
		},
		"nothing to install, of one without a mirror": {
			media.Want{System: "rhel", Version: "10", Arch: models.ArchX8664, From: h.byHand("boot.iso", bootOnly)},
			"There are no packages in this image, so nothing can be installed from it. Take a larger one, such as the DVD.",
		},
		"another system":   {media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: h.byHand("debian.iso", debianImage)}, "This is an image of Debian, and not of Ubuntu Server."},
		"another Windows":  {media.Want{System: "windows", Version: "11", Arch: models.ArchX8664, From: h.byHand("server.iso", disc.Windows.Image(windowsServer))}, "This is an image of Windows Server, and not of Windows."},
		"no Windows in it": {media.Want{System: "windows-server", Version: "2025", Arch: models.ArchX8664, From: h.byHand("starts.iso", disc.Windows.Image(starts))}, "This image has no install.wim and no install.esd, so nothing can be installed from it."},
		"a broken Windows": {media.Want{System: "windows-server", Version: "2025", Arch: models.ArchX8664, From: h.byHand("broken.iso", disc.Windows.Image(broken))}, "This is Windows, but what it can install cannot be read, so the image may be broken."},
		"no image":         {media.Want{System: "windows", Version: "11", Arch: models.ArchX8664, From: h.byHand("page.iso", []byte("<html>"))}, "This is not an installation image, or it is broken."},
		"half of one":      {media.Want{System: "debian", Version: "13", Arch: models.ArchX8664, From: h.byHand("half.iso", debianImage[:len(debianImage)-2048])}, "This image is not whole: it ends before "},
	} {
		got := h.got(c.want)
		check.Equal(t, name, got.State, models.MediaFailed)
		check.Contains(t, got.Reason, c.says)
	}
	check.Equal(t, "what machines can fetch", h.files(), texts{})
	check.Equal(t, "what they can boot", h.entries(), []string{})
	check.Equal(t, "what is left of them", h.onItsWay(), texts{})
	check.Equal(t, "the images are theirs", len(check.Must[[]media.Image](t)(h.Store.Images())), 7)

	// Whoever says that it is something else knows what to do with it.
	relative := h.got(other("A relative", "10", h.byHand("boot.iso", bootOnly)))
	h.is(relative, models.MediaReady, "")
	check.Equal(t, "what there is to know of it", relative.Note, "There are no packages in this image, so its installer has to get them from somewhere else. A machine needs Secure Boot off to start it.")
}

func TestAnImageSaysWhichMachinesItIsFor(t *testing.T) {
	h := start(t)
	arm := texts{".disk/info": `Debian GNU/Linux 12.9.0 "Bookworm" - Official arm64 DVD`, "install.a64/vmlinuz": "a kernel", "install.a64/initrd.gz": "an initrd"}
	from := h.byHand("arm.iso", disc.Linux.Image(arm))
	want := media.Want{System: "debian", Version: "13", Arch: models.ArchX8664, From: from}
	got := h.got(want)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "it is called what it is", []string{got.Name, got.Slug, string(got.Arch)}, []string{"Debian 13 (aarch64)", "debian-13-aarch64", "aarch64"})
	check.Equal(t, "and says so", got.Note, "Its image is for aarch64, and not for x86_64, which was chosen. Its image says that it is version 12.9.0. A machine needs Secure Boot off to start it.")
	entry := h.entry(got.EntryID)
	check.Equal(t, "so does its boot entry", []string{entry.Name, string(entry.Arch), entry.Kernel}, []string{"Debian 13 (aarch64)", "aarch64", "/media/debian-13-aarch64/install.a64/vmlinuz"})

	// Another one for the same machines is one too many.
	second := h.got(want)
	h.is(second, models.MediaFailed, "This image is for aarch64, and Debian 13 (aarch64) is here already, or on its way.")
	check.Equal(t, "it is what was chosen still", second.Slug, "debian-13-x86_64")

	// One that machines boot already stays what it is.
	here := h.got(media.Want{System: "debian", Version: "12", Arch: models.ArchX8664, From: h.byHand("debian.iso", disc.Linux.Image(debianDVD))})
	h.is(here, models.MediaReady, "")
	check.Must[*media.System](t)(h.Again(h.as("alice"), here.ID, &from))
	h.is(h.ended(here.ID), models.MediaFailed, "This image is for aarch64, and Debian 12 is here for x86_64.")
	check.Equal(t, "machines boot what they did", h.files()["debian-12-x86_64/install.amd/vmlinuz"], "a kernel")
}

func TestAnImageComesFromAnAddress(t *testing.T) {
	h := start(t)
	h.mirror.files["/files/rocky.iso"] = string(disc.Linux.Image(rockyDVD))
	address := media.From{Source: models.MediaAddress, What: h.mirror.URL + "/files/rocky.iso?key=secret"}
	h.mirror.cut = 5000
	got := h.got(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664, From: address})
	h.is(got, models.MediaFailed, "The other side closed the connection.")
	check.Equal(t, "how far it came", got.Came, int64(5000))
	h.mirror.change(func() { h.mirror.cut = 0 })
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	got = h.ended(got.ID)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "the rest was asked for", h.mirror.requests()[1], "GET /files/rocky.iso bytes=5000-")
	check.Equal(t, "what is here", len(h.files()), len(rockyDVD))
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})
	check.Lacks(t, strings.Join(h.said(), "\n"), "secret")

	// What only its mirror has is something else than what is in an image.
	_, err := h.Again(h.as("alice"), got.ID, &media.From{Source: models.MediaMirror})
	check.Field(t, err, "source", "Remove it first")

	// An image that turns out to be useless is fetched anew.
	h.mirror.files["/files/wrong.iso"] = strings.Repeat("no image", 1000)
	address.What = h.mirror.URL + "/files/wrong.iso"
	wrong := h.got(media.Want{System: "fedora", Version: "45", Arch: models.ArchX8664, From: address})
	h.is(wrong, models.MediaFailed, "This is not an installation image, or it is broken.")
	check.Equal(t, "what is left of it", h.onItsWay(), texts{})
	check.Equal(t, "how much it says that is", wrong.Came, int64(0))
}

// The next image can keep its kernel somewhere else. Machines are still told to load it from where
// it was.
func TestWhatBootEntriesLoadHasToBeInTheNextOne(t *testing.T) {
	h := start(t)
	got := h.got(media.Want{System: "alpine", Version: "3.24", Arch: models.ArchX8664, From: h.byHand("standard.iso", disc.Linux.Image(alpineFor("lts")))})
	h.is(got, models.MediaReady, "")
	first := h.files()
	next := h.byHand("virt.iso", disc.Linux.Image(alpineFor("virt")))
	const here, elsewhere = "/media/alpine-3.24-x86_64/", "http://10.20.0.9/linux"
	for _, c := range []struct {
		entry models.BootEntry
		lacks string
	}{
		{h.entry(got.EntryID), "boot/vmlinuz-lts"},
		{models.BootEntry{Kernel: elsewhere, Initrds: []string{here + "boot/initramfs-virt", "/media/Alpine-3.24-x86_64/Boot/initramfs%2Dlts"}}, "Boot/initramfs-lts"},
		{models.BootEntry{Image: here + "image.iso"}, "image.iso"},
		{models.BootEntry{Files: texts{"bcd": here + "boot/bcd", "boot.wim": elsewhere}}, "boot/bcd"},
		{models.BootEntry{Kernel: here + "boot/vmlinuz-virt", Cmdline: "repo=/media/another/repo,modloop=" + here + "boot/modloop-lts quiet"}, "boot/modloop-lts"},
		{models.BootEntry{Script: "#!ipxe\nkernel " + here + "boot/vmlinuz-virt\ninitrd {{ base_url }}" + here + "boot/initramfs-lts?of=web01\nboot\n"}, "boot/initramfs-lts"},
		{models.BootEntry{Kernel: here + "BOOT/VMLINUZ-VIRT", Initrds: []string{here + "boot/initramfs%2Dvirt"}, Cmdline: "repo={{ base_url }}" + here + " not=" + here + "yet"}, ""},
	} {
		check.OK(t, h.db.Model(&models.BootEntry{ID: *got.EntryID}).Select("kernel", "initrds", "cmdline", "image", "files", "script").Updates(c.entry).Error)
		check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, &next))
		now := h.ended(got.ID)
		if c.lacks != "" {
			h.is(now, models.MediaFailed, "The boot entry Alpine Linux 3.24 loads "+here+c.lacks+", and what came has no such file. Change the boot entry first.")
			check.Equal(t, "what machines can fetch", h.files(), first)
			check.Equal(t, "what is left beside it", h.onItsWay(), texts{})
			continue
		}
		h.is(now, models.MediaReady, "")
		check.Equal(t, "what machines load then", h.files()["alpine-3.24-x86_64/boot/vmlinuz-virt"], "a kernel of virt")
	}
	check.Equal(t, "what they can boot", h.entries(), []string{"Alpine Linux 3.24"})
}

// An installer fetches its packages for as long as it takes, and the next image has others.
func TestMachinesFinishInstallingFromTheImageThatTheyBeganWith(t *testing.T) {
	h := start(t)
	got := h.got(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664, From: h.byHand("rocky-9.6.iso", disc.Linux.Image(rockyDVD))})
	h.is(got, models.MediaReady, "")
	first, second := h.files(), maps.Clone(rockyDVD)
	second["BaseOS/repodata/repomd.xml"] = "newer packages"
	next := h.byHand("rocky-9.7.iso", disc.Linux.Image(second))
	menu := seed.Entry(t, h.db, "A menu", func(e *models.BootEntry) {
		e.Kernel, e.Method, e.Script = "", models.MethodScript, "#!ipxe\nkernel {{ base_url }}/media/rocky-9-x86_64/images/pxeboot/vmlinuz\n"
	})
	web10, web9 := h.installs("web10", *got.EntryID), h.installs("web9", menu.ID)
	h.installs("web11", seed.Entry(t, h.db, "Another system").ID)
	// Nothing has been heard of this one for hours.
	h.installs("web12", *got.EntryID, func(i *models.Install) { i.StartedAt = i.StartedAt.Add(-3 * time.Hour) })

	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, &next))
	now := h.waits(got.ID, "web9", "web10")
	h.is(now, models.MediaComing, "")
	check.Equal(t, "how long that takes", now.Progress.Left, time.Duration(0))
	check.Equal(t, "what machines can fetch meanwhile", h.files(), first)
	check.Code(t, h.Delete(h.as("alice"), got.ID), apierr.CodeInUse)
	web9()
	h.waits(got.ID, "web10")

	// Somebody can leave it at what is here.
	check.OK(t, h.Cancel(h.as("alice"), got.ID))
	now = h.now(got.ID)
	h.is(now, models.MediaReady, "")
	check.Equal(t, "it is as it was", []any{now.Origin.From, now.Again, h.files(), h.onItsWay()},
		[]any{"rocky-9.6.iso", (*models.Origin)(nil), first, texts{}})

	// What the boot entries load can change while it waits.
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, &next))
	h.waits(got.ID, "web10")
	own := seed.Entry(t, h.db, "Our Rocky", boots("/media/rocky-9-x86_64/our/vmlinuz"))
	h.is(h.ended(got.ID), models.MediaFailed,
		"The boot entry Our Rocky loads /media/rocky-9-x86_64/our/vmlinuz, and what came has no such file. Change the boot entry first.")
	check.OK(t, h.db.Delete(own).Error)

	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, &next))
	h.waits(got.ID, "web10")
	web10()
	h.is(h.ended(got.ID), models.MediaReady, "")
	check.Equal(t, "what machines can fetch then", h.files()["rocky-9-x86_64/BaseOS/repodata/repomd.xml"], "newer packages")
	check.Contains(t, strings.Join(h.said(), "\n"),
		`a system waits until machines are done that install from what is here of it system="Rocky Linux 9" machines="web9 and web10"`)
}

func TestNothingIsReplacedWhileNobodyCanSayWhoInstalls(t *testing.T) {
	h := start(t)
	var away atomic.Bool
	check.OK(t, h.db.Callback().Query().Before("*").Register("test:away", func(tx *gorm.DB) {
		if away.Load() && tx.Statement.Table == "machines" {
			_ = tx.AddError(testsupport.ErrDatabase)
		}
	}))
	image := h.byHand("tool.iso", []byte("the first"))
	got := h.got(media.Want{System: "other", Name: "A tool", Version: "1", Icon: "memory", Arch: models.ArchX8664, From: image})
	h.is(got, models.MediaReady, "")
	h.byHand("tool.iso", []byte("the second"))
	done := h.installs("web01", *got.EntryID)
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.waits(got.ID, "web01")

	away.Store(true)
	for !strings.Contains(strings.Join(h.said(), "\n"), "the database did not answer for a system that is on its way, and is asked again") {
		time.Sleep(time.Millisecond)
	}
	check.Equal(t, "what machines can fetch meanwhile", h.files(), texts{"a-tool-1-x86_64/image.iso": "the first"})
	away.Store(false)
	h.waits(got.ID, "web01")
	done()
	h.is(h.ended(got.ID), models.MediaReady, "")
	check.Equal(t, "what they can fetch then", h.files(), texts{"a-tool-1-x86_64/image.iso": "the second"})
}

// What a system from its mirror has here is only what a machine starts from. It has that in a few
// seconds.
func TestNobodyIsWaitedForWhoStartedFromTheFilesOfAMirror(t *testing.T) {
	h := start(t)
	got := h.got(debian)
	h.installs("web01", *got.EntryID)
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.is(h.ended(got.ID), models.MediaReady, "")
}

// A large image does not come twice because of something that it has nothing to do with.
func TestAnImageIsKeptUntilTheSystemIsHere(t *testing.T) {
	h := start(t)
	h.mirror.files["/files/ubuntu.iso"] = string(disc.Linux.Image(ubuntuServer))
	own := seed.Entry(t, h.db, "Our Ubuntu", boots("/media/ubuntu-24.04-x86_64/casper/hwe-vmlinuz"))
	from := media.From{Source: models.MediaAddress, What: h.mirror.URL + "/files/ubuntu.iso"}
	got := h.got(media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: from})
	check.Equal(t, "how it is at first", got.State, models.MediaFailed)

	check.OK(t, h.db.Model(own).Update("kernel", "/media/ubuntu-24.04-x86_64/casper/vmlinuz").Error)
	h.mirror.change(func() {})
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.is(h.ended(got.ID), models.MediaReady, "")
	check.Equal(t, "nobody is asked for it again", h.mirror.requests(), []string(nil))
	check.Equal(t, "what machines install from", h.files()["ubuntu-24.04-x86_64/image.iso"], h.mirror.files["/files/ubuntu.iso"])
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})
}

// What came from one address is kept when something else goes wrong, and is not what somebody
// means who gives another.
func TestAnotherAddressIsAsked(t *testing.T) {
	h := start(t)
	arm := texts{".disk/info": `Debian GNU/Linux 13.1.0 "Trixie" - Official arm64 DVD`, "install.a64/vmlinuz": "a kernel for Arm", "install.a64/initrd.gz": "an initrd"}
	h.mirror.files["/files/arm64.iso"], h.mirror.files["/files/amd64.iso"] = string(disc.Linux.Image(arm)), string(disc.Linux.Image(debianDVD))
	at := func(name string) media.From {
		return media.From{Source: models.MediaAddress, What: h.mirror.URL + "/files/" + name}
	}
	h.is(h.got(media.Want{System: "debian", Version: "13", Arch: models.ArchAArch64, From: at("arm64.iso")}), models.MediaReady, "")
	got := h.got(media.Want{System: "debian", Version: "13", Arch: models.ArchX8664, From: at("arm64.iso")})
	h.is(got, models.MediaFailed, "This image is for aarch64, and Debian 13 (aarch64) is here already, or on its way.")

	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, new(at("amd64.iso"))))
	got = h.ended(got.ID)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what machines boot", h.files()["debian-13-x86_64/install.amd/vmlinuz"], "a kernel")
	check.Equal(t, "where it says that is from", got.Origin.From, h.mirror.URL+"/files/amd64.iso")
}

// sending is an image that somebody uploads, a part at a time.
type sending struct {
	parts chan []byte
	fails error        // once there are no more
	may   func() error // whether they may still send it, and nothing when they may

	mu      sync.Mutex
	rest    []byte
	expired chan struct{} // closed once whoever reads has waited for long enough
}

func newSending() *sending { return &sending{parts: make(chan []byte), expired: make(chan struct{})} }

func (s *sending) SetReadDeadline(at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Until(at) <= 0 {
		close(s.expired)
	}
	return nil
}

func (s *sending) Read(buffer []byte) (int, error) {
	if len(s.rest) == 0 {
		select {
		case part, more := <-s.parts:
			if !more && s.fails != nil {
				return 0, s.fails
			}
			if !more {
				return 0, io.EOF
			}
			s.rest = part
		case <-s.expired:
			return 0, os.ErrDeadlineExceeded
		}
	}
	n := copy(buffer, s.rest)
	s.rest = s.rest[n:]
	return n, nil
}

func (s *sending) StillMay(context.Context) error {
	if s.may == nil {
		return nil
	}
	return s.may()
}

func (h *here) announce(want media.Want, name string, bytes int) *media.System {
	h.t.Helper()
	want.From = media.From{Source: models.MediaUpload, What: name, Bytes: int64(bytes)}
	return check.Must[*media.System](h.t)(h.Add(h.as("alice"), want))
}

func TestAnImageIsUploaded(t *testing.T) {
	h := start(t)
	image := disc.Linux.Image(rockyDVD)
	added := h.announce(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664}, `C:\Users\alice\rocky.iso`, len(image))
	check.Equal(t, "where it is from", added.Origin, models.Origin{Source: models.MediaUpload, From: "rocky.iso", By: "alice"})
	check.Equal(t, "how much there is", *added.Progress, media.Progress{All: int64(len(image))})
	answered, first := make(chan struct{}), ""
	h.Store.Flush(func(folder string) error {
		<-answered // Whoever sends it need not wait for the disk.
		first = cmp.Or(first, filepath.Base(folder))
		return nil
	})

	body, sent := newSending(), make(chan error, 1)
	go func() { sent <- h.Receive(h.as("alice"), added.ID, int64(len(image)), body) }()
	body.parts <- image[:6000]
	check.Equal(t, "how far it is", *h.comes(added.ID, 6000).Progress, media.Progress{Came: 6000, All: int64(len(image))})
	// It is only taken from one of them.
	check.Code(t, h.Receive(h.as("ben"), added.ID, 1, newSending()), apierr.CodeConflict)
	body.parts <- image[6000:]
	close(body.parts)
	check.OK(t, <-sent)
	close(answered)
	got := h.ended(added.ID)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what the disk has before anything is made of it", first, "came")
	check.Equal(t, "what is here", len(h.files()), len(rockyDVD))
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})
}

func TestAnUploadThatIsNoGoodLeavesNothing(t *testing.T) {
	h := start(t)
	rocky := media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664}
	image := disc.Linux.Image(rockyDVD)
	send := func(added *media.System, size int, body *sending, parts ...[]byte) error {
		t.Helper()
		go func() {
			defer close(body.parts)
			for _, part := range parts {
				select {
				case body.parts <- part:
				case <-body.expired:
				case <-t.Context().Done():
				}
			}
		}()
		return h.Receive(h.as("alice"), added.ID, int64(size), body)
	}

	broken := newSending()
	broken.fails = io.ErrUnexpectedEOF
	added := h.announce(rocky, "rocky.iso", len(image))
	check.Fails(t, send(added, len(image), broken, image[:9000]), "The upload broke off.")
	got := h.ended(added.ID)
	h.is(got, models.MediaFailed, "The upload broke off.")
	check.Equal(t, "how far it came", []int64{got.Came, got.All}, []int64{9000, int64(len(image))})
	check.Equal(t, "nothing is kept of it", h.onItsWay(), texts{})
	_, err := h.Again(h.as("alice"), added.ID, nil)
	check.Fails(t, err, "Rocky Linux 9 came from somebody’s computer, so somebody has to upload it again.")

	// It can be uploaded once more. This time it is something else than was announced.
	check.Must[*media.System](t)(h.Again(h.as("ben"), added.ID, &media.From{Source: models.MediaUpload, What: "rocky.iso", Bytes: int64(len(image))}))
	check.Fails(t, send(added, 9000, newSending()), "This is not the image that was announced: it has 9 KB, and not ")
	check.Equal(t, "how it is", h.ended(added.ID).State, models.MediaFailed)

	// Then it is no image. Whoever sends it is told that all of it came, as they need not wait for the rest.
	junk := []byte(strings.Repeat("junk", 5000))
	check.Must[*media.System](t)(h.Again(h.as("ben"), added.ID, &media.From{Source: models.MediaUpload, What: "rocky.iso", Bytes: int64(len(junk))}))
	check.OK(t, send(added, len(junk), newSending(), junk))
	h.is(h.ended(added.ID), models.MediaFailed, "This is not an installation image, or it is broken.")
	check.Equal(t, "nothing is kept of that", h.onItsWay(), texts{})
	check.Equal(t, "and nothing is here", h.files(), texts{})
}

func TestAnImageIsNotTakenFromWhoMayNotSendItAnyMore(t *testing.T) {
	h := start(t)
	h.Patience(time.Minute, time.Millisecond)
	image := disc.Linux.Image(rockyDVD)
	id := h.announce(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664}, "rocky.iso", len(image)).ID
	send := func(may func() error) error {
		t.Helper()
		body := newSending()
		body.may = may
		go func() {
			defer close(body.parts)
			body.parts <- image[:6000]
			body.parts <- image[6000:]
		}()
		return h.Receive(h.as("alice"), id, int64(len(image)), body)
	}

	check.Code(t, send(func() error {
		info := check.Must[os.FileInfo](t)(os.Stat(filepath.Join(h.incoming(id), "came", "image")))
		check.Equal(t, "how much a server that stops now would find", info.Size(), int64(6000))
		return apierr.Unauthorized("You are not signed in any more. Sign in again.")
	}), apierr.CodeUnauthorized)
	h.is(h.ended(id), models.MediaFailed, "Whoever uploaded this image may not do that any more, so it was not taken.")
	check.Equal(t, "nothing is kept of it", h.onItsWay(), texts{})

	// A database that does not say is asked again, and nobody has to send all of it once more.
	check.Must[*media.System](t)(h.Again(h.as("alice"), id, &media.From{Source: models.MediaUpload, What: "rocky.iso", Bytes: int64(len(image))}))
	asked := 0
	check.OK(t, send(func() error {
		if asked++; asked < 3 {
			return testsupport.ErrDatabase
		}
		return nil
	}))
	h.is(h.ended(id), models.MediaReady, "")
	check.Equal(t, "how often it was asked", asked, 3)
}

func TestAnUploadThatNobodySendsIsGivenUp(t *testing.T) {
	h := start(t)
	h.Patience(time.Millisecond, time.Millisecond)
	added := h.announce(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664}, "rocky.iso", 5000)
	h.is(h.ended(added.ID), models.MediaFailed,
		"Nothing of the image has come. A proxy in front of this server has to pass it on as it comes, and not only at the end.")
	check.Code(t, h.Receive(t.Context(), added.ID, 5000, newSending()), apierr.CodeConflict)
	check.Code(t, h.Receive(t.Context(), 4711, 5000, newSending()), apierr.CodeConflict)
	from := h.got(debian)
	check.Code(t, h.Receive(t.Context(), from.ID, 5000, newSending()), apierr.CodeConflict)
}

func TestAnUploadCanBeStopped(t *testing.T) {
	h := start(t)
	added := h.announce(media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664}, "rocky.iso", 50_000)
	body, sent := newSending(), make(chan error, 1)
	go func() { sent <- h.Receive(h.as("alice"), added.ID, 50_000, body) }()
	body.parts <- make([]byte, 6000)
	h.comes(added.ID, 6000)
	check.OK(t, h.Cancel(h.as("alice"), added.ID)) // while it waits for what comes next
	check.True(t, "whoever sends it is told", <-sent != nil)
	_, err := h.Get(t.Context(), added.ID)
	check.Code(t, err, apierr.CodeNotFound)
	check.Equal(t, "nothing is left of it", h.onItsWay(), texts{})
}
