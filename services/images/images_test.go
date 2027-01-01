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
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// open opens an image that a test has made.
func open(t testing.TB, image []byte) images.Tree {
	t.Helper()
	return openPath(t, disc.Write(t, image))
}

func openPath(t testing.TB, path string) images.Tree {
	t.Helper()
	tree := check.Must[images.Tree](t)(images.Open(path))
	t.Cleanup(func() { _ = tree.Close() })
	return tree
}

// unpacked is a folder with these files, which is what is left of an image after unpacking.
func unpacked(t testing.TB, files map[string]string) string {
	t.Helper()
	top := t.TempDir()
	for name, body := range files {
		full := filepath.Join(top, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			check.OK(t, os.MkdirAll(full, 0o750))
			continue
		}
		check.OK(t, os.MkdirAll(filepath.Dir(full), 0o750))
		check.OK(t, os.WriteFile(full, []byte(body), 0o600))
	}
	return top
}

// trees is the same files in each of the three kinds of tree.
func trees(t testing.TB, files map[string]string) map[string]images.Tree {
	t.Helper()
	return map[string]images.Tree{
		"an image of Linux":   open(t, disc.Linux.Image(files)),
		"an image of Windows": open(t, disc.Windows.Image(files)),
		"a folder":            openPath(t, unpacked(t, files)),
	}
}

func read(t testing.TB, tree images.Tree, name string) string {
	t.Helper()
	file := check.Must[images.File](t)(tree.Open(name))
	defer func() { check.OK(t, file.Close()) }()
	return string(check.Must[[]byte](t)(io.ReadAll(file)))
}

// everything is all files of a tree by path, and its folders with a slash at the end.
func everything(t testing.TB, tree images.Tree) map[string]string {
	t.Helper()
	all := map[string]string{}
	var walk func(string)
	walk = func(folder string) {
		for _, e := range check.Must[[]images.Entry](t)(tree.List(folder)) {
			name := path.Join(folder, e.Name)
			if e.Folder {
				all[name+"/"] = ""
				walk(name)
				continue
			}
			all[name] = read(t, tree, name)
			check.Equal(t, "the size of "+name, e.Size, int64(len(all[name])))
		}
	}
	walk("")
	return all
}

// withFolders is these files together with the folders that they are in.
func withFolders(files map[string]string) map[string]string {
	all := maps.Clone(files)
	for name := range files {
		for dir := path.Dir(strings.TrimSuffix(name, "/")); dir != "."; dir = path.Dir(dir) {
			all[dir+"/"] = ""
		}
	}
	return all
}

// counted is so many bytes that say where they are.
func counted(size int) string {
	var b strings.Builder
	for n := 0; b.Len() < size; n += 8 {
		b.WriteString(string([]byte{byte(n >> 16), byte(n >> 8), byte(n), '-', '-', '-', '-', '\n'}))
	}
	return b.String()[:size]
}

var sample = map[string]string{
	"README":                       "hello",
	".treeinfo":                    "[general]\n",
	"nothing":                      "",
	"nothing in here/":             "",
	"boot/one block":               counted(2048),
	"boot/a byte less":             counted(2047),
	"boot/a byte more":             counted(2049),
	"boot/many blocks":             counted(30_001),
	"a/folder/in/a/folder/deep.gz": "deep",
	"naïve.txt":                    "letters of one byte",
	"日本語/ファイル.txt":                 "letters of two",
}

func TestATreeHasWhatIsInTheImage(t *testing.T) {
	t.Parallel()
	want := withFolders(sample)
	for name, image := range map[string][]byte{
		"Rock Ridge and Joliet":        disc.Linux.Image(sample),
		"Rock Ridge":                   disc.ISO{RockRidge: true}.Image(sample),
		"Rock Ridge with its long PX":  disc.ISO{RockRidge: true, LongPX: true}.Image(sample),
		"Joliet":                       disc.ISO{Joliet: true}.Image(sample),
		"ISO 9660 in pieces":           disc.ISO{RockRidge: true, Joliet: true, Extent: 4096}.Image(sample),
		"UDF":                          disc.Windows.Image(sample),
		"UDF with later entries":       disc.UDF{Extended: true}.Image(sample),
		"UDF with long places":         disc.UDF{Long: true, Extent: 4096}.Image(sample),
		"UDF with files in entries":    disc.UDF{Inside: true}.Image(sample),
		"UDF with files in both kinds": disc.UDF{Inside: true, Extended: true}.Image(sample),
		"UDF in pieces":                disc.UDF{Extent: 4096}.Image(sample),
		"UDF with places in a chain":   disc.UDF{Extent: 2048, Places: 3}.Image(sample),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check.Equal(t, "what is in it", everything(t, open(t, image)), want)
		})
	}
	t.Run("a folder", func(t *testing.T) {
		t.Parallel()
		check.Equal(t, "what is in it", everything(t, openPath(t, unpacked(t, sample))), want)
	})
}

