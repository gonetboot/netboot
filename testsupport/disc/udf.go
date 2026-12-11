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
	"strings"
	"unicode/utf16"
)

// UDF is how an image of the Universal Disk Format is made, which is what Windows comes in. It
// has a small ISO 9660 tree beside it, for those who cannot read the rest.
type UDF struct {
	Extended bool // entries of the later form, which are longer
	Long     bool // places of the longer form
	Inside   bool // what is small enough is written into its entry
	Holes    bool // zeros are not written, only that they are there

	// Links are symbolic links, by path.
	Links map[string]string

	// Extent is how much of a file is in one piece, if it is to be less than all of it.
	Extent int

	// Places is how many pieces an entry lists, if the rest is to be in blocks of their own.
	Places int

	// Loop is the name of a folder at the top that is the top itself.
	Loop string
}

// Windows is an image like those of Windows.
var Windows = UDF{}

// Advice is the one file in the ISO 9660 tree of such an image.
const Advice = "This disc contains a \"UDF\" file system and requires an operating system\r\n" +
	"that supports the ISO-13346 \"UDF\" file system specification.\r\n"

// Where things are in it. That it is UDF has to be said right after what the other tree begins
// with, and the place of the anchor is fixed.
const (
	udfSays      = 18
	udfLayout    = 32
	udfAnchor    = 256
	udfPartition = 257
)

// How a structure says which letters it uses, and which rules it follows.
const (
	charset = "\x00OSTA Compressed Unicode"
	domain  = "\x00*OSTA UDF Compliant\x00\x00\x00\x00\x02\x01"
)

// How a piece is there, in the upper two bits of its size.
const (
	written = 0
	hole    = 1
	goesOn  = 3
)

// partition is the part of an image that everything is in. Blocks are counted from its start.
type partition struct{ data []byte }

func (p *partition) grow(blocks int) (at int) {
	at = len(p.data) / block
	p.data = append(p.data, make([]byte, blocks*block)...)
	return at
}

func (p *partition) put(at int, what []byte) { copy(p.data[at*block:], what) }

// Image makes one with these files.
func (u UDF) Image(files map[string]string) []byte {
	root := tree(files, u.Links)
	p := &partition{}
	set := p.grow(1)
	parents := map[*node]*node{root: root}
	for _, n := range root.all() {
		n.data = p.grow(1)
		for _, child := range n.children {
			parents[child] = n
		}
	}
	for _, n := range root.all() {
		body, kind := []byte(n.body), byte(5)
		switch {
		case n.folder:
			body, kind = u.folder(n, parents[n]), 4
		case n.link != "":
			body, kind = path(n.link), 12
		}
		p.put(n.data, u.entry(p, n.data, body, kind))
	}
	d := make([]byte, 512)
	d[32], d[36] = 1, 1 // the character sets, of which there is one
	copy(d[48:], charset)
	copy(d[240:], charset)
	copy(d[400:], place(block, root.data))
	copy(d[416:], domain)
	p.put(set, tagged(d, 256, set))

	image := ISO{}.Image(map[string]string{"README.TXT": Advice})
	image = append(image, make([]byte, udfPartition*block-len(image))...)
	for n, says := range []string{"BEA01", "NSR02", "TEA01"} {
		copy(image[(udfSays+n)*block:], "\x00"+says+"\x01")
	}
	for n, d := range u.layout(len(p.data)/block, set) {
		copy(image[(udfLayout+n)*block:], d)
	}
	anchor := make([]byte, 512)
	copy(anchor[16:], place(8*block, udfLayout))
	copy(image[udfAnchor*block:], tagged(anchor, 2, udfAnchor))
	return append(image, p.data...)
}

// layout is what says where the partition is, and where in it to begin.
func (u UDF) layout(blocks, set int) [][]byte {
	about, volume, partition, end := make([]byte, 512), make([]byte, 446), make([]byte, 512), make([]byte, 512)
	copy(about[24:], "\x08DISC")
	about[55] = 5
	copy(about[72:], "\x080123456789ABCDEFDISC")
	about[199] = 21
	for _, at := range []int{56, 58, 60, 62} {
		binary.LittleEndian.PutUint16(about[at:], 1)
	}

	binary.LittleEndian.PutUint16(partition[20:], 1)
	copy(partition[25:], "+NSR02")
	binary.LittleEndian.PutUint32(partition[184:], 1)
	binary.LittleEndian.PutUint32(partition[188:], udfPartition)
	binary.LittleEndian.PutUint32(partition[192:], uint32(blocks))

	copy(volume[20:], charset)
	copy(volume[84:], "\x08DISC")
	volume[211] = 5
	binary.LittleEndian.PutUint32(volume[212:], block)
	copy(volume[216:], domain)
	copy(volume[248:], place(block, set))
	binary.LittleEndian.PutUint32(volume[264:], 6)
	binary.LittleEndian.PutUint32(volume[268:], 1)
	copy(volume[440:], "\x01\x06\x01\x00\x00\x00")

	return [][]byte{
		tagged(about, 1, udfLayout), tagged(volume, 6, udfLayout+1),
		tagged(partition, 5, udfLayout+2), tagged(end, 8, udfLayout+3),
	}
}

