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
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/fetch"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

func TestWhatWasOnItsWayGoesOnAfterAStop(t *testing.T) {
	h := start(t)
	stop := h.runs()
	halfway, goOn := h.mirror.holds()
	added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
	halfway()
	h.comes(added.ID, 1000)
	stop() // which waits until nothing is written any more
	goOn()
	h.is(h.now(added.ID), models.MediaComing, "")
	late := check.Must[*media.System](t)(h.Add(h.as("ben"), media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: debian.From}))
	h.is(h.now(late.ID), models.MediaComing, "")

	put(t, filepath.Join(h.data, "incoming"), texts{"99999999999/came/image": "of something that nobody waits for", "x/y": "z"})
	h.reload()
	check.Equal(t, "nothing comes yet", *h.now(late.ID).Progress, media.Progress{})
	stop = h.runs()
	for _, id := range []uint64{added.ID, late.ID} {
		for h.now(id).State == models.MediaComing {
			h.Wait(id)
		}
		h.Wait(id) // Its row says that it is here before what it came with is put away.
		h.is(h.now(id), models.MediaReady, "")
	}
	check.True(t, "from where it was", slices.Contains(h.mirror.requests(), "GET /debian/amd64/initrd.gz bytes=1000-"))
	check.Equal(t, "whose it is", h.now(added.ID).Origin.By, "alice")
	check.Equal(t, "what nobody waits for is deleted", h.onItsWay(), texts{})
	stop()
}

// A page says that a system is here a moment before all that it came with is put away.
func TestWhatIsGotAgainAtOnceIsLeftAloneByTheLastTime(t *testing.T) {
	h := start(t)
	here, rest := make(chan struct{}), make(chan struct{})
	var first sync.Once
	check.OK(t, h.db.Callback().Update().After("*").Register("test:here", func(tx *gorm.DB) {
		if row, ok := tx.Statement.Dest.(*models.Media); ok && row.State == models.MediaReady {
			first.Do(func() {
				close(here)
				<-rest
			})
		}
	}))
	added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
	<-here
	halfway, goOn := h.mirror.holds()
	again := make(chan error, 1)
	go func() {
		_, err := h.Again(h.as("ben"), added.ID, nil)
		again <- err
	}()
	for h.now(added.ID).State != models.MediaComing {
		time.Sleep(time.Millisecond)
	}
	close(rest)
	halfway()
	check.OK(t, <-again)
	goOn()
	got := h.ended(added.ID)
	h.is(got, models.MediaReady, "")
	check.Equal(t, "who got it in the end", got.Origin.By, "ben")
	check.Equal(t, "what machines can fetch", len(h.files()), 2)
}

// row has the database say of a system that it is on its way.
func (h *here) row(system, version string, from media.From, change func(*models.Media)) uint64 {
	h.t.Helper()
	row := &models.Media{
		Name: system + " " + version, Slug: system + "-" + version + "-x86_64", System: system, Version: version, Arch: models.ArchX8664, Icon: "other",
		Origin: models.Origin{Source: from.Source, From: from.What, By: "alice"}, State: models.MediaComing, StartedAt: db.Now(),
	}
	change(row)
	check.OK(h.t, h.db.Create(row).Error)
	return row.ID
}

func TestWhatCannotGoOnSaysWhy(t *testing.T) {
	h := start(t)
	asItIs := func(*models.Media) {}
	why := map[uint64]string{
		h.row("debian", "3", debian.From, asItIs):                                              "debian 3 is no longer among the systems that this server knows.",
		h.row("rhel", "10", debian.From, asItIs):                                               "rhel 10 has no mirror any more that a server may fetch from.",
		h.row("rocky", "9", media.From{Source: models.MediaServer, What: "rocky.iso"}, asItIs): "rocky.iso is no longer on this server.",
	}
	stop := h.runs()
	for id, reason := range why {
		for h.now(id).State == models.MediaComing {
			h.Wait(id)
		}
		h.is(h.now(id), models.MediaFailed, reason)
	}
	stop()
}

