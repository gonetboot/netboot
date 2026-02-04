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
	"fmt"
	"math"
)

// udf reads the Universal Disk Format, which is all that a Windows image is written in. The
// standard is ECMA-167. This is the part of it that an image needs which was written once, in
// one go, and only ever read since.
type udf struct {
	disc      disc
	partition int64 // the block that all others are counted from
}

// What the first two bytes of a structure say it is.
const (
	udfAnchor        = 2
	udfPartition     = 5
	udfLogicalVolume = 6
	udfTerminator    = 8
	udfFileSet       = 256
	udfName          = 257
	udfMorePlaces    = 258
	udfFile          = 261
	udfExtendedFile  = 266
)

// udfAnchorBlock is the one place that the standard fixes. Everything is found from there.
const udfAnchorBlock = 256

// openUDF finds the top folder of an image, which is four structures away.
func openUDF(d disc) (volume, node, error) {
	u := &udf{disc: d}
	if !u.recognised() {
		return nil, node{}, errors.New("not UDF")
	}
	anchor, err := u.structure(udfAnchorBlock, udfAnchor)
	if err != nil {
		return nil, node{}, err
	}
	files, err := u.layout(int64(le.Uint32(anchor[20:])), int64(le.Uint32(anchor[16:]))/blockSize)
	if err != nil {
		return nil, node{}, err
	}
	set, err := u.structure(u.partition+files, udfFileSet)
	if err != nil {
		return nil, node{}, err
	}
	return u, node{Folder: true, at: int64(le.Uint32(set[404:]))}, nil
}

// recognised reports whether an image says that it is UDF, which it does before anything has
// to be understood.
func (u *udf) recognised() bool {
	for at := int64(16); at < 32; at++ {
		block, err := u.disc.block(at)
		if err != nil {
			return false
		}
		if id := string(block[1:6]); id == "NSR02" || id == "NSR03" {
			return true
		}
	}
	return false
}

// layout reads how the image is laid out, from a run of blocks. What it is after is where the
// blocks are counted from, and which of them says where the files are.
func (u *udf) layout(at, blocks int64) (files int64, err error) {
	const most = 256 // a real one has six
	partition, files := int64(-1), int64(-1)
	for n := range min(blocks, most) {
		block, err := u.disc.block(at + n)
		if err != nil {
			return 0, err
		}
		kind := le.Uint16(block)
		if kind == udfTerminator {
			break
		}
		switch kind {
		case udfPartition:
			partition = int64(le.Uint32(block[188:]))
		case udfLogicalVolume:
			if size := le.Uint32(block[212:]); size != blockSize {
				return 0, fmt.Errorf("blocks of %d bytes, which no installation image has", size)
			}
			files = int64(le.Uint32(block[252:]))
		}
	}
	if partition < 0 || files < 0 {
		return 0, errors.New("the image does not say where its files are")
	}
	u.partition = partition
	return files, nil
}

// structure reads a block that has to be of one kind. The sum of its first bytes tells it
// from anything else that a broken image has there.
func (u *udf) structure(at int64, kind uint16) ([]byte, error) {
	block, err := u.disc.block(at)
	if err != nil {
		return nil, err
	}
	var sum byte
	for i, b := range block[:16] {
		if i != 4 {
			sum += b
		}
	}
	if sum != block[4] || le.Uint16(block) != kind {
		return nil, fmt.Errorf("block %d is not the structure of kind %d that it should be", at, kind)
	}
	return block, nil
}

// list reads a folder, which is a file with names in it.
func (u *udf) list(folder node) ([]node, error) {
	content, err := u.content(folder)
	if err != nil {
		return nil, err
	}
	names, err := disc{ReaderAt: content, size: content.size}.read(0, content.size)
	if err != nil {
		return nil, err
	}

	const (
		isFolder  = 0x02
		isDeleted = 0x04
		fixed     = 38 // bytes, before what is as long as it has to be
	)
	var list []node
	for len(names) >= fixed && le.Uint16(names) == udfName {
		begins := fixed + int(le.Uint16(names[36:]))
		ends := begins + int(names[19])
		if ends > len(names) {
			return nil, errors.New("a folder ends in the middle of a name")
		}
		flags, name := names[18], udfString(names[begins:ends])
		n := node{Name: name, Folder: flags&isFolder != 0, at: int64(le.Uint32(names[24:]))}
		names = names[min((ends+3)&^3, len(names)):] // each begins at a multiple of four

		if flags&isDeleted != 0 || !plain(name) {
			continue // the folder above is in the list too, without a name
		}
		if !n.Folder {
			// One that says nothing sensible is listed all the same, and cannot be opened.
			if file, err := u.file(n.at); err == nil {
				if file.link {
					continue
				}
				n.Size = file.size
			}
		}
		list = append(list, n)
	}
	return list, nil
}