// folder is the names in one. What was deleted from it is still written down.
func (u UDF) folder(n, parent *node) []byte {
	const (
		isFolder  = 0x02
		isDeleted = 0x04
		isAbove   = 0x08
	)
	var names []byte
	add := func(name string, flags byte, at int) {
		id := udfName(name)
		d := make([]byte, (38+len(id)+3)&^3)
		d[16], d[18], d[19] = 1, flags, byte(len(id))
		copy(d[20:], place(block, at))
		copy(d[38:], id)
		names = append(names, tagged(d, 257, n.data)...)
	}
	add("", isFolder|isAbove, parent.data)
	add("deleted.txt", isDeleted, 0)
	if n == parent && u.Loop != "" {
		add(u.Loop, isFolder, n.data)
	}
	for _, child := range n.children {
		var flags byte
		if child.folder {
			flags = isFolder
		}
		add(child.name, flags, child.data)
	}
	return names
}

func udfName(name string) []byte {
	if name == "" {
		return nil
	}
	narrow := []byte{8}
	for _, letter := range name {
		if letter > 0xFF {
			wide := []byte{16}
			for _, unit := range utf16.Encode([]rune(name)) {
				wide = binary.BigEndian.AppendUint16(wide, unit)
			}
			return wide
		}
		narrow = append(narrow, byte(letter))
	}
	return narrow
}

// path is where a link leads, which is written in parts.
func path(target string) []byte {
	var parts []byte
	for part := range strings.SplitSeq(target, "/") {
		id := udfName(part)
		parts = append(parts, 5, byte(len(id)), 0, 0)
		parts = append(parts, id...)
	}
	return parts
}

// entry is the block about a file, whose bytes it puts into the partition.
func (u UDF) entry(p *partition, at int, body []byte, kind byte) []byte {
	const notes = 24 // bytes, which a reader has to go over
	fixed, id := 176, 261
	if u.Extended {
		fixed, id = 216, 266
	}
	d := make([]byte, block)
	binary.LittleEndian.PutUint16(d[20:], 4)
	binary.LittleEndian.PutUint16(d[24:], 1)
	d[27] = kind
	binary.LittleEndian.PutUint32(d[44:], 0x14A5)
	binary.LittleEndian.PutUint16(d[48:], 1)
	binary.LittleEndian.PutUint64(d[56:], uint64(len(body)))
	binary.LittleEndian.PutUint32(d[fixed-8:], notes)

	var form int
	var places []byte
	switch {
	case u.Inside && len(body) <= block-fixed-notes:
		form, places = 3, body
	case u.Long:
		form, places = 1, u.places(p, body)
	default:
		places = u.places(p, body)
	}
	binary.LittleEndian.PutUint16(d[34:], uint16(form))
	binary.LittleEndian.PutUint32(d[fixed-4:], uint32(len(places)))
	copy(d[fixed+notes:], places)
	return tagged(d[:fixed+notes+len(places)], id, at)
}

// places puts bytes into the partition, and is the list of where they are.
func (u UDF) places(p *partition, body []byte) []byte {
	size := u.Extent
	if size == 0 {
		size = 1 << 29
	}
	var list [][]byte
	for len(body) > 0 {
		part := body[:min(size, len(body))]
		body = body[len(part):]
		if u.Holes && strings.Trim(string(part), "\x00") == "" {
			list = append(list, u.place(hole, len(part), 0))
			continue
		}
		at := p.grow(blocks(len(part)))
		p.put(at, part)
		list = append(list, u.place(written, len(part), at))
	}
	return u.chain(p, list)
}

// chain writes a list of places. What an entry has no room for is in a block that its last
// place leads to, and so on from there.
func (u UDF) chain(p *partition, list [][]byte) []byte {
	var here, rest []byte
	if u.Places > 0 && len(list) > u.Places {
		for _, l := range list[:u.Places] {
			here = append(here, l...)
		}
		at := p.grow(1)
		rest = u.chain(p, list[u.Places:])
		d := make([]byte, 24+len(rest))
		binary.LittleEndian.PutUint32(d[20:], uint32(len(rest)))
		copy(d[24:], rest)
		p.put(at, tagged(d, 258, at))
		return append(here, u.place(goesOn, block, at)...)
	}
	for _, l := range list {
		here = append(here, l...)
	}
	return here
}

func (u UDF) place(how, size, at int) []byte {
	d := place(size|how<<30, at)
	if u.Long {
		return d
	}
	return d[:8]
}

func place(size, at int) []byte {
	d := make([]byte, 16)
	binary.LittleEndian.PutUint32(d, uint32(size))
	binary.LittleEndian.PutUint32(d[4:], uint32(at))
	return d
}

// tagged writes in front of a structure what it is, where it is, and two sums over it.
func tagged(d []byte, kind, at int) []byte {
	clear(d[:16])
	binary.LittleEndian.PutUint16(d, uint16(kind))
	binary.LittleEndian.PutUint16(d[2:], 2)
	var crc uint16
	for _, b := range d[16:] {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	binary.LittleEndian.PutUint16(d[8:], crc)
	binary.LittleEndian.PutUint16(d[10:], uint16(len(d)-16))
	binary.LittleEndian.PutUint32(d[12:], uint32(at))
	var sum byte
	for _, b := range d[:16] {
		sum += b
	}
	d[4] = sum
	return d
}
