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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type texts = map[string]string

func TestASystemComesFromItsMirrorReadyToBoot(t *testing.T) {
	h := start(t)
	answers := seed.Template(t, h.db, "debian-preseed")
	halfway, goOn := h.mirror.holds()

	added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
	check.Equal(t, "what it is called", []string{added.Name, added.Slug, added.Icon}, []string{"Debian 13", "debian-13-x86_64", "debian"})
	halfway()
	now := h.comes(added.ID, 1000)
	h.is(now, models.MediaComing, "")
	check.Equal(t, "how far it is", *now.Progress, media.Progress{Came: 1000, All: 2020})
	check.Equal(t, "what machines can fetch of it", h.files(), texts{})
	check.Equal(t, "what they can boot", h.entries(), []string{})
	goOn()

	got := h.ended(added.ID)
	h.is(got, models.MediaReady, "")
	check.True(t, "it is no longer on its way", got.Progress == nil && got.EndedAt != nil)
	check.Equal(t, "where it is from", got.Origin, models.Origin{Source: models.MediaMirror, From: h.mirror.URL + "/debian/amd64", By: "alice"})
	check.Equal(t, "how much it is", []any{got.Files, got.Bytes, got.Note}, []any{2, int64(2020), "A machine needs Secure Boot off to start it."})
	check.Equal(t, "what machines can fetch", h.files(), texts{
		"debian-13-x86_64/boot/vmlinuz": kernel, "debian-13-x86_64/boot/initrd.gz": initrd,
	})
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})

	entry := h.entry(got.EntryID)
	check.Equal(t, "its boot entry", []any{entry.Name, entry.Icon, entry.Arch, entry.Method}, []any{"Debian 13", "debian", models.ArchX8664, models.MethodLinux})
	check.Equal(t, "what that loads", []any{entry.Kernel, entry.Initrds}, []any{"/media/debian-13-x86_64/boot/vmlinuz", []string{"/media/debian-13-x86_64/boot/initrd.gz"}})
	check.Equal(t, "what its kernel is told", entry.Cmdline, "auto=true priority=critical url={{ autoinstall_url }} {{ debian_network_args }}")
	check.Equal(t, "its variables", entry.Variables, texts{"suite": "trixie"})
	check.True(t, "its answer file", entry.TemplateID != nil && *entry.TemplateID == answers.ID)
	check.Equal(t, "the log", h.said(), []string{
		`a system is on its way system="Debian 13" from="mirror ` + h.mirror.URL + `/debian/amd64" by=alice`,
		`a boot entry was added boot_entry="Debian 13" by=alice`, `a system is here system="Debian 13" by=alice`,
	})
}

func TestTheFilesOfASystemCanBeInsideOfOne(t *testing.T) {
	h := start(t)
	from := media.From{Source: models.MediaMirror}
	ubuntu := h.got(media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: from})
	leap := h.got(media.Want{System: "opensuse", Version: "16.1", Arch: models.ArchX8664, From: from})
	h.is(ubuntu, models.MediaReady, "")
	h.is(leap, models.MediaReady, "")
	check.Equal(t, "what machines can fetch", h.files(), texts{
		"ubuntu-24.04-x86_64/boot/vmlinuz": "the kernel of Ubuntu", "ubuntu-24.04-x86_64/boot/initrd": "the initrd of Ubuntu",
		"opensuse-16.1-x86_64/boot/linux": "the kernel of Leap", "opensuse-16.1-x86_64/boot/initrd": "the initrd of Leap",
		"opensuse-16.1-x86_64/LiveOS/squashfs.img": "all of it", "opensuse-16.1-x86_64/boot/shim.efi": "the shim of Leap",
	})
	check.Equal(t, "what they are called", []string{ubuntu.Name, leap.Name}, []string{"Ubuntu Server 24.04", "openSUSE Leap 16.1"})
	check.Equal(t, "how much each is", []int64{ubuntu.Bytes, leap.Bytes}, []int64{40, 61})
	check.Equal(t, "what there is to know of them", []string{ubuntu.Note, leap.Note},
		[]string{"A machine needs about 10 GB of memory to install it. A machine needs Secure Boot off to start it.", ""})
	check.Equal(t, "what is left beside them", h.onItsWay(), texts{})
	check.Contains(t, h.entry(leap.EntryID).Cmdline, "root=live:{{ base_url }}/media/opensuse-16.1-x86_64/LiveOS/squashfs.img ")
	check.True(t, "there is no answer file for it here", h.entry(leap.EntryID).TemplateID == nil)
	check.Equal(t, "what vouches for the kernel of each", []string{h.entry(ubuntu.EntryID).Shim, h.entry(leap.EntryID).Shim},
		[]string{"", "/media/opensuse-16.1-x86_64/boot/shim.efi"})
}