func TestAFileIsReadFromAnyPlaceInIt(t *testing.T) {
	t.Parallel()
	body := counted(20_000)
	files := map[string]string{"file": body}
	all := trees(t, files)
	all["an image with the file in pieces"] = open(t, disc.ISO{RockRidge: true, Extent: 4096}.Image(files))
	all["a UDF image with the file in pieces"] = open(t, disc.UDF{Extent: 2048}.Image(files))
	for name, tree := range all {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file := check.Must[images.File](t)(tree.Open("file"))
			defer func() { check.OK(t, file.Close()) }()

			part := make([]byte, 100)
			for _, at := range []int64{0, 1, 2047, 4000, 4096, 8191, 19_900} {
				n, err := file.ReadAt(part, at)
				check.OK(t, err)
				check.Equal(t, "a part of it", string(part[:n]), body[at:at+100])
			}
			n, err := file.ReadAt(part, 19_950)
			check.True(t, "the end was reached", errors.Is(err, io.EOF))
			check.Equal(t, "what is left", string(part[:n]), body[19_950:])
			_, err = file.ReadAt(part, 20_000)
			check.True(t, "there is nothing after the end", errors.Is(err, io.EOF))

			seek := func(by int64, from int) string {
				check.Must[int64](t)(file.Seek(by, from))
				_, err := io.ReadFull(file, part[:10])
				check.OK(t, err)
				return string(part[:10])
			}
			check.Equal(t, "from the start", seek(4090, io.SeekStart), body[4090:4100])
			check.Equal(t, "from there", seek(-5, io.SeekCurrent), body[4095:4105])
			check.Equal(t, "from the end", seek(-10, io.SeekEnd), body[19_990:])
			check.Equal(t, "how long it is", check.Must[int64](t)(file.Seek(0, io.SeekEnd)), int64(20_000))
			_, err = file.Seek(-1, io.SeekStart)
			check.True(t, "there is nothing before the start", err != nil)
		})
	}
}

func TestANameIsFoundHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	for name, tree := range trees(t, map[string]string{"bootmgr": "the loader", "Boot/BCD": "the store"}) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, called := range []string{
				"Boot/BCD", "boot/bcd", "BOOT/bcd", "/Boot/BCD", "./Boot//BCD", `boot\bcd`, "Boot/../Boot/BCD", "/../../boot/BCD",
			} {
				check.Equal(t, called, read(t, tree, called), "the store")
			}
			check.Equal(t, "what is above the top", read(t, tree, "../../bootmgr"), "the loader")

			list := func(called string) []images.Entry {
				all := check.Must[[]images.Entry](t)(tree.List(called))
				for i := range all {
					all[i].Place = 0 // which only some of them say
				}
				return all
			}
			for _, called := range []string{"", "/", ".", "./", "..", `\`, "Boot/.."} {
				check.Equal(t, "the top by the name of "+called, list(called), []images.Entry{{Name: "Boot", Folder: true}, {Name: "bootmgr", Size: 10}})
			}
			check.Equal(t, "a folder in another case", list("BOOT"), []images.Entry{{Name: "BCD", Size: 9}})
		})
	}
}

func TestWhatIsNotThereIsNotFound(t *testing.T) {
	t.Parallel()
	for name, tree := range trees(t, map[string]string{"bootmgr": "the loader", "Boot/BCD": "the store"}) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, called := range []string{
				"", "/", "Boot", "boot/", "gone.txt", "boot/gone", "gone/bcd", "bootmgr/under a file", "../boot/bcd/..", "boot/bcd\x00", strings.Repeat("x", 300),
			} {
				_, err := tree.Open(called)
				check.True(t, "there is no file called "+called, errors.Is(err, fs.ErrNotExist))
			}
			for _, called := range []string{"gone", "bootmgr", "boot/bcd", "bootmgr/under a file", "\x00"} {
				_, err := tree.List(called)
				check.True(t, "there is no folder called "+called, errors.Is(err, fs.ErrNotExist))
			}
		})
	}
}

func TestOfTwoNamesThatDifferInCaseEachIsFound(t *testing.T) {
	t.Parallel()
	for name, image := range map[string][]byte{
		"Rock Ridge": disc.Linux.Image(map[string]string{"readme": "small", "README": "large"}),
		"UDF":        disc.Windows.Image(map[string]string{"readme": "small", "README": "large"}),
	} {
		tree := open(t, image)
		check.Equal(t, name, read(t, tree, "readme"), "small")
		check.Equal(t, name, read(t, tree, "README"), "large")
		check.Equal(t, name+", neither of the two", read(t, tree, "Readme"), "large")
	}
}

func TestATreeIsReadByManyAtOnce(t *testing.T) {
	t.Parallel()
	for name, tree := range trees(t, sample) {
		var readers sync.WaitGroup
		for range 8 {
			readers.Go(func() {
				for _, called := range slices.Sorted(maps.Keys(sample)) {
					if !strings.HasSuffix(called, "/") {
						check.Equal(t, name+": "+called, read(t, tree, called), sample[called])
					}
				}
			})
		}
		readers.Wait()
	}
}

func TestAnImageThatGetsShorterWhileItIsReadIsNoticed(t *testing.T) {
	t.Parallel()
	for name, image := range map[string][]byte{
		"ISO 9660": disc.Linux.Image(map[string]string{"file": counted(100_000)}),
		"UDF":      disc.Windows.Image(map[string]string{"file": counted(100_000)}),
	} {
		path := disc.Write(t, image)
		file := check.Must[images.File](t)(openPath(t, path).Open("file"))
		check.OK(t, os.Truncate(path, int64(len(image)-50_000)))
		_, err := io.ReadAll(file)
		check.True(t, name+": it does not look like the end of the file", err != nil)
		check.Fails(t, err, "the image ends too early")
	}
}

func TestNothingIsOpenedInATreeThatWasClosed(t *testing.T) {
	t.Parallel()
	for name, tree := range trees(t, map[string]string{"folder/file": "hello"}) {
		check.OK(t, tree.Close())
		_, err := tree.List("folder")
		check.True(t, name+" is closed", errors.Is(err, fs.ErrClosed))
	}
}

func TestWhatIsNoImageIsRefused(t *testing.T) {
	t.Parallel()
	_, err := images.Open(filepath.Join(t.TempDir(), "gone.iso"))
	check.True(t, "there is no such file", errors.Is(err, fs.ErrNotExist))
	_, err = images.Open(os.DevNull)
	check.Code(t, err, apierr.CodeInvalid)

	half := disc.Linux.Image(sample)[:17*2048+1000]
	cleared := disc.Linux.Image(sample)
	clear(cleared[16*2048 : 20*2048])
	for name, image := range map[string][]byte{
		"nothing": nil, "a kilobyte": make([]byte, 1024), "zeros": make([]byte, 40<<10),
		"the beginning of one": half, "one without its beginning": cleared,
		"a text": []byte(strings.Repeat("This is a text and no image. ", 4000)),
	} {
		_, err := images.Open(disc.Write(t, image))
		check.Equal(t, name, apierr.Message(err), "This is not an installation image, or it is broken.")
	}
}

func TestAnImageWithVeryManyFilesIsRead(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for _, folder := range []string{"one", "two", "three"} {
		for n := range 9000 {
			files[path.Join(folder, strings.Repeat("x", n%50), strings.Repeat("y", n/50))] = ""
		}
	}
	for name := range files {
		if strings.Count(name, "/") < 2 {
			delete(files, name)
		}
	}
	at := disc.Write(t, disc.ISO{RockRidge: true}.Image(files))
	tree := openPath(t, at)
	for range 2 {
		found := 0
		for _, folder := range []string{"one", "two", "three"} {
			for _, e := range check.Must[[]images.Entry](t)(tree.List(folder)) {
				found += len(check.Must[[]images.Entry](t)(tree.List(path.Join(folder, e.Name))))
			}
		}
		check.Equal(t, "how many were found", found, len(files))
	}

	check.OK(t, os.Truncate(at, 0))
	_, err := tree.List("three")
	check.OK(t, err) // the last ones are kept
	_, err = tree.List("one")
	check.Fails(t, err, "the image ends too early") // and not all of them for ever
}
