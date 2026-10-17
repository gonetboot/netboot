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
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// put writes files to a folder.
func put(t *testing.T, folder string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		file := filepath.Join(folder, name)
		check.OK(t, os.MkdirAll(filepath.Dir(file), 0o750))
		check.OK(t, os.WriteFile(file, []byte(body), 0o600))
	}
}

// below is all files of a folder, by their names from there.
func below(t *testing.T, folder string) map[string]string {
	t.Helper()
	files := map[string]string{}
	check.OK(t, filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		name, err := filepath.Rel(folder, path)
		body, readErr := os.ReadFile(path)
		files[filepath.ToSlash(name)] = string(body)
		return errors.Join(err, readErr)
	}))
	return files
}

func newStore(t *testing.T) (store *media.Store, folder string) {
	t.Helper()
	folder = t.TempDir()
	return check.Must[*media.Store](t)(media.OpenStore(folder, "")), folder
}

func TestOnlyWhatIsInTheFolderIsFetched(t *testing.T) {
	t.Parallel()
	store, data := newStore(t)
	put(t, data, map[string]string{
		"media/windows/Boot/BCD": "a BCD", "media/windows/.treeinfo": "a treeinfo", "netboot.db": "the database", "media-of-others/a": "theirs",
	})
	if runtime.GOOS != "windows" {
		check.OK(t, os.Symlink(filepath.Join(data, "netboot.db"), filepath.Join(data, "media", "link")))
	}
	for name, want := range map[string]string{
		"windows/Boot/BCD": "a BCD", "/windows/Boot/BCD": "a BCD", "windows/boot/bcd": "a BCD", `windows\Boot\BCD`: "a BCD",
		"../../windows/boot/../boot/bcd": "a BCD", "windows/.treeinfo": "a treeinfo",
	} {
		file, err := store.Open(name)
		check.OK(t, err)
		body := check.Must[[]byte](t)(io.ReadAll(file))
		check.OK(t, file.Close())
		check.Equal(t, name, string(body), want)
	}
	for _, name := range []string{
		"", "/", "windows", "windows/", "windows/Boot", "windows/none", "none/none", "windows/Boot/BCD/more",
		"../netboot.db", `..\netboot.db`, "windows/../../netboot.db", "../media-of-others/a", filepath.Join(data, "netboot.db"),
	} {
		_, err := store.Open(name)
		check.True(t, name+" is not there", errors.Is(err, fs.ErrNotExist))
	}
	_, err := store.Open("link")
	check.True(t, "a link leads nowhere else", err != nil)
}

func TestWhatAnImageOfWindowsCanInstall(t *testing.T) {
	t.Parallel()
	store, data := newStore(t)
	wim := disc.WIM(disc.WindowsServer)
	put(t, filepath.Join(data, "media"), map[string]string{
		"server/Sources/BOOT.WIM": "PE", "server/Sources/INSTALL.WIM": wim, "server/boot/bcd": "a BCD",
		"flat/boot.wim": "PE", "flat/sources/install.esd": wim,
		"bare/sources/boot.wim": "PE", "broken/sources/boot.wim": "PE", "broken/sources/install.wim": "no image",
	})
	for _, file := range []string{"/media/server/sources/boot.wim", "/media/Server/Sources/Boot.wim", "/media/flat/boot.wim"} {
		editions, err := store.Editions(file)
		check.OK(t, err)
		check.Equal(t, file, len(editions), 4)
	}
	for _, file := range []string{
		"", "/media/bare/sources/boot.wim", "/media/gone/sources/boot.wim", "/media/server/sources", "/media/server/sources/gone.wim",
		"http://10.20.0.5/media/server/sources/boot.wim", "server/sources/boot.wim", "/media/../server/none/boot.wim",
	} {
		editions, err := store.Editions(file)
		check.OK(t, err)
		check.Equal(t, file, editions, []images.Edition(nil))
	}
	_, err := store.Editions("/media/broken/sources/boot.wim")
	check.Fails(t, err, "install.wim")
}

func TestTheDriversOfAnImageOfWindows(t *testing.T) {
	t.Parallel()
	store, data := newStore(t)
	put(t, filepath.Join(data, "media"), map[string]string{
		"server/sources/boot.wim": disc.WIMOf(1, map[string]string{"Windows/INF/": ""}), "server/sources/install.wim": disc.WIMOf(0, map[string]string{"Windows/": ""}),
	})
	_, err := store.NetworkDrivers("/media/server/sources/boot.wim", 2)
	check.Fails(t, err, "it has no image 2")
	archive, err := store.NetworkDrivers("http://10.20.0.9/server/sources/boot.wim", 1)
	check.OK(t, err)
	check.Equal(t, "of an image that is somewhere else", archive, []byte(nil))
}