func TestWhatIsWrongInsideOfOneIsFetchedAnewTheNextTime(t *testing.T) {
	h := start(t)
	good := h.mirror.files["/ubuntu.tar.gz"]
	h.mirror.files["/ubuntu.tar.gz"] = good[:len(good)-30]
	want := media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: media.From{Source: models.MediaMirror}}
	got := h.got(want)
	h.is(got, models.MediaFailed, "The archive is not whole, or it is no .tar.gz.")
	check.Equal(t, "what is kept of it", h.onItsWay(), texts{})
	check.Equal(t, "how much it says that is", got.Came, int64(0))

	h.mirror.change(func() { h.mirror.files["/ubuntu.tar.gz"] = good })
	check.Must[*media.System](t)(h.Again(h.as("ben"), got.ID, nil))
	h.is(h.ended(got.ID), models.MediaReady, "")
}

func TestAMirrorThatLacksAFileLeavesNothing(t *testing.T) {
	h := start(t)
	delete(h.mirror.files, "/debian/amd64/initrd.gz")
	got := h.got(debian)
	h.is(got, models.MediaFailed, "127.0.0.1 does not have this file: /debian/amd64/initrd.gz")
	check.Equal(t, "what the mirror was asked for", h.mirror.requests(), []string{"HEAD /debian/amd64/initrd.gz"})
	check.Equal(t, "what machines can fetch", h.files(), texts{})
	check.Equal(t, "what they can boot", h.entries(), []string{})
	check.True(t, "it says when that was", got.EndedAt != nil && got.Progress == nil)

	h.mirror.change(func() { h.mirror.files["/debian/amd64/initrd.gz"] = initrd })
	again := check.Must[*media.System](t)(h.Again(h.as("ben"), got.ID, nil))
	h.is(again, models.MediaComing, "")
	got = h.ended(got.ID)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "who got it in the end", got.Origin.By, "ben")
	check.Equal(t, "what machines can boot", h.entries(), []string{"Debian 13"})
}

func TestAFetchThatBrokeOffGoesOnFromThere(t *testing.T) {
	h := start(t)
	h.mirror.cut = 1500
	got := h.got(debian)
	h.is(got, models.MediaFailed, "The other side closed the connection.")
	check.Equal(t, "how far it came", []int64{got.Came, got.All}, []int64{1500, 2020})

	h.mirror.change(func() { h.mirror.cut = 0 })
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.is(h.ended(got.ID), models.MediaReady, "")
	check.Equal(t, "what the mirror was asked for", h.mirror.requests(), []string{
		"HEAD /debian/amd64/initrd.gz", "HEAD /debian/amd64/linux", "GET /debian/amd64/initrd.gz bytes=1500-", "GET /debian/amd64/linux",
	})
	check.Equal(t, "the initrd", h.files()["debian-13-x86_64/boot/initrd.gz"], initrd)
}

func TestAMirrorNeedNotSayHowLargeAnythingIs(t *testing.T) {
	h := start(t)
	h.mirror.vague = true
	got := h.got(debian)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "how much came, and of how much", []int64{got.Bytes, got.Came, got.All}, []int64{2020, 2020, 0})
}

