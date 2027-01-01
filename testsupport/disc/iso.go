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
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
)

// ISO is how an image of ISO 9660 is made. Without either of its extensions the names in it
// are in capitals.
type ISO struct {
	RockRidge bool // names and links as Linux has them
	Joliet    bool // names as Windows has them

	// Links are symbolic links, by path. Only Rock Ridge has them.
	Links map[string]string

	// Moved are folders that are kept in one at the top, because they lie deeper than the
	// eight levels that ISO 9660 allows. Only Rock Ridge can say where they belong.
	Moved []string

	// LongPX has Rock Ridge say what a file is in the later form of that, under the name of
	// the earlier one, as openSUSE's images do.
	LongPX bool

	// Extent is how much of a file is in one piece, if it is to be less than all of it. A
	// file of more than 4 GB is in several.
	Extent int

	// Once has files that are the same be on the disc only once, under all of their names. That
	// is how Debian has its firmware in two folders.
	Once bool

	// Loop is the name of a folder at the top that is the top itself, so that there is no end
	// to what is in it.
	Loop string
}

// Linux is an image like those of the Linux distributions.
var Linux = ISO{RockRidge: true, Joliet: true}

// first is where the folders and files of an image begin. UDF needs the blocks before it.
const first = 40

// movedTo is the folder that others are kept in, and relocated says so in a record, so that
// nobody sees them twice.
const movedTo = "rr_moved"

var relocated = []byte("RE\x04\x01")

// The two trees of folders that an image may have, over the same files.
const (
	primary = iota
	joliet
)

// Image makes one with these files.
func (i ISO) Image(files map[string]string) []byte {
	root := tree(files, i.Links)
	if len(i.Moved) > 0 {
		kept := root.make(movedTo)
		kept.folder = true
		for _, path := range i.Moved {
			folder := root.make(path)
			folder.moved = true
			kept.children = append(kept.children, folder)
		}
	}

	trees := []int{primary}
	if i.Joliet {
		trees = append(trees, joliet)
	}
	everything := root.all()
	next := first
	var tables [2]int
	for _, tree := range trees {
		tables[tree] = next
		next += 2 * blocks(len(i.table(root, tree, binary.LittleEndian)))
		for _, n := range everything {
			if n.folder && n.at[tree] == 0 {
				// Only its size is asked for: where things are is not known yet.
				records, area := i.folder(root, n, tree, 0)
				n.at[tree], n.size[tree] = next, len(records)
				next += blocks(len(records)) + blocks(len(area))
			}
		}
	}
	kept := map[string]int{}
	for _, n := range everything {
		if n.folder {
			continue
		}
		if at, there := kept[n.body]; there && i.Once {
			n.data = at
			continue
		}
		n.data, kept[n.body] = next, next
		next += blocks(len(n.body))
	}

	image := make([]byte, next*block)
	for _, tree := range trees {
		little, big := i.table(root, tree, binary.LittleEndian), i.table(root, tree, binary.BigEndian)
		copy(image[tables[tree]*block:], little)
		copy(image[(tables[tree]+blocks(len(little)))*block:], big)
		d := i.descriptor(root, tree, next)
		both32(d[132:], len(little))
		binary.LittleEndian.PutUint32(d[140:], uint32(tables[tree]))
		binary.BigEndian.PutUint32(d[148:], uint32(tables[tree]+blocks(len(little))))
		copy(image[(16+tree)*block:], d)
		for _, n := range everything {
			if n.folder {
				after := n.at[tree] + blocks(n.size[tree])
				records, area := i.folder(root, n, tree, after)
				copy(image[n.at[tree]*block:], records)
				copy(image[after*block:], area)
			}
		}
	}
	copy(image[(16+len(trees))*block:], "\xffCD001\x01")
	for _, n := range everything {
		copy(image[n.data*block:], n.body)
	}
	return image
}