func TestAStopBetweenTwoFoldersLosesNeither(t *testing.T) {
	h := start(t)
	here := func(row *models.Media) { row.Files, row.State = 1, models.MediaReady }
	id := h.row("debian", "12", debian.From, here)
	again := h.row("windows", "11", media.From{Source: models.MediaUpload, What: "w.iso"}, func(row *models.Media) {
		here(row)
		row.State, row.Again = models.MediaComing, &models.Origin{Source: models.MediaUpload, From: "w.iso"}
	})
	put(t, h.incoming(id), texts{"before/vmlinuz": "a kernel"})
	put(t, h.incoming(again), texts{"before/bootmgr": "a", "made/bootmgr": "b"})
	stop := h.runs()
	for h.now(again).State == models.MediaComing {
		h.Wait(again)
	}
	h.is(h.now(id), models.MediaReady, "")
	h.is(h.now(again), models.MediaFailed, "This server was stopped while the image was uploaded.")
	check.Equal(t, "what machines can fetch", h.files(), texts{"debian-12-x86_64/vmlinuz": "a kernel", "windows-11-x86_64/bootmgr": "a"})
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})
	stop()
}

func TestAnUploadDoesNotOutliveAStop(t *testing.T) {
	h := start(t)
	stop := h.runs()
	image := disc.Linux.Image(rockyDVD)
	rocky := media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664}
	added := h.announce(rocky, "rocky.iso", len(image))
	body, sent := newSending(), make(chan error, 1)
	go func() { sent <- h.Receive(h.as("alice"), added.ID, int64(len(image)), body) }()
	body.parts <- image[:6000]
	h.comes(added.ID, 6000)
	stop()
	check.Fails(t, <-sent, "this server stops")

	h.reload()
	stop = h.runs()
	for h.now(added.ID).State == models.MediaComing {
		h.Wait(added.ID)
	}
	h.is(h.now(added.ID), models.MediaFailed, "This server was stopped while the image was uploaded.")
	check.Equal(t, "nothing is kept of it", h.onItsWay(), texts{})
	stop()

	// If all of it was here, nobody has to send it again.
	came := filepath.Join(h.incoming(added.ID), "came")
	check.OK(t, os.MkdirAll(came, 0o750))
	check.OK(t, os.WriteFile(filepath.Join(came, "image"), image, 0o600))
	check.OK(t, h.db.Model(&models.Media{ID: added.ID}).Updates(map[string]any{"state": models.MediaComing, "reason": ""}).Error)
	h.reload()
	stop = h.runs()
	for h.now(added.ID).State == models.MediaComing {
		h.Wait(added.ID)
	}
	h.is(h.now(added.ID), models.MediaReady, "")
	stop()
}

// The server can stop while an image waits for machines that install. Nobody has to send it again
// after that.
func TestWhatWaitsForMachinesGoesOnAfterAStop(t *testing.T) {
	h := start(t)
	stop := h.runs()
	image := string(disc.Linux.Image(ubuntuServer))
	got := h.got(media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: h.byHand("ubuntu.iso", []byte(image))})
	h.is(got, models.MediaReady, "")
	done := h.installs("web01", *got.EntryID)

	newer := maps.Clone(ubuntuServer)
	newer["casper/a.squashfs"] = "the rest, but newer"
	next := string(disc.Linux.Image(newer))
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, &media.From{Source: models.MediaUpload, What: "newer.iso", Bytes: int64(len(next))}))
	body := newSending()
	go func() {
		body.parts <- []byte(next)
		close(body.parts)
	}()
	check.OK(t, h.Receive(h.as("alice"), got.ID, int64(len(next)), body))
	h.waits(got.ID, "web01")
	stop()
	h.is(h.now(got.ID), models.MediaComing, "")
	check.Equal(t, "what machines install from", h.files()["ubuntu-24.04-x86_64/image.iso"], image)

	h.reload()
	stop = h.runs()
	for h.now(got.ID).Progress.WaitingFor == nil {
		time.Sleep(time.Millisecond)
	}
	done()
	h.is(h.ended(got.ID), models.MediaReady, "")
	check.Equal(t, "what they install from then", h.files()["ubuntu-24.04-x86_64/image.iso"], next)
	check.Equal(t, "what is left beside it", h.onItsWay(), texts{})
	stop()
}

