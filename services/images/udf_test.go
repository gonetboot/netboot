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
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// partition is where everything in a UDF image is counted from. Its first block says where to
// begin, and then there is one about the top folder and about each file in it, in order.
const partition = 257 * 2048

// aboutFile is where the block about the n-th file is, and placesOf where that lists the first
// of its places.
func aboutFile(n int) int { return partition + (2+n)*2048 }
func placesOf(n int) int  { return aboutFile(n) + 176 + 24 }

func put32(image []byte, at int, value uint32) { binary.LittleEndian.PutUint32(image[at:], value) }
func put64(image []byte, at int, value uint64) { binary.LittleEndian.PutUint64(image[at:], value) }

func TestWhatIsNotWrittenDownIsZeros(t *testing.T) {
	t.Parallel()
	files := map[string]string{"holes": counted(4096) + strings.Repeat("\x00", 10_000) + counted(5000), "zeros": strings.Repeat("\x00", 3000)}
	image := disc.UDF{Extent: 2048, Holes: true}.Image(files)
	check.True(t, "they are not in it", len(image) < len(disc.UDF{Extent: 2048}.Image(files)))
	check.Equal(t, "what is in it", everything(t, open(t, image)), files)
}

func TestAnEmptyPlaceEndsAList(t *testing.T) {
	t.Parallel()
	image := disc.Windows.Image(map[string]string{"file": "hello"})
	put32(image, aboutFile(0)+172, 24) // of three places, the last two of which are zeros
	put32(image, placesOf(0)+16+4, 1<<30)
	check.Equal(t, "the file", read(t, open(t, image), "file"), "hello")
}

func TestABrokenFileIsListedAndNotOpened(t *testing.T) {
	t.Parallel()
	files := map[string]string{"bad": counted(6000), "good": "hello"}
	inPieces := disc.UDF{Extent: 2048, Places: 1}.Image(files)
	more := partition + 2048*int(binary.LittleEndian.Uint32(inPieces[placesOf(0)+12:])) // where its places go on

	for _, broken := range []struct {
		why   string
		image []byte
		by    func(image []byte)
	}{
		{"is not about a file", disc.Windows.Image(files), func(i []byte) { i[aboutFile(0)] = 9 }},
		{"goes on after its end", disc.Windows.Image(files), func(i []byte) { put32(i, aboutFile(0)+172, 3000) }},
		{"a file of 9223372036854775808 bytes", disc.Windows.Image(files), func(i []byte) { put64(i, aboutFile(0)+56, 1<<63) }},
		{"longer than the places", disc.Windows.Image(files), func(i []byte) { put64(i, aboutFile(0)+56, 1<<40) }},
		{"a way of its own (2)", disc.Windows.Image(files), func(i []byte) { i[aboutFile(0)+34] = 2 }},
		{"the image ends too early", disc.Windows.Image(files), func(i []byte) { put32(i, placesOf(0)+4, 1<<30) }},
		{"does not end", inPieces, func(i []byte) { copy(i[more+24+8:], i[placesOf(0)+8:placesOf(0)+16]) }},
		{"after the end of its block", inPieces, func(i []byte) { put32(i, more+20, 2025) }},
		{"kind 258", inPieces, func(i []byte) { i[more+4]++ }},
		{"the image ends too early", inPieces, func(i []byte) { put32(i, placesOf(0)+12, 1<<30) }},
	} {
		image := bytes.Clone(broken.image)
		broken.by(image)
		tree := open(t, image)
		check.Equal(t, "both are listed", names(t, tree, ""), "bad good")
		_, err := tree.Open("bad")
		check.Fails(t, err, broken.why)
		check.Equal(t, "the other one", read(t, tree, "good"), "hello")
	}
}

func TestABrokenFolderOfAUDFImageIsRefused(t *testing.T) {
	t.Parallel()
	const top = -1 // comes before the first file
	good := disc.Windows.Image(map[string]string{"file": "hello"})
	size := binary.LittleEndian.Uint64(good[aboutFile(top)+56:])
	for _, broken := range []struct {
		why string
		by  func(image []byte)
	}{
		{"in the middle of a name", func(i []byte) { put64(i, aboutFile(top)+56, size-3) }},
		{"is not about a file", func(i []byte) { i[aboutFile(top)] = 9 }},
		{"1073741823 bytes at once", func(i []byte) { // of zeros, which nobody had to write
			put64(i, aboutFile(top)+56, 1<<30-1)
			put32(i, placesOf(top), 1<<30|(1<<30-1))
		}},
	} {
		image := bytes.Clone(good)
		broken.by(image)
		_, err := open(t, image).List("")
		check.Fails(t, err, broken.why)
	}
}

func TestWhatComesAfterTheLayoutIsNotPartOfIt(t *testing.T) {
	t.Parallel()
	const partitionSaid, end = 34 * 2048, 35 * 2048
	files := map[string]string{"file": "hello"}
	image := disc.Windows.Image(files)
	check.Equal(t, "what ends it", image[end], byte(8))
	copy(image[end+2048:], image[partitionSaid:partitionSaid+512])
	put32(image, end+2048+188, 5)
	check.Equal(t, "what is in it", everything(t, open(t, image)), files)
}

func TestAnImageWhoseUDFIsBrokenHasItsOtherTree(t *testing.T) {
	t.Parallel()
	const layout, anchor = 32 * 2048, 256 * 2048
	good := disc.Windows.Image(map[string]string{"file": "hello"})
	for why, breakIt := range map[string]func(image []byte){
		"it does not say that it is UDF":          func(i []byte) { i[19*2048+1] = 'X' },
		"its anchor is not one":                   func(i []byte) { i[anchor] = 7 },
		"its anchor leads out of it":              func(i []byte) { put32(i, anchor+20, 1<<30) },
		"it does not say where its files are":     func(i []byte) { i[layout+2048] = 99 },
		"it does not say where to count from":     func(i []byte) { i[layout+2*2048] = 99 },
		"its blocks have another size":            func(i []byte) { put32(i, layout+2048+212, 512) },
		"where its files begin is something else": func(i []byte) { i[partition]++ },
	} {
		image := bytes.Clone(good)
		breakIt(image)
		check.Equal(t, why, everything(t, open(t, image)), map[string]string{"README.TXT": disc.Advice})
	}
	_, err := images.Open(disc.Write(t, good[:anchor]))
	check.OK(t, err) // it is cut off before its anchor, and has the other tree in front of that
}
