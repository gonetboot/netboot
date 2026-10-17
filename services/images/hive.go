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

import (
	"errors"
	"io/fs"
	"strings"
)

// hive is a part of the registry of Windows as it is in a file: keys, which have values and
// other keys, in cells that say where the others are.
type hive []byte

var errHive = errors.New("a part of the registry in it is broken")

// hiveKey is the cell of a key, and hiveValue what a key says.
type (
	hiveKey   []byte
	hiveValue struct {
		name string
		kind uint32
		data []byte
	}
)

// cell is what is at a place, which begins with a word of two letters if it is long enough.
func (h hive) cell(place uint32, least int) ([]byte, error) {
	at := 4096 + int64(place)
	if at+4 > int64(len(h)) {
		return nil, errHive
	}
	// Its size is less than zero while something uses it.
	size := -int64(int32(le.Uint32(h[at:]))) //nolint:gosec // that is how it is written
	if size < 4+int64(least) || size > int64(len(h))-at {
		return nil, errHive
	}
	return h[at+4 : at+size], nil
}

func (h hive) key(place uint32) (hiveKey, error) {
	b, err := h.cell(place, 76)
	if err != nil || string(b[:2]) != "nk" || 76+int(le.Uint16(b[72:])) > len(b) {
		return nil, errHive
	}
	return b, nil
}

// top is the key that has all others.
func (h hive) top() (hiveKey, error) {
	if len(h) < 4096 || string(h[:4]) != "regf" {
		return nil, errHive
	}
	return h.key(le.Uint32(h[36:]))
}

// hiveText is a name, which is only as wide as it has to be.
func hiveText(b []byte, narrow bool) string {
	if !narrow {
		return windowsText(b)
	}
	letters := make([]rune, len(b))
	for i, c := range b {
		letters[i] = rune(c)
	}
	return string(letters)
}

func (k hiveKey) name() string {
	return hiveText(k[76:76+int(le.Uint16(k[72:]))], le.Uint16(k[2:])&0x20 != 0)
}

// keys is those that a key has.
func (h hive) keys(of hiveKey) ([]hiveKey, error) {
	if le.Uint32(of[20:]) == 0 {
		return nil, nil
	}
	return h.listed(le.Uint32(of[28:]), true)
}

// listed is the keys of a list, which can be one of other lists.
func (h hive) listed(place uint32, more bool) ([]hiveKey, error) {
	b, err := h.cell(place, 4)
	if err != nil {
		return nil, err
	}
	each, kind := 4, string(b[:2])
	switch kind {
	case "lf", "lh":
		each = 8 // with something about the name, to find it by
	case "li":
	case "ri":
		if !more {
			return nil, errHive
		}
	default:
		return nil, errHive
	}
	many := int(le.Uint16(b[2:]))
	if 4+many*each > len(b) {
		return nil, errHive
	}
	all := make([]hiveKey, 0, many)
	for i := range many {
		place := le.Uint32(b[4+i*each:])
		if kind == "ri" {
			some, err := h.listed(place, false)
			if err != nil {
				return nil, err
			}
			all = append(all, some...)
			continue
		}
		key, err := h.key(place)
		if err != nil {
			return nil, err
		}
		all = append(all, key)
	}
	return all, nil
}

// find goes from a key to one below it.
func (h hive) find(from hiveKey, names ...string) (hiveKey, error) {
	for _, name := range names {
		keys, err := h.keys(from)
		if err != nil {
			return nil, err
		}
		next, ok := pick(keys, name, hiveKey.name)
		if !ok {
			return nil, &fs.PathError{Op: "find", Path: strings.Join(names, `\`), Err: fs.ErrNotExist}
		}
		from = next
	}
	return from, nil
}

// keysOf is the keys of one that is below another.
func (h hive) keysOf(from hiveKey, names ...string) ([]hiveKey, error) {
	of, err := h.find(from, names...)
	if err != nil {
		return nil, err
	}
	return h.keys(of)
}

// value is one thing that a key says, and nothing if it does not say it.
func (h hive) value(of hiveKey, name string) ([]byte, error) {
	values, err := h.values(of)
	found, _ := pick(values, name, func(v hiveValue) string { return v.name })
	return found.data, err
}

// values is what a key says.
func (h hive) values(of hiveKey) ([]hiveValue, error) {
	many := int(le.Uint32(of[36:]))
	if many == 0 {
		return nil, nil
	}
	list, err := h.cell(le.Uint32(of[40:]), 0)
	if err != nil || many > len(list)/4 {
		return nil, errHive
	}
	all := make([]hiveValue, many)
	for i := range all {
		b, err := h.cell(le.Uint32(list[4*i:]), 20)
		if err != nil || string(b[:2]) != "vk" || 20+int(le.Uint16(b[2:])) > len(b) {
			return nil, errHive
		}
		data, size := b[8:12], int64(le.Uint32(b[4:]))
		if inPlace := int64(1 << 31); size >= inPlace {
			size -= inPlace
		} else if data, err = h.cell(le.Uint32(b[8:]), 0); err != nil {
			return nil, err
		}
		if size > int64(len(data)) {
			return nil, errHive
		}
		all[i] = hiveValue{
			name: hiveText(b[20:20+int(le.Uint16(b[2:]))], le.Uint16(b[16:])&1 != 0), kind: le.Uint32(b[12:]), data: data[:size],
		}
	}
	return all, nil
}