func TestThereHasToBeRoomOnTheDisk(t *testing.T) {
	h := start(t)
	const gb = 1_000_000_000
	free := int64(0)
	h.Store.Room(func(string) (int64, int64, error) { return free, 500 * gb, nil })
	refused := func(want media.Want, words string) {
		t.Helper()
		_, err := h.Add(h.as("alice"), want)
		check.Code(t, err, apierr.CodeInvalid)
		check.Fails(t, err, words)
	}
	windows := media.Want{System: "windows", Version: "11", Arch: models.ArchX8664, From: media.From{Source: models.MediaUpload, What: "w.iso", Bytes: 6 * gb}}
	refused(debian, "The disk of this server is full.")
	free = gb + 52_000_000 // of which one GB is left alone
	refused(debian, "There is not enough room on this server’s disk. This takes 53 MB, and there is room for 52 MB.")
	free = 12 * gb
	refused(windows, "This takes 12 GB, and there is room for 11 GB.") // as its files are taken out of it
	windows.System, windows.Name, windows.Icon = "other", "A tool", "other"
	check.OK(t, h.Cancel(h.as("alice"), check.Must[*media.System](t)(h.Add(h.as("alice"), windows)).ID))

	h.Store.Room(func(string) (int64, int64, error) { return 3_000_000_000, 40 * gb, nil }) // a small disk has less to spare
	h.is(h.got(debian), models.MediaReady, "")
	h.Store.Room(func(string) (int64, int64, error) { return 0, 0, errors.New("nobody knows") })
	arm := debian
	arm.Arch = models.ArchAArch64
	h.is(h.got(arm), models.MediaReady, "")
}

func TestADiskThatGetsFullIsSaidAndWhatCameIsKept(t *testing.T) {
	h := start(t)
	h.mirror.files["/files/rocky.iso"] = string(disc.Linux.Image(rockyDVD))
	rocky := media.Want{System: "rocky", Version: "9", Arch: models.ArchX8664, From: media.From{Source: models.MediaAddress, What: h.mirror.URL + "/files/rocky.iso"}}
	size := int64(len(h.mirror.files["/files/rocky.iso"]))

	h.mirror.cut = 5000
	h.Store.Room(func(string) (int64, int64, error) { return 50, 1, nil })
	got := h.got(rocky)
	check.Equal(t, "how it is", got.State, models.MediaFailed)
	check.Contains(t, got.Reason, "There is not enough room on this server’s disk.")
	check.Equal(t, "how much of the disk it takes", check.Must[int64](t)(h.Taken(t.Context())), got.Came)

	// It is full by the time that the image is here.
	image := filepath.Join(h.incoming(got.ID), "came", "image")
	h.mirror.change(func() { h.mirror.cut = 0 })
	h.Store.Room(func(string) (int64, int64, error) {
		if fetch.Whole(rocky.From.What, image) {
			return 0, 1, nil
		}
		return 10 * size, 1, nil
	})
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	got = h.ended(got.ID)
	h.is(got, models.MediaFailed, "The disk of this server is full.")
	check.True(t, "the image is kept", string(check.Must[[]byte](t)(os.ReadFile(image))) == h.mirror.files["/files/rocky.iso"])
	check.Equal(t, "and what was made of it is not", len(h.onItsWay()), 2)
	check.Equal(t, "how much of the disk that takes", check.Must[int64](t)(h.Taken(t.Context())), size)

	h.Store.Room(func(string) (int64, int64, error) { return 0, 1, nil })
	_, err := h.Again(h.as("alice"), got.ID, nil)
	check.Fails(t, err, "The disk of this server is full.")
	h.Store.Room(func(string) (int64, int64, error) { return 10 * size, 1, nil })
	h.mirror.change(func() {})
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.is(h.ended(got.ID), models.MediaReady, "")
	check.Equal(t, "nobody is asked for it again", h.mirror.requests(), []string(nil))
	check.Equal(t, "how much is taken by what is here", check.Must[int64](t)(h.Taken(t.Context())), h.now(got.ID).Bytes)
}

