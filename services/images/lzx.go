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

package images

import "errors"

// errPacked is something packed that cannot be what somebody has packed.
var errPacked = errors.New("something that is packed in it is broken")

const (
	literals  = 256 // the first symbols of the main tree, each of which is a byte as it is
	distances = 30  // how many ranges the distance to an earlier place is told by, in 32 KB
	lengths   = 249 // the symbols of the tree for what is longer than the main tree can say

	shortest = 2 // the least that is copied from an earlier place, in bytes
)

// unLZX unpacks one part of a file in a WIM, which is size bytes long then and 32 KB at most.
//
// LZX is what Microsoft packs the images of Windows with. It says of what comes next either
// which byte it is, or how far back the same was already and how long that goes on. Whatever
// comes often has the shortest code, and every few thousand bytes there are new codes.
func unLZX(packed []byte, size int) ([]byte, error) {
	in, out := &bits{in: packed}, make([]byte, 0, size)
	var (
		main  [literals + 8*distances]uint8 // how long the code of each symbol is, which the next block
		long  [lengths]uint8                // tells by what is different
		last  = [3]int{1, 1, 1}             // the distances that were used last
		trees codes
	)
	for len(out) < size {
		kind, block := in.take(3), 1<<15
		if in.take(1) == 0 {
			block = in.take(16)
		}
		if block > size-len(out) {
			return nil, errPacked
		}
		if kind == 3 {
			var err error
			if out, err = in.asItIs(out, block, &last); err != nil {
				return nil, err
			}
			continue
		}
		if kind != 1 && kind != 2 {
			return nil, errPacked
		}
		if err := trees.read(in, kind == 2, main[:], long[:]); err != nil {
			return nil, err
		}
		for end := len(out) + block; len(out) < end; {
			symbol := trees.main.next(in)
			if symbol < literals {
				if symbol < 0 {
					return nil, errPacked
				}
				out = append(out, byte(symbol))
				continue
			}
			length := symbol & 7
			if length == 7 {
				more := trees.long.next(in)
				if more < 0 {
					return nil, errPacked
				}
				length += more
			}
			length += shortest
			back, ok := trees.distance(in, (symbol-literals)>>3, &last)
			if !ok || back < 1 || back > len(out) || length > end-len(out) {
				return nil, errPacked
			}
			for range length { // It may go on into what it copies, so that is done byte by byte.
				out = append(out, out[len(out)-back])
			}
		}
	}
	// Nothing can come from after the end, but for the byte that would have made a pair of the last.
	if in.at*8-in.have > len(packed)*8+8 {
		return nil, errPacked
	}
	absolute(out)
	return out, nil
}

// codes is what the symbols of a block are read with.
type codes struct {
	main, long, low tree
	aligned         bool // the lowest three bits of a distance have codes as well, which is low
}

// read reads them from the beginning of a block.
func (c *codes) read(in *bits, aligned bool, main, long []uint8) error {
	if c.aligned = aligned; aligned {
		var low [8]uint8
		for i := range low {
			low[i] = uint8(in.take(3)) //nolint:gosec // it is 7 at most
		}
		if !c.low.plant(low[:]) {
			return errPacked
		}
	}
	for _, part := range [][]uint8{main[:literals], main[literals:], long} {
		if !in.lengths(part) {
			return errPacked
		}
	}
	if !c.main.plant(main) || !c.long.plant(long) {
		return errPacked
	}
	return nil
}

// distance is how far back the same is. The first three ranges are the distances that were used
// last, and any other is a number to begin at and bits to add to it.
func (c *codes) distance(in *bits, among int, last *[3]int) (back int, ok bool) {
	if among < len(last) {
		last[0], last[among] = last[among], last[0]
		return last[0], true
	}
	more := among/2 - 1
	back = (2+among&1)<<more - 2
	if c.aligned && more >= 3 {
		back += in.take(more-3) << 3
		low := c.low.next(in)
		if low < 0 {
			return 0, false
		}
		back += low
	} else {
		back += in.take(more)
	}
	last[2], last[1], last[0] = last[1], last[0], back
	return back, true
}

// absolute turns the calls of programs back into what they were. They were made to say where
// they lead in the file and not from where they are, because then more of them are the same.
func absolute(out []byte) {
	const pretended = 12_000_000 // how large the file is, for all that this knows
	for i := 0; i < len(out)-10; i++ {
		if out[i] != 0xE8 {
			continue
		}
		at := out[i+1 : i+5]
		switch to := int(int32(le.Uint32(at))); { //nolint:gosec // it is less than zero for what is before it
		case to >= 0 && to < pretended:
			le.PutUint32(at, uint32(to-i)) //nolint:gosec // as above
		case to < 0 && to >= -i:
			le.PutUint32(at, uint32(to+pretended)) //nolint:gosec // it is not less than zero here
		}
		i += 4
	}
}