// udfString is a name. Its first byte says how the others are written.
func udfString(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == 16 {
		return wide(raw[1:])
	}
	letters := make([]rune, len(raw)-1)
	for at := range letters {
		letters[at] = rune(raw[1+at])
	}
	return string(letters)
}

// udfEntry is what the block about a file says.
type udfEntry struct {
	size   int64
	link   bool
	form   uint16 // how the places are written
	places []byte
	at     int64 // where in the image those are
}

// file reads the block about a file.
func (u *udf) file(at int64) (udfEntry, error) {
	block, err := u.disc.block(u.partition + at)
	if err != nil {
		return udfEntry{}, err
	}
	var fixed int64 // bytes, before what is as long as it has to be
	switch le.Uint16(block) {
	case udfFile:
		fixed = 176
	case udfExtendedFile:
		fixed = 216
	default:
		return udfEntry{}, fmt.Errorf("block %d is not about a file", at)
	}
	begins := fixed + int64(le.Uint32(block[fixed-8:]))
	ends := begins + int64(le.Uint32(block[fixed-4:]))
	if ends > blockSize {
		return udfEntry{}, fmt.Errorf("what block %d says about a file goes on after its end", at)
	}
	size := le.Uint64(block[56:])
	if size > math.MaxInt64 {
		return udfEntry{}, fmt.Errorf("a file of %d bytes, which cannot be", size)
	}
	const link = 12
	return udfEntry{
		size: int64(size), link: block[27] == link, form: le.Uint16(block[34:]) & 7,
		places: block[begins:ends], at: (u.partition+at)*blockSize + begins,
	}, nil
}

// content finds the places that a file is in. A small one can be written where its places
// would be.
func (u *udf) content(file node) (*content, error) {
	entry, err := u.file(file.at)
	if err != nil {
		return nil, err
	}
	c := &content{image: u.disc}
	switch entry.form {
	case 0:
		err = u.places(c, entry.places, 8)
	case 1:
		err = u.places(c, entry.places, 16)
	case 3:
		err = c.add(entry.at, int64(len(entry.places)))
	default:
		err = fmt.Errorf("a file that is written in a way of its own (%d)", entry.form)
	}
	if err != nil {
		return nil, err
	}
	if entry.size > c.size {
		return nil, errors.New("a file is longer than the places that it is in")
	}
	c.size = entry.size // and not all of the blocks that it is in
	return c, nil
}

// places reads the list of where a file is. One place is a gigabyte at the most, and a list
// that is longer than its block goes on in another.
func (u *udf) places(c *content, list []byte, width int) error {
	const (
		most     = 64 // blocks, which is enough for sixteen thousand places
		written  = 0
		goesOn   = 3
		sizeBits = 30
	)
	for range most {
		next := int64(nowhere)
		for ; len(list) >= width && next == nowhere; list = list[width:] {
			size, at := le.Uint32(list), int64(le.Uint32(list[4:]))
			kind, size := size>>sizeBits, size&(1<<sizeBits-1)
			if size == 0 {
				return nil
			}
			if kind == goesOn {
				next = at
				continue
			}
			place := int64(nowhere)
			if kind == written {
				place = (u.partition + at) * blockSize
			}
			if err := c.add(place, int64(size)); err != nil {
				return err
			}
		}
		if next == nowhere {
			return nil
		}
		block, err := u.structure(u.partition+next, udfMorePlaces)
		if err != nil {
			return err
		}
		ends := 24 + int64(le.Uint32(block[20:]))
		if ends > blockSize {
			return errors.New("a list of places goes on after the end of its block")
		}
		list = block[24:ends]
	}
	return errors.New("a list of places does not end")
}