func TestASystemIsGotOnce(t *testing.T) {
	h := start(t)
	halfway, goOn := h.mirror.holds()
	added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
	halfway()
	refused := func(err error, words string) {
		t.Helper()
		check.Code(t, err, apierr.CodeConflict)
		check.Fails(t, err, words)
	}
	_, err := h.Add(h.as("ben"), debian)
	refused(err, "Debian 13 is on its way already.")
	_, err = h.Again(h.as("ben"), added.ID, nil)
	refused(err, "Debian 13 is on its way already.")
	goOn()
	h.is(h.ended(added.ID), models.MediaReady, "")
	_, err = h.Add(h.as("ben"), debian)
	refused(err, "Debian 13 is here already.")

	arm := debian
	arm.Arch = models.ArchAArch64
	got := h.got(arm)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "for other machines it is another one", []string{got.Name, got.Slug}, []string{"Debian 13 (aarch64)", "debian-13-aarch64"})
	check.Equal(t, "what machines can boot", h.entries(), []string{"Debian 13", "Debian 13 (aarch64)"})
}

func TestOneThatNeverGotHereCanBeAskedForOnceMore(t *testing.T) {
	h := start(t)
	good := h.mirror.files["/debian/amd64/linux"]
	delete(h.mirror.files, "/debian/amd64/linux")
	first := h.got(debian)
	h.is(first, models.MediaFailed, "127.0.0.1 does not have this file: /debian/amd64/linux")
	h.mirror.change(func() { h.mirror.files["/debian/amd64/linux"] = good })
	second := h.got(debian)
	h.is(second, models.MediaReady, "")
	check.Equal(t, "it is the same one", second.ID, first.ID)

	// So can one whose files somebody has deleted.
	check.OK(t, os.RemoveAll(filepath.Join(h.data, "media", "debian-13-x86_64")))
	h.is(h.now(first.ID), models.MediaFailed, "Its files are no longer on this server.")
	check.Equal(t, "how much is there of it", h.now(first.ID).Files, 0)
	h.is(h.got(debian), models.MediaReady, "")
	check.Equal(t, "what machines can boot", h.entries(), []string{"Debian 13"})
}

func TestMachinesBootTheOldOneUntilTheNewOneIsThere(t *testing.T) {
	h := start(t)
	got := h.got(debian)
	entry := *got.EntryID
	const file = "debian-13-x86_64/boot/vmlinuz"
	h.mirror.change(func() { h.mirror.files["/debian/amd64/linux"] = "a newer kernel" })
	halfway, goOn := h.mirror.holds()
	check.Must[*media.System](t)(h.Again(h.as("ben"), got.ID, nil))
	halfway()
	now := h.now(got.ID)
	h.is(now, models.MediaComing, "")
	check.Equal(t, "what is here meanwhile", []any{now.Files, now.Origin.By, now.Coming().By}, []any{2, "alice", "ben"})
	check.Equal(t, "what machines fetch", h.files()[file], kernel)
	goOn()
	got = h.ended(got.ID)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what they fetch then", h.files()[file], "a newer kernel")
	check.Equal(t, "who got it, and which boot entry it has", []any{got.Origin.By, got.Again, *got.EntryID}, []any{"ben", (*models.Origin)(nil), entry})
	check.Equal(t, "what machines can boot", h.entries(), []string{"Debian 13"})

	// If it does not get here, the one that is here stays. Somebody can leave it at that.
	h.mirror.change(func() { h.mirror.cut = 5 })
	check.Must[*media.System](t)(h.Again(h.as("ben"), got.ID, nil))
	got = h.ended(got.ID)
	h.is(got, models.MediaFailed, "The other side closed the connection.")
	check.Equal(t, "what machines fetch still", []any{h.files()[file], got.Files}, []any{"a newer kernel", 2})
	check.OK(t, h.Cancel(h.as("ben"), got.ID))
	got = h.now(got.ID)
	h.is(got, models.MediaReady, "")
	check.True(t, "nothing says that it did not get here", got.Again == nil)
	check.Equal(t, "and what came is deleted", h.onItsWay(), texts{})
}