// descriptor is what an image begins with. It says where the first folder is.
func (i ISO) descriptor(root *node, tree, size int) []byte {
	d := make([]byte, block)
	copy(d, "\x01CD001\x01")
	if tree == joliet {
		d[0] = 2
		copy(d[88:], "%/E")
	}
	copy(d[8:], strings.Repeat(" ", 64))
	copy(d[40:], "DISC")
	both32(d[80:], size)
	both16(d[120:], 1)
	both16(d[124:], 1)
	both16(d[128:], block)
	copy(d[156:], record(root.at[tree], root.size[tree], true, []byte{0}, nil))
	for _, date := range []int{813, 830, 847, 864} {
		copy(d[date:], strings.Repeat("0", 16))
	}
	d[881] = 1
	return d
}

// table is all folders with where they are, level by level, which is where some readers look
// for them.
func (i ISO) table(root *node, tree int, order binary.AppendByteOrder) []byte {
	type listed struct {
		*node
		parent int
		name   []byte
	}
	var table []byte
	list := []listed{{root, 1, []byte{0}}}
	for at := 0; at < len(list); at++ {
		f := list[at]
		table = append(table, byte(len(f.name)), 0)
		table = order.AppendUint32(table, uint32(f.at[tree]))
		table = order.AppendUint16(table, uint16(f.parent))
		table = append(table, f.name...)
		if len(f.name)%2 != 0 {
			table = append(table, 0)
		}
		for index, child := range f.children {
			if child.folder && (!child.moved || f.node.name == movedTo) {
				list = append(list, listed{child, at + 1, i.name(child, tree, index)})
			}
		}
	}
	return table
}

// folder is the records of one, and what did not fit into them, which goes into an area of its
// own that begins at a block.
func (i ISO) folder(root, n *node, tree, area int) (records, more []byte) {
	add := func(r []byte) {
		if left := block - len(records)%block; left < len(r) {
			records = append(records, make([]byte, left)...)
		}
		records = append(records, r...)
	}
	extend := func(room int, entries ...[]byte) []byte {
		if !i.RockRidge || tree == joliet {
			return nil
		}
		return extension(room, entries, &more, area)
	}

	self := [][]byte{i.posix(0o040755)}
	if n == root {
		self = [][]byte{[]byte("SP\x07\x01\xbe\xef\x00"), i.posix(0o040755), reference()}
	}
	add(record(n.at[tree], n.size[tree], true, []byte{0}, extend(220, self...)))
	add(record(n.at[tree], n.size[tree], true, []byte{1}, extend(220, i.posix(0o040755))))

	if n == root && i.Loop != "" {
		add(record(root.at[tree], root.size[tree], true, []byte(i.Loop), extend(200, append(names(i.Loop), i.posix(0o040755))...)))
	}
	for index, child := range n.children {
		name := i.name(child, tree, index)
		mode, target := 0o100644, []byte(nil)
		if child.folder {
			mode = 0o040755
		}
		if child.link != "" {
			mode, target = 0o120777, symlink(child.link)
		}
		entries := append([][]byte{i.posix(mode)}, names(child.name)...)
		entries = append(entries, target)
		if child.name == movedTo {
			entries = append(entries, relocated)
		}
		room := 254 - 34 - len(name)

		switch {
		case child.moved && n.name != movedTo && tree == primary:
			at := make([]byte, 12)
			copy(at, "CL\x0c\x01")
			both32(at[4:], child.at[tree])
			add(record(0, 0, false, name, extend(room, append(entries, at)...)))
		case child.moved && tree == primary:
			add(record(child.at[tree], child.size[tree], true, name, extend(room, append(entries, relocated)...)))
		case child.folder:
			add(record(child.at[tree], child.size[tree], true, name, extend(room, entries...)))
		default:
			for _, r := range i.pieces(child, name, extend(room, entries...)) {
				add(r)
			}
		}
	}
	return append(records, make([]byte, blocks(len(records))*block-len(records))...), more
}

// pieces is the records of a file, of which there are several when it is in several pieces.
func (i ISO) pieces(n *node, name, extension []byte) [][]byte {
	var list [][]byte
	size, at := len(n.body), n.data
	for i.Extent > 0 && size > i.Extent {
		r := record(at, i.Extent, false, name, extension)
		r[25] |= 0x80 // this is not all of it
		list = append(list, r)
		size -= i.Extent
		at += blocks(i.Extent)
	}
	return append(list, record(at, size, false, name, extension))
}