// bits reads something by the bit. They are in pairs of bytes, the lower byte of each first and
// the highest bit of both first. After the end there are zeros, which begin no block.
type bits struct {
	in   []byte
	at   int    // where the pair is that comes after those held
	held uint32 // the next ones, from the highest on
	have int    // how many of these there are
}

// look is the next 16, without taking them.
func (b *bits) look() uint32 {
	if b.have < 16 {
		if b.at+2 <= len(b.in) {
			b.held |= uint32(le.Uint16(b.in[b.at:])) << (16 - b.have)
		}
		b.at += 2
		b.have += 16
	}
	return b.held >> 16
}

func (b *bits) drop(n int) { b.held, b.have = b.held<<n, b.have-n }

// take is the next few as a number, 16 at most.
func (b *bits) take(n int) int {
	number := b.look() >> (16 - n)
	b.drop(n)
	return int(number)
}

// asItIs is a block that is not packed. In front of it are one to sixteen bits that say nothing,
// so that it begins with a pair, and the three distances that count as the last ones after it.
func (b *bits) asItIs(out []byte, size int, last *[3]int) ([]byte, error) {
	if b.look(); b.have > 16 {
		b.at -= 2 // Only what is left of the pair before says nothing.
	}
	b.held, b.have = 0, 0
	from := b.at + 4*len(last)
	if from+size > len(b.in) {
		return nil, errPacked
	}
	for i := range last {
		last[i] = int(le.Uint32(b.in[b.at+4*i:]))
	}
	b.at = from + size + size&1
	return append(out, b.in[from:from+size]...), nil
}

// lengths reads how long the codes of a tree are, by what is different from what they were. That
// is packed too, with a small tree of its own in front.
func (b *bits) lengths(of []uint8) bool {
	const (
		zeros     = 17 // 4 and more of no code
		manyZeros = 18 // 20 and more
		same      = 19 // 4 or 5 that are the same
	)
	var small [20]uint8
	for i := range small {
		small[i] = uint8(b.take(4)) //nolint:gosec // it is 15 at most
	}
	var t tree
	if !t.plant(small[:]) {
		return false
	}
	for i := 0; i < len(of); {
		symbol, times, clearing := t.next(b), 1, false
		switch symbol {
		case zeros:
			times, clearing = 4+b.take(4), true
		case manyZeros:
			times, clearing = 20+b.take(5), true
		case same:
			times = 4 + b.take(1)
			symbol = t.next(b)
		}
		if symbol < 0 || times > len(of)-i || (!clearing && symbol > 16) {
			return false
		}
		length := uint8(0)
		if !clearing {
			length = uint8((int(of[i]) - symbol + 17) % 17) //nolint:gosec // it is 16 at most
		}
		for range times {
			of[i] = length
			i++
		}
	}
	return true
}

// tree says which symbol each code is for. The codes of one length come one after another in the
// order of their symbols, and each length after the one before.
type tree struct {
	ends    [17]uint32 // for each length, what comes after its last code if that had 16 bits
	first   [17]int    // what to add to a code of that length for its place in symbols
	symbols [literals + 8*distances]uint16
}

// plant makes the tree of how long the code of each symbol is, where 0 is for one that does not
// come. It reports whether there can be such codes.
func (t *tree) plant(lengths []uint8) bool {
	var many [17]int
	for _, length := range lengths {
		many[length]++
	}
	var next [17]int
	code, place := 0, 0
	for length := 1; length <= 16; length++ {
		code <<= 1
		t.first[length], next[length] = place-code, place
		code += many[length]
		place += many[length]
		if code > 1<<length {
			return false
		}
		t.ends[length] = uint32(code) << (16 - length) //nolint:gosec // it is 1<<16 at most
	}
	for symbol, length := range lengths {
		if length > 0 {
			t.symbols[next[length]] = uint16(symbol) //nolint:gosec // there are not even 500
			next[length]++
		}
	}
	return true
}

// next is the symbol whose code comes next, or less than zero when that is no code.
func (t *tree) next(in *bits) int {
	ahead := in.look()
	for length := 1; length <= 16; length++ {
		if ahead < t.ends[length] {
			in.drop(length)
			return int(t.symbols[int(ahead>>(16-length))+t.first[length]])
		}
	}
	return -1
}