func TestABootEntryThatBootsTheseFilesIsKept(t *testing.T) {
	h := start(t)
	own := seed.Entry(t, h.db, "Our Debian", func(e *models.BootEntry) {
		e.Kernel, e.Initrds = "/media/Debian-13-x86_64/boot/vmlinuz", []string{"/media/debian-13-x86_64/boot/initrd.gz"}
	})
	got := h.got(debian)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "the one that boots it", *got.EntryID, own.ID)
	check.Equal(t, "what machines can boot", h.entries(), []string{"Our Debian"})
}

// Boot entries can be here before the system is, out of another server or the hand of somebody.
func TestABootEntryThatWantsOtherFilesIsNamed(t *testing.T) {
	h := start(t)
	own := seed.Entry(t, h.db, "Our Debian", boots("/media/debian-13-x86_64/install.amd/vmlinuz"))
	got := h.got(debian)
	h.is(got, models.MediaFailed, "The boot entry Our Debian loads /media/debian-13-x86_64/install.amd/vmlinuz, and what came has no such file. Change the boot entry first.")
	check.Equal(t, "what is here", []any{h.files(), h.entries()}, []any{texts{}, []string{"Our Debian"}})
	check.Equal(t, "what is kept of it, each with where it is from", len(h.onItsWay()), 4)

	check.OK(t, h.db.Model(own).Update("kernel", "/media/debian-13-x86_64/boot/vmlinuz").Error)
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	got = h.ended(got.ID)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what boots it", *got.EntryID, own.ID)
}

func TestABootEntryGetsANameThatIsFree(t *testing.T) {
	h := start(t)
	seed.Entry(t, h.db, "debian 13", func(e *models.BootEntry) { e.Kernel = "http://10.20.0.9/media/debian-13-x86_64/vmlinuz" })
	seed.Entry(t, h.db, "Debian-13-2", func(e *models.BootEntry) { e.Kernel = "/media/another/vmlinuz" })
	got := h.got(debian)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what machines can boot", h.entries(), []string{"debian 13", "Debian-13-2", "Debian 13 (3)"})
	check.Equal(t, "the one that boots it", h.entry(got.EntryID).Name, "Debian 13 (3)")
}

func TestABootEntryThatCannotBeMadeIsSaid(t *testing.T) {
	h := start(t)
	over := filepath.Join(h.data, "catalogue.yaml")
	text := strings.ReplaceAll(string(check.Must[[]byte](t)(os.ReadFile(over))), "suite: trixie", `"a b": trixie`)
	check.OK(t, os.WriteFile(over, []byte(text), 0o600))
	h.reload()
	got := h.got(debian)
	check.Equal(t, "how it is", got.State, models.MediaFailed)
	check.Contains(t, got.Reason, "Its boot entry can’t be made. variables: ")
	check.Equal(t, "what machines can fetch", h.files(), texts{})
}

func TestWithoutBootloadersInTheCatalogueNobodyCanGetThem(t *testing.T) {
	h := start(t)
	check.OK(t, os.WriteFile(filepath.Join(h.data, "catalogue.yaml"), []byte("families: [{id: ipxe, hidden: true}]"), 0o600))
	h.reload()
	_, err := h.AddBootloaders(h.as("alice"))
	check.Fails(t, err, "The catalogue of this server has no bootloaders.")
	check.Equal(t, "who publishes them", len(h.LoaderHosts()), 0)
}