func TestTheImagesThatSomebodyHasPutHere(t *testing.T) {
	t.Parallel()
	store, data := newStore(t)
	iso := filepath.Join(data, "iso")
	put(t, iso, map[string]string{"old.iso": "1", "new.iso": "22", ".new.iso.part": "3", "folder/inside.iso": "4"})
	yesterday := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	check.OK(t, os.Chtimes(filepath.Join(iso, "old.iso"), yesterday, yesterday))
	if runtime.GOOS != "windows" {
		check.OK(t, os.Symlink("old.iso", filepath.Join(iso, "link.iso")))
	}
	all := check.Must[[]media.Image](t)(store.Images())
	check.Equal(t, "how many there are", len(all), 2)
	check.Equal(t, "the newest", []any{all[0].Name, all[0].Bytes}, []any{"new.iso", int64(2)})
	check.Equal(t, "the other one", []any{all[1].Name, all[1].At.Equal(yesterday)}, []any{"old.iso", true})

	check.OK(t, os.RemoveAll(iso))
	check.Equal(t, "those in a folder that has gone", check.Must[[]media.Image](t)(store.Images()), []media.Image(nil))
	check.OK(t, os.WriteFile(iso, nil, 0o600))
	_, err := store.Images()
	check.True(t, "a file is no folder", err != nil)
}

func TestTheFoldersAreMadeWhenTheyAreNotThere(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	data, elsewhere := filepath.Join(folder, "new", "data"), filepath.Join(folder, "images")
	store := check.Must[*media.Store](t)(media.OpenStore(data, elsewhere))
	check.Equal(t, "where images are put by hand", []string{store.Data, store.ByHand}, []string{data, elsewhere})
	_, err := os.Stat(elsewhere)
	check.True(t, "that is for somebody else to make", errors.Is(err, fs.ErrNotExist))
	_, err = os.Stat(filepath.Join(data, "iso"))
	check.True(t, "and the usual one is not made then", errors.Is(err, fs.ErrNotExist))

	check.OK(t, os.WriteFile(elsewhere, nil, 0o600))
	_, err = media.OpenStore(elsewhere, "")
	check.Fails(t, err, "images")
}

func TestWhichBootloadersAreMissing(t *testing.T) {
	t.Parallel()
	store, data := newStore(t)
	missing := func() (first, windows []string) {
		for _, b := range store.Bootloaders() {
			switch {
			case b.Here:
			case b.Windows:
				windows = append(windows, b.File)
			default:
				first = append(first, b.File)
			}
		}
		return first, windows
	}
	first, windows := missing()
	check.Equal(t, "of a new server", []int{len(first), len(windows)}, []int{7, 2})
	put(t, filepath.Join(data, "media", "ipxe"), map[string]string{
		"undionly.kpxe": "x", "snponly-shim.efi": "x", "snponly.efi": "x", "snponly-arm64.efi": "x", "snponly-i386.efi": "", "wimboot": "x",
	})
	first, windows = missing()
	check.Equal(t, "an empty file is none", first, []string{"ipxe/snponly-arm64-shim.efi", "ipxe/snponly-i386.efi", "ipxe/snponly-arm32.efi"})
	check.Equal(t, "for Windows", windows, []string{"ipxe/wimboot.arm64"})
}

func TestTheDiskIsAsked(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	disk := check.Must[media.Disk](t)(store.Disk())
	check.True(t, "it has room, and is no larger than it is", disk.Free > 0 && disk.Free <= disk.All)
	check.OK(t, os.RemoveAll(store.Data))
	_, err := store.Disk()
	check.True(t, "there is none", err != nil)
}

func TestBytesInWords(t *testing.T) {
	t.Parallel()
	for bytes, want := range map[int64]string{
		0: "0 bytes", 999: "999 bytes", 1000: "1 KB", 6_000_000: "6 MB", 9_940_000: "9.9 MB", 9_960_000: "10 MB", 84_300_000: "84 MB",
		999_600_000: "1 GB", 5_600_000_000: "5.6 GB", 492_000_000_000: "492 GB", 1_400_000_000_000: "1.4 TB", 5_000_000_000_000_000: "5000 TB",
	} {
		check.Equal(t, "so many bytes", media.Amount(bytes), want)
	}
}

func TestHowLongTheRestTakes(t *testing.T) {
	t.Parallel()
	const mb = 1_000_000
	now := time.Now()
	after := func(seconds float64) time.Time { return now.Add(time.Duration(seconds * float64(time.Second))) }
	var p media.Pace
	check.Equal(t, "of what has not begun", p.Left(now, 0, 100*mb), time.Duration(0))

	// The first 60 MB were here before, and say nothing of how fast the rest comes.
	p.Add(now, 60*mb)
	check.Equal(t, "too soon to tell", p.Left(after(2), 62*mb, 100*mb), time.Duration(0))
	for s := range 10 {
		p.Add(after(float64(s)/2), int64(60+s)*mb)
	}
	check.Equal(t, "at 2 MB a second", p.Left(after(5), 70*mb, 100*mb), 15*time.Second)
	check.Equal(t, "nothing is left", p.Left(after(5), 100*mb, 100*mb), time.Duration(0))
	check.Equal(t, "nobody knows how much there is", p.Left(after(5), 70*mb, 0), time.Duration(0))

	// It gets ten times slower, which counts for all of it half a minute later.
	for s := 5; s <= 60; s++ {
		p.Add(after(float64(s)), 70*mb+int64(s-5)*mb/5)
	}
	check.Equal(t, "at 0.2 MB a second", p.Left(after(60), 81*mb, 100*mb).Round(time.Second), 95*time.Second)
	check.True(t, "and longer still when nothing comes", p.Left(after(90), 81*mb, 100*mb) > 150*time.Second)

	var stuck media.Pace
	stuck.Add(now, 5)
	check.Equal(t, "nothing came at all", stuck.Left(after(60), 5, 100), time.Duration(0))
}
