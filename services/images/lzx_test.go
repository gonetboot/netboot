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
	"os"
	"testing"

	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
)

// packed is a file of Windows images as wimlib makes one, with a program in it.
const packed = "testdata/packed.wim"

// program is bytes like those of one: tables of numbers that are much like each other, and code
// that calls the same places from many others.
func program(size int) string {
	state := uint32(1)
	next := func(below uint32) uint32 {
		state = state*1664525 + 1013904223
		return state >> 16 % below
	}
	b := make([]byte, 0, size+64)
	for len(b) < size {
		switch kind := next(8); {
		case kind < 3:
			b = append(b, 0xE8)
			b = binary.LittleEndian.AppendUint32(b, 4096*next(9)-uint32(len(b))) // to one of a few places
			b = append(b, 0x48, 0x8B, byte(next(64)))
		case kind < 5:
			b = append(b, make([]byte, -len(b)&7)...)
			for range 1 + next(5) {
				b = binary.LittleEndian.AppendUint64(b, 0x1400_0000+uint64(next(40))*8)
			}
		case kind == 5 && len(b) > 9000:
			from := len(b) - 1 - int(next(9000))
			b = append(b, b[from:min(from+int(next(400)), len(b))]...)
		default:
			for range next(24) {
				b = append(b, byte(next(256)))
			}
		}
	}
	return string(b[:size])
}

// notPacked is a block of something as it is, which is allowed and which nothing makes. In front
// of it are its kind, its size, whatever is left of that pair of bytes, and three distances.
func notPacked(what string) []byte {
	b := binary.LittleEndian.AppendUint16(nil, uint16(0b011<<13|len(what)>>4))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(what)<<12|0xFFF))
	b = append(b, make([]byte, 12)...)
	return append(append(b, what...), make([]byte, len(what)%2)...)
}

func TestWhatIsNotPackedComesOutAsItIs(t *testing.T) {
	t.Parallel()
	whole := program(1 << 15)
	for what, one := range map[string]struct {
		packed []byte
		is     string
	}{
		"one block":          {notPacked("as it is"), "as it is"},
		"two of them":        {append(notPacked("odd"), notPacked("and even")...), "oddand even"},
		"one of the largest": {append([]byte{0xFF, 0x7F}, notPacked(whole)[4:]...), whole},
		"one that ends with half a pair, as Microsoft has them": {notPacked("odd")[:4+12+3], "odd"},
	} {
		got, err := images.UnLZX(one.packed, len(one.is))
		check.OK(t, err)
		check.True(t, what, bytes.Equal(absolute(got), []byte(one.is)))
	}
}

// absolute does what is done to the calls of programs before they are packed.
func absolute(program []byte) []byte {
	out := bytes.Clone(program)
	for i := 0; i < len(out)-10; i++ {
		if out[i] != 0xE8 {
			continue
		}
		to := int32(binary.LittleEndian.Uint32(out[i+1:]))
		switch {
		case int(to) >= -i && int(to) < 12_000_000-i:
			to += int32(i)
		case int(to) >= 12_000_000-i && to < 12_000_000:
			to -= 12_000_000
		}
		binary.LittleEndian.PutUint32(out[i+1:], uint32(to))
		i += 4
	}
	return out
}

// aPart is the first of the program in the image that wimlib has made, which is known by its size.
// In front of its five parts is where the others begin.
func aPart(t testing.TB) []byte {
	t.Helper()
	wim := check.Must[[]byte](t)(os.ReadFile(packed))
	size := bytes.LastIndex(wim, binary.LittleEndian.AppendUint64(nil, uint64(len(program(150_000)))))
	program := wim[binary.LittleEndian.Uint64(wim[size-8:]):]
	return program[4*4:][:binary.LittleEndian.Uint32(program)]
}

func TestAPartThatIsBrokenAnywhere(t *testing.T) {
	t.Parallel()
	good := aPart(t)
	whole := check.Must[[]byte](t)(images.UnLZX(good, 1<<15))
	check.True(t, "it is the beginning of the program", string(whole) == program(1<<15))
	refused, tried := 0, 0
	for at := 0; at < len(good); at += 11 {
		tried++
		broken := bytes.Clone(good)
		broken[at] ^= 0x5A
		out, err := images.UnLZX(broken, 1<<15)
		if err != nil {
			check.Fails(t, err, "something that is packed in it is broken")
			refused++
			continue
		}
		check.Equal(t, "how much comes out", len(out), 1<<15)
	}
	check.True(t, "much of it is noticed", refused > tried/4)
	for _, short := range [][]byte{nil, good[:1], good[:len(good)/2], notPacked("as it is")[:20]} {
		_, err := images.UnLZX(short, 1<<15)
		check.Fails(t, err, "something that is packed in it is broken")
	}
	_, err := images.UnLZX(notPacked("as it is"), 7)
	check.Fails(t, err, "something that is packed in it is broken")
}

func FuzzLZX(f *testing.F) {
	f.Add([]byte{}, uint16(0))
	f.Add(notPacked("as it is"), uint16(8))
	f.Add(aPart(f), uint16(1<<15))
	f.Fuzz(func(t *testing.T, packed []byte, size uint16) {
		out, err := images.UnLZX(packed, int(size))
		check.True(t, "it is as long as it was, or refused", err != nil || len(out) == int(size))
	})
}
