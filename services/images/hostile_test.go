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
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// survive goes through an image that may be broken in any way. It has to come to an end, no
// name may lead elsewhere, and what is listed has to be as large as it is said to be.
func survive(t testing.TB, file string) {
	t.Helper()
	tree, err := images.Open(file)
	if err != nil {
		return
	}
	defer func() { check.OK(t, tree.Close()) }()
	images.Detect(tree)

	left := 300 // files and folders. There may be no end to them
	part := make([]byte, 5000)
	var walk func(folder string, deep int)
	walk = func(folder string, deep int) {
		list, err := tree.List(folder)
		if err != nil || deep > 6 {
			return
		}
		seen := map[string]bool{}
		for _, e := range list {
			if left--; left < 0 {
				return
			}
			if e.Name == "" || e.Name == "." || e.Name == ".." || strings.ContainsAny(e.Name, "/\\\x00") {
				t.Errorf("a file is called %q", e.Name)
			}
			name := path.Join(folder, e.Name)
			if e.Folder {
				walk(name, deep+1)
				continue
			}
			if seen[e.Name] {
				continue // the first of the two is what is opened
			}
			seen[e.Name] = true
			file, err := tree.Open(name)
			if err != nil {
				continue
			}
			size, err := file.Seek(0, io.SeekEnd)
			if err != nil || size != e.Size {
				t.Errorf("%q has %d bytes, and not %d: %v", name, size, e.Size, err)
			}
			for _, at := range []int64{0, size / 2, size - 10} {
				if _, err := file.ReadAt(part, max(at, 0)); err != nil && !errors.Is(err, io.EOF) {
					t.Errorf("%q cannot be read at %d: %v", name, at, err)
				}
			}
			_ = file.Close()
		}
	}
	walk("", 0)
}

// breakable is an image on the disk that can have something else in one place for a while.
type breakable struct {
	image []byte
	file  *os.File
}

func newBreakable(t testing.TB, image []byte) *breakable {
	t.Helper()
	file := check.Must[*os.File](t)(os.OpenFile(disc.Write(t, image), os.O_RDWR, 0))
	t.Cleanup(func() { _ = file.Close() })
	return &breakable{image, file}
}

func (b *breakable) survives(t testing.TB, at int, with []byte) {
	t.Helper()
	with = with[:min(len(with), len(b.image)-at)]
	_, err := b.file.WriteAt(with, int64(at))
	check.OK(t, err)
	survive(t, b.file.Name())
	_, err = b.file.WriteAt(b.image[at:at+len(with)], int64(at))
	check.OK(t, err)
}

// everyKind is an image of each kind, with little in it.
func everyKind() map[string][]byte {
	files := map[string]string{
		".disk/info": `Debian GNU/Linux 13.1.0 "Trixie"`, "boot/bcd": counted(5000), "sources/boot.wim": "x",
		"sources/install.wim": disc.WIM(disc.WindowsServer)[:600], strings.Repeat("a long name ", 18): "",
	}
	links := map[string]string{"link": "boot"}
	return map[string][]byte{
		"Rock Ridge and Joliet": disc.ISO{RockRidge: true, Joliet: true, Links: links, Extent: 2048}.Image(files),
		"Joliet":                disc.ISO{Joliet: true}.Image(files),
		"UDF":                   disc.UDF{Links: links, Extent: 2048, Places: 2}.Image(files),
		"UDF in its other form": disc.UDF{Extended: true, Long: true, Inside: true}.Image(files),
	}
}

func TestAnImageIsBrokenInAnyPlaceAndSurvived(t *testing.T) {
	t.Parallel()
	for name, image := range everyKind() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBreakable(t, image)
			for at := 0; at < len(image); at += 2048 {
				block := image[at:min(at+2048, len(image))]
				if len(bytes.Trim(block, "\x00")) == 0 {
					continue
				}
				for _, with := range []byte{0x00, 0x01, 0xFF} {
					b.survives(t, at, bytes.Repeat([]byte{with}, 2048))
				}
				for word := 0; word < len(block); word += 4 {
					if !bytes.Equal(block[word:word+4], []byte{0, 0, 0, 0}) {
						b.survives(t, at+word, []byte{0xF0, 0xFF, 0xFF, 0xFF})
					}
				}
			}
		})
	}
}

func TestAnImageIsCutShortInAnyPlaceAndSurvived(t *testing.T) {
	t.Parallel()
	for name, image := range everyKind() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBreakable(t, image)
			for size := len(image) - 1; size > 15*2048; size -= 1024 {
				check.OK(t, b.file.Truncate(int64(size)))
				survive(t, b.file.Name())
			}
		})
	}
}

func TestAFolderThatIsInItselfIsRead(t *testing.T) {
	t.Parallel()
	files := map[string]string{"file": "hello"}
	for name, image := range map[string][]byte{
		"ISO 9660": disc.ISO{RockRidge: true, Loop: "again"}.Image(files), "UDF": disc.UDF{Loop: "again"}.Image(files),
	} {
		survive(t, disc.Write(t, image))
		tree := open(t, image)
		check.Equal(t, name, read(t, tree, strings.Repeat("again/", 100)+"file"), "hello")
	}
}

func TestAFolderLetsNothingOut(t *testing.T) {
	t.Parallel()
	top := unpacked(t, map[string]string{"outside": "secret", "tree/file": "hello", "tree/folder/file": "hello too"})
	in := func(name string) string { return filepath.Join(top, "tree", name) }
	check.OK(t, os.Symlink("../outside", in("out")))
	check.OK(t, os.Symlink(top, in("whole")))
	check.OK(t, os.Symlink("folder", in("folder too")))

	tree := openPath(t, in(""))
	check.Equal(t, "what is in it, without the links", everything(t, tree), map[string]string{
		"file": "hello", "folder/": "", "folder/file": "hello too",
	})
	for _, name := range []string{"out", "OUT", "whole/outside", "../outside", "../../outside", `..\outside`} {
		_, err := tree.Open(name)
		check.True(t, name+" is not opened", err != nil)
	}
	check.Equal(t, "a link that stays inside", read(t, tree, "folder too/file"), "hello too")
}

func TestAFolderThatMayNotBeReadIsNotSaidToBeMissing(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root may read everything")
	}
	top := unpacked(t, map[string]string{"closed/file": "hello", "secret": "hello"})
	check.OK(t, os.Chmod(filepath.Join(top, "secret"), 0))
	check.OK(t, os.Chmod(filepath.Join(top, "closed"), 0))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(top, "closed"), 0o700) })
	tree := openPath(t, top)
	_, err := tree.Open("closed/file")
	check.True(t, "a file in it", errors.Is(err, fs.ErrPermission))
	_, err = tree.List("closed")
	check.True(t, "what is in it", errors.Is(err, fs.ErrPermission))
	_, err = tree.Open("secret")
	check.True(t, "a file by itself", errors.Is(err, fs.ErrPermission))
	for _, name := range []string{"closed", "secret"} {
		_, err = images.Open(filepath.Join(top, name))
		check.True(t, name+" as an image", errors.Is(err, fs.ErrPermission))
	}
}