func TestWhatSomebodyWantsIsLookedAt(t *testing.T) {
	h := start(t)
	put(t, filepath.Join(h.data, "iso"), texts{"tool.iso": "an image", ".hidden.iso": "x"})
	other := func(change func(*media.Want)) media.Want {
		w := media.Want{
			System: "other", Name: "GhostBSD", Version: "25.01", Arch: models.ArchX8664, Icon: "other",
			From: media.From{Source: models.MediaAddress, What: "https://files.example.net/ghost.iso"},
		}
		change(&w)
		return w
	}
	for _, c := range []struct {
		want        media.Want
		field, says string
	}{
		{media.Want{System: "beos"}, "system", "does not know this system"},
		{media.Want{System: "ipxe", Version: "current", Arch: models.ArchX8664, From: debian.From}, "system", "does not know this system"},
		{media.Want{System: "debian", Version: "3"}, "version", "does not know this version of Debian"},
		{media.Want{System: "debian", Version: "13", Arch: "arm"}, "arch", "for this architecture"},
		{media.Want{System: "debian", Version: "13", Arch: models.ArchX8664}, "source", "mirror, upload, address or server"},
		{media.Want{System: "rhel", Version: "10", Arch: models.ArchX8664, From: debian.From}, "source", "no mirror"},
		{other(func(w *media.Want) { w.From = debian.From }), "source", "no mirror"},
		{other(func(w *media.Want) { w.Name = " " }), "name", "It needs a name"},
		{other(func(w *media.Want) { w.Name = "日本語" }), "name", "a letter from A to Z"},
		{other(func(w *media.Want) { w.Name = "!!!" }), "name", "a letter from A to Z"},
		{other(func(w *media.Want) { w.Name = "a\x07b" }), "name", "cannot be seen"},
		{other(func(w *media.Want) { w.Name = strings.Repeat("a", 220) }), "name", "too long"},
		{other(func(w *media.Want) { w.Version = " " }), "version", "Say which version"},
		{other(func(w *media.Want) { w.Version = "…" }), "version", "a letter from A to Z"},
		{other(func(w *media.Want) { w.Version = strings.Repeat("1", 65) }), "version", "64 characters"},
		{other(func(w *media.Want) { w.Arch = "sparc" }), "arch", "does not know this architecture"},
		{other(func(w *media.Want) { w.Icon = "beos" }), "icon", "no such icon"},
		{other(func(w *media.Want) { w.From.What = "" }), "from", "Say where it is"},
		{other(func(w *media.Want) { w.From.What = "ftp://a/b.iso" }), "from", "the whole address"},
		{other(func(w *media.Want) { w.From = media.From{Source: models.MediaUpload, What: "a.iso"} }), "bytes", "how large"},
		{other(func(w *media.Want) { w.From = media.From{Source: models.MediaServer, What: "none.iso"} }), "from", "no image on this server"},
		{other(func(w *media.Want) { w.From = media.From{Source: models.MediaServer, What: ".hidden.iso"} }), "from", "no image on this server"},
		{other(func(w *media.Want) { w.From = media.From{Source: models.MediaServer, What: "../catalogue.yaml"} }), "from", "no image on this server"},
	} {
		_, err := h.Add(h.as("alice"), c.want)
		check.Field(t, err, c.field, c.says)
	}
	_, err := h.Add(h.as("alice"), other(func(w *media.Want) { w.Name, w.Version, w.Icon, w.From.What = "", "", "x", "" }))
	check.Equal(t, "all of it is said at once", len(apierr.FieldsOf(err)), 4)
	check.Equal(t, "what there is after that", len(check.Must[[]media.System](t)(h.List(t.Context()))), 0)
}

func TestWhatCanBeGot(t *testing.T) {
	h := start(t)
	answers := seed.Template(t, h.db, "web-preseed", func(file *models.Template) { file.Starter = "debian-preseed" })
	all := check.Must[[]media.Offer](t)(h.Offers(t.Context()))
	var mirrors, images []string
	icons := texts{}
	for _, o := range all {
		icons[o.ID] = o.Icon
		if o.Mirror {
			mirrors = append(mirrors, o.ID)
		} else {
			images = append(images, o.ID)
		}
		check.True(t, o.ID+" has an icon that a page can draw", strings.Contains(" "+strings.Join(entries.Icons, " ")+" ", " "+o.Icon+" "))
	}
	check.Equal(t, "from mirrors", mirrors, []string{"debian", "ubuntu", "rocky", "almalinux", "centos-stream", "centos", "fedora", "opensuse", "alpine", "arch"})
	check.Equal(t, "from images", images, []string{"windows-server", "windows", "rhel", "other"})
	check.Equal(t, "the logos of others", []string{icons["centos-stream"], icons["windows-server"], icons["other"], icons["rocky"]}, []string{"centos", "windows", "other", "rocky"})

	newest := all[0].Releases[0]
	check.Equal(t, "the newest Debian", []any{newest.Version, newest.Name, newest.Codename, newest.Ended}, []any{"13", "Debian 13", "Trixie", false})
	check.Equal(t, "its answer file", []any{newest.Answers.ID, newest.Answers.Name}, []any{answers.ID, "web-preseed"})
	check.Equal(t, "what it is for", newest.Arches, []media.Build{{models.ArchX8664, "127.0.0.1", 53_000_000}, {models.ArchAArch64, "127.0.0.1", 0}})
	var jammy media.Release
	for _, r := range all[1].Releases {
		if r.Version == "22.04" {
			jammy = r
		}
	}
	check.Equal(t, "one that has ended", []any{jammy.Ended, jammy.EndOfLife.Format(time.DateOnly), newest.EndOfLife.IsZero()}, []any{true, "2000-06-01", true})
	ubuntu := all[1].Releases[1]
	check.Equal(t, "one whose answer file is not here", []any{ubuntu.Name, ubuntu.Answers}, []any{"Ubuntu Server 24.04", (*models.Template)(nil)})
	arch := all[9].Releases[0]
	check.Equal(t, "one that is always the newest", []string{arch.Version, arch.Name}, []string{"rolling", "Arch Linux"})
}

