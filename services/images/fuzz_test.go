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
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// fuzzImage puts anything into any place of an image that is good otherwise. Out of nothing it
// would take for ever to find one that gets past its first blocks.
func fuzzImage(f *testing.F, image []byte, blocks ...int) {
	f.Helper()
	b := newBreakable(f, image)
	for _, block := range blocks {
		at := block * 2048
		f.Add(uint32(at), []byte{0xFF})
		f.Add(uint32(at), image[at:at+300])
		f.Add(uint32(at+10), binary.LittleEndian.AppendUint32(nil, 0xFFFFFFF0))
		f.Add(uint32(at+172), binary.LittleEndian.AppendUint64(nil, 1<<62))
	}
	f.Fuzz(func(t *testing.T, at uint32, with []byte) {
		b.survives(t, int(at)%len(b.image), with)
	})
}

func FuzzISO(f *testing.F) {
	image := everyKind()["Rock Ridge and Joliet"]
	top := topOf(image) / 2048
	joliet := int(binary.LittleEndian.Uint32(image[17*2048+158:]))
	fuzzImage(f, image, 16, 17, 18, top, top+1, top+2, joliet, joliet+1)
}

func FuzzUDF(f *testing.F) {
	const layout, anchor, files = 32, 256, 257
	fuzzImage(f, everyKind()["UDF"], 16, 19, layout, layout+1, layout+2, anchor, files, files+1, files+2, files+3, files+4, files+5, files+12, files+13)
}

func FuzzWIM(f *testing.F) {
	good := disc.WIM(disc.WindowsServer)
	for _, wim := range []string{
		good, good[:208], good[:300], disc.WIM("<WIM></WIM>"), disc.WIM(`<WIM><IMAGE INDEX="1"><FLAGS>A</FLAGS></IMAGE></WIM>`), "",
		good[:72] + strings.Repeat("\xFF", 16) + good[88:],
	} {
		f.Add([]byte(wim))
	}
	top := unpacked(f, map[string]string{"sources/install.wim": ""})
	tree := openPath(f, top)
	f.Fuzz(func(t *testing.T, wim []byte) {
		check.OK(t, os.WriteFile(filepath.Join(top, "sources", "install.wim"), wim, 0o600))
		editions, err := images.Editions(tree)
		if err != nil {
			return
		}
		for _, e := range editions {
			check.True(t, "it has a key and a title", e.Key != "" && e.Title != "")
			if e.Key == strings.TrimSpace(e.Key) {
				found, ok := images.FindEdition(editions, e.Key)
				check.True(t, "it is found by its key", ok && strings.EqualFold(found.Key, e.Key))
			}
		}
	})
}
