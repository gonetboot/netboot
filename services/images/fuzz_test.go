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
	"testing"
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