// name is how the base of the standard has a name, or how Joliet has it. Both cut it short.
func (i ISO) name(n *node, tree, index int) []byte {
	if tree == joliet {
		var name []byte
		units := utf16.Encode([]rune(n.name))
		for _, unit := range units[:min(len(units), 64)] {
			name = binary.BigEndian.AppendUint16(name, unit)
		}
		return name
	}
	name := strings.ToUpper(n.name)
	name = name[:min(len(name), 30)]
	if i.RockRidge {
		name = fmt.Sprintf("N%06d", index) // nobody looks at it
	}
	if n.folder {
		return []byte(name)
	}
	if !strings.Contains(name, ".") {
		name += "."
	}
	return []byte(name + ";1")
}

func record(at, size int, folder bool, name, extension []byte) []byte {
	r := make([]byte, 33+len(name)+(len(name)+1)%2, 256)
	both32(r[2:], at)
	both32(r[10:], size)
	copy(r[18:], []byte{126, 12, 24, 12, 0, 0, 0})
	if folder {
		r[25] = 2
	}
	both16(r[28:], 1)
	r[32] = byte(len(name))
	copy(r[33:], name)
	r = append(r, extension...)
	if len(r)%2 != 0 {
		r = append(r, 0)
	}
	r[0] = byte(len(r))
	return r
}

// extension is what Rock Ridge adds to a record. What there is no room for goes into the area,
// with a note of where that is.
func extension(room int, entries [][]byte, area *[]byte, at int) []byte {
	var inside []byte
	entries = slices.DeleteFunc(entries, func(e []byte) bool { return len(e) == 0 })
	if all := slices.Concat(entries...); len(all) <= room {
		return all
	}
	for len(entries) > 0 && len(inside)+len(entries[0])+28 <= room {
		inside = append(inside, entries[0]...)
		entries = entries[1:]
	}
	rest := slices.Concat(entries...)
	if left := block - len(*area)%block; left < len(rest) {
		*area = append(*area, make([]byte, left)...)
	}
	note := make([]byte, 28)
	copy(note, "CE\x1c\x01")
	both32(note[4:], at+len(*area)/block)
	both32(note[12:], len(*area)%block)
	both32(note[20:], len(rest))
	*area = append(*area, rest...)
	return append(inside, note...)
}

// posix says what a file is and who may do what with it.
func (i ISO) posix(mode int) []byte {
	e := make([]byte, 36)
	if i.LongPX {
		e = make([]byte, 44)
	}
	copy(e, "PX")
	e[2], e[3] = byte(len(e)), 1
	both32(e[4:], mode)
	both32(e[12:], 1)
	return e
}

// names is a name as it is written, in several parts if it is long.
func names(name string) [][]byte {
	const most = 120
	var list [][]byte
	for len(name) > most {
		list = append(list, append([]byte{'N', 'M', 5 + most, 1, 1}, name[:most]...))
		name = name[most:]
	}
	return append(list, append([]byte{'N', 'M', byte(5 + len(name)), 1, 0}, name...))
}

func symlink(target string) []byte {
	e := []byte{'S', 'L', 0, 1, 0}
	if strings.HasPrefix(target, "/") {
		e = append(e, 8, 0)
	}
	for part := range strings.SplitSeq(strings.Trim(target, "/"), "/") {
		switch part {
		case ".":
			e = append(e, 2, 0)
		case "..":
			e = append(e, 4, 0)
		default:
			e = append(e, 0, byte(len(part)))
			e = append(e, part...)
		}
	}
	e[2] = byte(len(e))
	return e
}

// reference says that the extension of these records is Rock Ridge.
func reference() []byte {
	id := "RRIP_1991A"
	about := "THE ROCK RIDGE INTERCHANGE PROTOCOL PROVIDES SUPPORT FOR POSIX FILE SYSTEM SEMANTICS"
	source := strings.Repeat("PLEASE CONTACT DISC PUBLISHER FOR SPECIFICATION SOURCE.  ", 2)
	e := []byte{'E', 'R', 0, 1, byte(len(id)), byte(len(about)), byte(len(source)), 1}
	e = append(e, id+about+source...)
	e[2] = byte(len(e))
	return e
}
