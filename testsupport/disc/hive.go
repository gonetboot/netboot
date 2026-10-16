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

package disc

import (
	"encoding/binary"
	"maps"
	"slices"
	"strings"
)

// Value is something that a key of the registry says. Its kind is a number of Windows, of which
// 1 is text, 3 is anything, and 4 is a number of four bytes.
type Value struct {
	Kind uint32
	Data string
}

// Text is a value of text.
func Text(text string) Value { return Value{1, Wide(text + "\x00")} }

// Hive is a part of the registry of Windows, as it is in a file. It has the values of each key by
// the path of that, as in Select\Current.
func Hive(keys map[string]map[string]Value) string {
	top := &branch{}
	for path, values := range keys {
		at := top
		for name := range strings.SplitSeq(path, `\`) {
			if at.below == nil {
				at.below = map[string]*branch{}
			}
			if at.below[name] == nil {
				at.below[name] = &branch{}
			}
			at = at.below[name]
		}
		at.values = values
	}
	h := hive(make([]byte, 4096))
	copy(h, "regf")
	at := h.key("ROOT", top)
	binary.LittleEndian.PutUint32(h[36:], at)
	return string(h)
}

// branch is a key.
type branch struct {
	values map[string]Value
	below  map[string]*branch
}

type hive []byte

// cell puts something at the end, and says where that is. A size is less than zero for what is
// in use, and counts itself.
func (h *hive) cell(what []byte) uint32 {
	at := len(*h) - 4096
	size := (len(what) + 4 + 7) &^ 7
	*h = binary.LittleEndian.AppendUint32(*h, uint32(-size))
	*h = append(append(*h, what...), make([]byte, size-4-len(what))...)
	return uint32(at)
}

// name is one as it is written, which is with one byte for each letter where that will do.
func (h *hive) name(name string) (text string, narrow bool) {
	for _, letter := range name {
		if letter > 255 {
			return Wide(name), false
		}
		text += string([]byte{byte(letter)})
	}
	return text, true
}

func (h *hive) key(name string, k *branch) uint32 {
	key := make([]byte, 76)
	copy(key, "nk")
	text, narrow := h.name(name)
	if narrow {
		key[2] = 0x20
	}
	binary.LittleEndian.PutUint16(key[72:], uint16(len(text)))

	var below, values []uint32
	for _, name := range slices.Sorted(maps.Keys(k.below)) {
		below = append(below, h.key(name, k.below[name]))
	}
	if len(below) > 0 {
		binary.LittleEndian.PutUint32(key[20:], uint32(len(below)))
		binary.LittleEndian.PutUint32(key[28:], h.lists(below))
	}
	for _, name := range slices.Sorted(maps.Keys(k.values)) {
		values = append(values, h.value(name, k.values[name]))
	}
	if len(values) > 0 {
		binary.LittleEndian.PutUint32(key[36:], uint32(len(values)))
		binary.LittleEndian.PutUint32(key[40:], h.cell(numbers(nil, values, 4)))
	}
	return h.cell(append(key, text...))
}

// lists writes where the keys below one are. There are three kinds of list, and a fourth for
// more keys than one has room for, which is a list of those. Here that is more than two.
func (h *hive) lists(keys []uint32) uint32 {
	var all []uint32
	for part := range slices.Chunk(keys, 2) {
		kind, each := []string{"lh", "li", "lf"}[len(all)%3], 8
		if kind == "li" {
			each = 4
		}
		all = append(all, h.cell(numbers([]byte{kind[0], kind[1], byte(len(part)), 0}, part, each)))
	}
	if len(all) == 1 {
		return all[0]
	}
	return h.cell(numbers([]byte{'r', 'i', byte(len(all)), byte(len(all) >> 8)}, all, 4))
}

func numbers(b []byte, all []uint32, each int) []byte {
	for _, one := range all {
		b = append(binary.LittleEndian.AppendUint32(b, one), make([]byte, each-4)...)
	}
	return b
}

// value writes one. What has four bytes or less is written where there would be its place.
func (h *hive) value(name string, v Value) uint32 {
	value := make([]byte, 20)
	copy(value, "vk")
	text, narrow := h.name(name)
	if narrow {
		value[16] = 1
	}
	binary.LittleEndian.PutUint16(value[2:], uint16(len(text)))
	binary.LittleEndian.PutUint32(value[4:], uint32(len(v.Data)))
	binary.LittleEndian.PutUint32(value[12:], v.Kind)
	if len(v.Data) > 4 {
		binary.LittleEndian.PutUint32(value[8:], h.cell([]byte(v.Data)))
	} else {
		value[7] = 0x80
		copy(value[8:], v.Data)
	}
	return h.cell(append(value, text...))
}
