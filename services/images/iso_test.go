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
	"encoding/binary"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// changed is an image with something in it replaced, wherever it is.
func changed(t testing.TB, image []byte, old, by string) []byte {
	t.Helper()
	check.Equal(t, "how long the two are", len(by), len(old))
	check.True(t, "the image has it", bytes.Contains(image, []byte(old)))
	return bytes.ReplaceAll(image, []byte(old), []byte(by))
}

// topOf is where the top folder of an image is, by its first descriptor.
func topOf(image []byte) int { return int(binary.LittleEndian.Uint32(image[16*2048+158:])) * 2048 }

func names(t testing.TB, tree images.Tree, folder string) string {
	t.Helper()
	var list []string
	for _, e := range check.Must[[]images.Entry](t)(tree.List(folder)) {
		list = append(list, e.Name)
	}
	return strings.Join(list, " ")
}

func TestLongNamesAreReadWhole(t *testing.T) {
	t.Parallel()
	// One of each length around where a name goes on in another part, and in another place.
	files := map[string]string{}
	for _, length := range []int{64, 65, 100, 119, 120, 121, 150, 190, 200, 239, 240, 241, 250} {
		files["packages/"+strings.Repeat("0123456789", 25)[:length-4]+".zst"] = "a package"
	}
	want := withFolders(files)
	for name, image := range map[string][]byte{
		"Rock Ridge before Joliet, which cuts them": disc.Linux.Image(files),
		"UDF": disc.Windows.Image(files),
	} {
		check.Equal(t, name, everything(t, open(t, image)), want)
	}
}

func TestPlainISOHasNamesInCapitals(t *testing.T) {
	t.Parallel()
	tree := open(t, disc.ISO{}.Image(map[string]string{"readme": "no end", "boot/kernel.gz": "an end"}))
	check.Equal(t, "what is in it", everything(t, tree), map[string]string{
		"README": "no end", "BOOT/": "", "BOOT/KERNEL.GZ": "an end",
	})
	check.Equal(t, "a file by another case", read(t, tree, "boot/kernel.gz"), "an end")
}

func TestFoldersThatWereMovedAreWhereTheyBelong(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a/b/c/d/e/f/g/h/i/deep": "deep", "a/b/c/d/e/f/g/h/i/j/deeper": "deeper"}
	tree := open(t, disc.ISO{RockRidge: true, Moved: []string{"a/b/c/d/e/f/g/h"}}.Image(files))
	check.Equal(t, "what is in it", everything(t, tree), withFolders(files))
}

func TestLinksAreLeftOut(t *testing.T) {
	t.Parallel()
	files := map[string]string{"file": "hello", "folder/": ""}
	links := map[string]string{"link": "file", "out": "../../etc/passwd", "whole": "/etc/passwd", "folder/up": "..", "here": "."}
	for name, image := range map[string][]byte{
		"Rock Ridge": disc.ISO{RockRidge: true, Joliet: true, Links: links}.Image(files),
		"UDF":        disc.UDF{Links: links}.Image(files),
	} {
		tree := open(t, image)
		check.Equal(t, name, everything(t, tree), files)
		_, err := tree.Open("out")
		check.True(t, name+": a link is not opened", errors.Is(err, fs.ErrNotExist))
	}
}

func TestNamesThatLeadSomewhereElseAreLeftOut(t *testing.T) {
	t.Parallel()
	files := map[string]string{"XX%canary": "out", "%%": "above", "good": "good"}
	for name, image := range map[string][]byte{
		"Rock Ridge": disc.ISO{RockRidge: true}.Image(files), "UDF": disc.Windows.Image(files),
	} {
		for _, by := range []string{"../", `..\`, "a/b", "a\x00b"} {
			tree := open(t, changed(t, changed(t, image, "XX%", by), "%%", ".."))
			check.Equal(t, name, names(t, tree, ""), "good")
		}
	}
	tree := open(t, changed(t, disc.ISO{Joliet: true}.Image(files), "\x00X\x00X\x00%", "\x00.\x00.\x00/"))
	check.Equal(t, "Joliet", names(t, tree, ""), "%% good")
}

func TestWhatAMacKeepsBesideAFileIsLeftOut(t *testing.T) {
	t.Parallel()
	image := disc.ISO{}.Image(map[string]string{"a": "what is beside it", "b": "the file"})
	at := topOf(image)
	for range 2 {
		at += int(image[at]) // the folder itself, and the one above it
	}
	image[at+25] |= 4
	check.Equal(t, "what is in it", names(t, open(t, image), ""), "B")
}

func TestABrokenFolderOfAnISOIsRefused(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a long name ", 20)
	good := disc.ISO{RockRidge: true}.Image(map[string]string{"folder/file": "hello", long: "long"})
	top := topOf(good)
	second := top + int(good[top]) // of its records
	goesOn := bytes.LastIndex(good, []byte("CE\x1c\x01"))
	check.True(t, "a long name goes on somewhere else", goesOn > second)
	place := int(binary.LittleEndian.Uint32(good[goesOn+4:]))*2048 + int(binary.LittleEndian.Uint32(good[goesOn+12:]))

	for _, broken := range []struct {
		why string
		by  func(image []byte)
	}{
		{"4294967280 bytes at once", func(i []byte) { binary.LittleEndian.PutUint32(i[top+10:], 0xFFFFFFF0) }},
		{"the image ends too early", func(i []byte) { binary.LittleEndian.PutUint32(i[top+10:], 3<<20) }},
		{"there is no folder at block", func(i []byte) { i[top+33] = 7 }},
		{"a record in it that is broken", func(i []byte) { i[second] = 20 }},
		{"a record in it that is broken", func(i []byte) { i[second+32] = 250 }},
		{"goes on for more than a block", func(i []byte) { binary.LittleEndian.PutUint32(i[goesOn+20:], 2049) }},
		{"goes on without an end", func(i []byte) { copy(i[place:], i[goesOn:goesOn+28]) }},
		{"the image ends too early", func(i []byte) { binary.LittleEndian.PutUint32(i[goesOn+4:], 1<<31) }},
	} {
		image := bytes.Clone(good)
		broken.by(image)
		tree := open(t, image)
		_, err := tree.List("")
		check.Fails(t, err, broken.why)
		_, err = tree.Open(long)
		check.True(t, "a file in it is not said to be missing", err != nil && !errors.Is(err, fs.ErrNotExist))
	}
}

func TestAnISOWithOtherBlocksIsRefused(t *testing.T) {
	t.Parallel()
	image := disc.Linux.Image(map[string]string{"file": "hello"})
	binary.LittleEndian.PutUint16(image[16*2048+128:], 512)
	_, err := images.Open(disc.Write(t, image))
	check.Code(t, err, apierr.CodeInvalid)
	check.Fails(t, err, "blocks of 512 bytes")
}

func TestAFileThatIsNotAllThereIsRefused(t *testing.T) {
	t.Parallel()
	files := map[string]string{"first": "hello", "last": counted(100_000)}
	for name, image := range map[string][]byte{"ISO 9660": disc.Linux.Image(files), "UDF": disc.Windows.Image(files)} {
		tree := open(t, image[:len(image)-50<<10])
		check.Equal(t, name+": what is there", read(t, tree, "first"), "hello")
		check.Equal(t, name+": both are listed", names(t, tree, ""), "first last")
		_, err := tree.Open("last")
		check.Fails(t, err, "the image ends too early")
	}
}