// The power can fail as soon as a page says that something is here. What is only in the memory
// then is lost, and nobody finds that out before a machine does.
func TestWhatIsHereIsOnTheDisk(t *testing.T) {
	h := start(t)
	var asked []string
	var written []texts
	var disk error
	h.Store.Flush(func(folder string) error {
		asked, written = append(asked, check.Must[string](t)(filepath.Rel(h.data, folder))), append(written, below(t, folder))
		var coming int64
		check.OK(t, h.db.Model(&models.Media{}).Where("state = ?", models.MediaComing).Count(&coming).Error)
		check.Equal(t, "how many are not here until then", coming, int64(1))
		return disk
	})
	got := h.got(debian)
	h.is(got, models.MediaReady, "")
	all := texts{"boot/vmlinuz": kernel, "boot/initrd.gz": initrd}
	check.Equal(t, "what the disk has by then", written, []texts{all, all})
	check.Equal(t, "at first, and in the end", asked, []string{filepath.Join("incoming", strconv.FormatUint(got.ID, 10), "made"), filepath.Join("media", got.Slug)})

	written = nil
	h.Wait(check.Must[*media.System](t)(h.AddBootloaders(h.as("alice"))).ID)
	all = texts{"undionly.kpxe": "for a BIOS", "snponly.efi": "for UEFI", "wimboot": "for Windows"}
	check.Equal(t, "it has the bootloaders too", written, []texts{all, all})

	h.mirror.change(func() { h.mirror.files["/debian/amd64/linux"] = "a newer kernel" })
	disk = errors.New("an I/O error")
	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.is(h.ended(got.ID), models.MediaFailed, "Something went wrong on this server. Its log says what.")
	check.Equal(t, "what machines boot still", h.files()["debian-13-x86_64/boot/vmlinuz"], kernel)
}

func TestTheDiskSaysWhatItCouldNotWriteDown(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	put(t, folder, texts{"a/b/kernel": "a kernel", "initrd": "an initrd"})
	check.OK(t, media.WriteDown(folder))
	check.True(t, "a folder that is not there", media.WriteDown(filepath.Join(folder, "none")) != nil)
}

func TestTheDiskSaysThatItIsFull(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("it says so in another way there")
	}
	check.Equal(t, "what somebody is told", media.Reason(&os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}), "The disk of this server is full.")
}

func TestHowMuchOfTheDiskIsTaken(t *testing.T) {
	h := start(t)
	check.Equal(t, "by nothing", check.Must[int64](t)(h.Taken(t.Context())), int64(0))
	got := h.got(debian)
	halfway, goOn := h.mirror.holds()
	check.Must[*media.System](t)(h.Again(h.as("ben"), got.ID, nil))
	halfway()
	h.comes(got.ID, 1000)
	check.Equal(t, "by what is here and what came so far", check.Must[int64](t)(h.Taken(t.Context())), int64(2020+1000))
	goOn()
	h.Wait(got.ID)
	check.OK(t, os.RemoveAll(filepath.Join(h.data, "media", "debian-13-x86_64")))
	check.Equal(t, "by files that are gone", check.Must[int64](t)(h.Taken(t.Context())), int64(0))
}