func TestTheBootloadersComeByThemselves(t *testing.T) {
	h := start(t)
	put(t, filepath.Join(h.data, "media", "ipxe"), texts{"snponly.efi": "an old one", "embedded.ipxe": "somebody’s own"})
	check.True(t, "nobody has got them", check.Must[*media.System](t)(h.Loaders(t.Context())) == nil)
	check.Equal(t, "who publishes them", h.LoaderHosts(), []string{"127.0.0.1"})
	added := check.Must[*media.System](t)(h.AddBootloaders(h.as("alice")))
	h.Wait(added.ID)
	got := check.Must[*media.System](t)(h.Loaders(t.Context()))
	h.is(got, models.MediaReady, "")
	want := texts{"ipxe/undionly.kpxe": "for a BIOS", "ipxe/snponly.efi": "for UEFI", "ipxe/wimboot": "for Windows", "ipxe/embedded.ipxe": "somebody’s own"}
	check.Equal(t, "what machines can fetch", h.files(), want)
	check.Equal(t, "how much that is without what is somebody’s own", []any{got.Files, got.Bytes}, []any{3, int64(29)})
	check.Equal(t, "nothing boots into them", h.entries(), []string{})
	check.Equal(t, "they are no system", len(check.Must[[]media.System](t)(h.List(t.Context()))), 0)
	for _, err := range []error{h.Delete(t.Context(), got.ID), h.Cancel(t.Context(), got.ID)} {
		check.Code(t, err, apierr.CodeNotFound)
	}

	// They can be got again at any time. What is here stays until each is there.
	h.mirror.change(func() {
		h.mirror.files["/ipxe/undionly.kpxe"] = "a newer one"
		delete(h.mirror.files, "/elsewhere/wimboot")
	})
	check.Must[*media.System](t)(h.AddBootloaders(h.as("alice")))
	h.Wait(got.ID)
	h.is(check.Must[*media.System](t)(h.Loaders(t.Context())), models.MediaFailed, "127.0.0.1 does not have this file: /elsewhere/wimboot")
	check.Equal(t, "what machines can fetch then", h.files(), want)
	h.mirror.change(func() { h.mirror.files["/elsewhere/wimboot"] = "a newer one" })
	check.Must[*media.System](t)(h.AddBootloaders(h.as("alice")))
	h.Wait(got.ID)
	want["ipxe/undionly.kpxe"], want["ipxe/wimboot"] = "a newer one", "a newer one"
	check.Equal(t, "and in the end", h.files(), want)

	// Another system may be called what their folder is.
	put(t, filepath.Join(h.data, "iso"), texts{"ipxe.iso": "an image"})
	other := h.got(media.Want{System: "other", Name: "ipxe", Version: "1", Arch: models.ArchX8664, Icon: "shell", From: media.From{Source: models.MediaServer, What: "ipxe.iso"}})
	h.is(other, models.MediaReady, "")
	check.Equal(t, "it has a folder of its own", other.Slug, "ipxe-1-x86_64")
}