func TestHowManyAreHere(t *testing.T) {
	h := start(t)
	count := func(when string, n int) {
		t.Helper()
		check.Equal(t, "how many are here "+when, check.Must[int](t)(h.Count(t.Context())), n)
	}
	h.Wait(check.Must[*media.System](t)(h.AddBootloaders(h.as("alice"))).ID)
	halfway, goOn := h.mirror.holds()
	got := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
	halfway()
	count("while the first is on its way", 0)
	goOn()
	h.Wait(got.ID)
	count("once it came", 1)
	check.OK(t, os.RemoveAll(filepath.Join(h.data, "media", got.Slug)))
	count("when somebody has deleted its files", 0)
}

func TestAFaultOfTheDatabaseIsSaid(t *testing.T) {
	h := start(t)
	faults := testsupport.FaultsIn(t, h.db)
	var added *media.System
	faults.Each(t, func() (err error) {
		added, err = h.Add(h.as("alice"), debian)
		return err
	})
	id := added.ID
	h.is(h.ended(id), models.MediaReady, "")
	for _, look := range []func() error{
		func() error { _, err := h.List(t.Context()); return err },
		func() error { _, err := h.Get(t.Context(), id); return err },
		func() error { _, err := h.Offers(t.Context()); return err },
		func() error { _, err := h.Loaders(t.Context()); return err },
		func() error { _, err := h.Taken(t.Context()); return err },
		func() error { _, err := h.Count(t.Context()); return err },
	} {
		faults.Each(t, look)
	}

	// Getting it again and leaving it at that has nothing to do with a fault of the mirror.
	halfway, goOn := h.mirror.holds()
	faults.Each(t, func() error { _, err := h.Again(h.as("alice"), id, nil); return err })
	halfway()
	faults.Each(t, func() error { return h.Cancel(h.as("alice"), id) })
	goOn()
	h.is(h.now(id), models.MediaReady, "")

	faults.Each(t, func() error {
		err := h.Delete(h.as("alice"), id)
		if err != nil {
			check.Equal(t, "its files stay", len(h.files()), 2)
		}
		return err
	})
	check.Equal(t, "nothing is left", []any{h.files(), h.onItsWay(), h.entries()}, []any{texts{}, texts{}, []string{}})
}

func TestWhatCameIsNotLostWhenTheDatabaseIsAway(t *testing.T) {
	h := start(t)
	faults := testsupport.FaultsIn(t, h.db)
	halfway, goOn := h.mirror.holds()
	for n := 1; ; n++ {
		added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
		halfway()
		faults.At(n) // from here on it is only the job that asks for anything
		h.mirror.change(func() { h.mirror.hold = nil })
		goOn()
		h.Wait(added.ID)
		failed := faults.Off()
		h.is(h.now(added.ID), models.MediaReady, "")
		check.Equal(t, "what machines can boot", h.entries(), []string{"Debian 13"})
		check.OK(t, h.Delete(h.as("alice"), added.ID))
		if !failed {
			break
		}
		halfway, goOn = h.mirror.holds()
	}

	// So is why something did not get here.
	delete(h.mirror.files, "/debian/amd64/linux")
	h.mirror.change(func() {})
	added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
	h.is(h.ended(added.ID), models.MediaFailed, "127.0.0.1 does not have this file: /debian/amd64/linux")
	check.OK(t, h.db.Migrator().RenameTable("media", "gone"))
	check.True(t, "it says so", len(h.said()) > 0)
	check.OK(t, h.db.Migrator().RenameTable("gone", "media"))
}

func TestTheServerWaitsForItsDatabase(t *testing.T) {
	h := start(t)
	id := h.row("debian", "13", debian.From, func(*models.Media) {})
	testsupport.FaultsIn(t, h.db).At(1)
	stop := h.runs()
	for !strings.Contains(strings.Join(h.said(), "\n"), "the database did not say which systems were on their way, and is asked again") {
		time.Sleep(time.Millisecond)
	}
	for h.now(id).State == models.MediaComing {
		h.Wait(id)
	}
	h.is(h.now(id), models.MediaReady, "")
	stop()
}
