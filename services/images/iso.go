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
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf16"
)

// iso reads ISO 9660, which is what Linux comes in. Its names are in capitals, and so there are
// two extensions to it: Rock Ridge has the names, links and modes of Linux, and Joliet has a
// second set of folders with the names of Windows. The standard is ECMA-119.
type iso struct {
	disc      disc
	rockRidge bool
	joliet    bool
}

// What the first byte says that a block at the beginning of an image is.
const (
	isoPrimary       = 1
	isoSupplementary = 2
	isoTerminator    = 255
)

// The flags of a record that matter here.
const (
	isoFolder  = 0x02
	isoAttends = 0x04 // it belongs to the file beside it, and is a Mac’s
	isoGoesOn  = 0x80 // the next record is about more of the same file
)

// isoLeast is as short as a record can be.
const isoLeast = 34

// openISO finds the top folder of an image, in the way of names that says the most.
func openISO(d disc) (volume, node, error) {
	var primary, joliet []byte
	const most = 64 // a real one has four
	for at := range int64(most) {
		block, err := d.block(16 + at)
		if err != nil {
			return nil, node{}, err
		}
		if string(block[1:6]) != "CD001" || block[0] == isoTerminator {
			break
		}
		switch {
		case block[0] == isoPrimary && primary == nil:
			primary = block
		case block[0] == isoSupplementary && string(block[88:90]) == "%/":
			joliet = block
		}
	}
	if primary == nil {
		return nil, node{}, errors.New("not ISO 9660")
	}
	if size := le.Uint16(primary[128:]); size != blockSize {
		return nil, node{}, fmt.Errorf("blocks of %d bytes, which no installation image has", size)
	}

	top := isoTop(primary)
	about, err := d.block(top.at)
	if err != nil {
		return nil, node{}, err
	}
	i := &iso{disc: d, rockRidge: string(about[isoLeast:isoLeast+6]) == "SP\x07\x01\xbe\xef"}
	if !i.rockRidge && joliet != nil {
		i.joliet, top = true, isoTop(joliet)
	}
	return i, top, nil
}

func isoTop(descriptor []byte) node {
	return node{Folder: true, at: int64(le.Uint32(descriptor[158:]))}
}

// list reads a folder, which is one record after another.
func (i *iso) list(folder node) ([]node, error) {
	// The first is about the folder itself, and says how large it is.
	about, err := i.disc.block(folder.at)
	if err != nil {
		return nil, err
	}
	if about[0] < isoLeast || string(about[32:34]) != "\x01\x00" {
		return nil, fmt.Errorf("there is no folder at block %d", folder.at)
	}
	records, err := i.disc.read(folder.at*blockSize, int64(le.Uint32(about[10:])))
	if err != nil {
		return nil, err
	}

	var list []node
	var goesOn, kept bool // of the record before
	for at := 0; at < len(records); {
		length := int(records[at])
		if length == 0 {
			at = (at/blockSize + 1) * blockSize // no record goes over the end of a block
			continue
		}
		if length < isoLeast || at+length > len(records) || isoLeast-1+int(records[at+32]) > length {
			return nil, errors.New("a folder has a record in it that is broken")
		}
		record := records[at : at+length]
		at += length

		place := piece{at: int64(le.Uint32(record[2:])) * blockSize, size: int64(le.Uint32(record[10:]))}
		if goesOn {
			if last := len(list) - 1; kept {
				list[last].Size += place.size
				list[last].pieces = append(list[last].pieces, place)
			}
			goesOn = record[25]&isoGoesOn != 0
			continue
		}
		var n node
		if n, kept, err = i.entry(record); err != nil {
			return nil, err
		}
		if kept {
			if !n.Folder {
				n.Size, n.Place, n.pieces = place.size, place.at, []piece{place}
			}
			list = append(list, n)
		}
		goesOn = record[25]&isoGoesOn != 0
	}
	return list, nil
}

// entry is what a record is about, if that is something to be kept.
func (i *iso) entry(record []byte) (n node, keep bool, err error) {
	flags, called := record[25], record[33:33+int(record[32])]
	if string(called) == "\x00" || string(called) == "\x01" || flags&isoAttends != 0 {
		return node{}, false, nil // the folder itself, and the one above it
	}
	n.Folder, n.at = flags&isoFolder != 0, int64(le.Uint32(record[2:]))
	n.Name = string(called)
	if i.joliet {
		n.Name = wide(called)
	}
	n.Name = isoName(n.Name, n.Folder)
	if !i.rockRidge {
		return n, plain(n.Name), nil
	}

	begins := 33 + len(called) + (len(called)+1)%2 // it is at an even place
	said, err := i.extension(record[min(begins, len(record)):])
	if err != nil {
		return node{}, false, err
	}
	if said.name != "" {
		n.Name = said.name
	}
	if said.kept != 0 {
		n.Folder, n.at = true, said.kept
	}
	return n, !said.link && !said.moved && plain(n.Name), nil
}

// isoName is a name without the version that the standard has files end in.
func isoName(name string, folder bool) string {
	if folder {
		return name
	}
	for _, end := range []string{";1", "."} {
		if len(name) > len(end) && name[len(name)-len(end):] == end {
			name = name[:len(name)-len(end)]
		}
	}
	return name
}

// wide reads letters of two bytes each, the higher one first.
func wide(raw []byte) string {
	units := make([]uint16, len(raw)/2)
	for at := range units {
		units[at] = binary.BigEndian.Uint16(raw[2*at:])
	}
	return string(utf16.Decode(units))
}

// rockRidge is what that says about a file.
type rockRidge struct {
	name  string
	link  bool  // a symbolic link, or anything else that is no file and no folder
	kept  int64 // a folder's place, if that is somewhere else because it lies too deep
	moved bool  // the place where such a folder is kept. It is seen where it belongs
}

// extension reads what Rock Ridge has added to a record. That goes on somewhere else if there
// is no room for it, which is so for long names.
func (i *iso) extension(area []byte) (rockRidge, error) {
	const (
		most    = 8 // places that it goes on in. Real images need one
		kinds   = 0o170000
		file    = 0o100000
		aFolder = 0o040000
		fixed   = 4 // bytes, before what an addition says
	)
	var said rockRidge
	for range most {
		var next []byte
		for len(area) >= fixed && int(area[2]) >= fixed && int(area[2]) <= len(area) {
			kind, says := string(area[:2]), area[fixed:area[2]]
			area = area[area[2]:]
			switch {
			case kind == "NM" && len(says) > 1:
				said.name += string(says[1:])
			case kind == "PX" && len(says) >= 4:
				if mode := le.Uint32(says) & kinds; mode != file && mode != aFolder {
					said.link = true
				}
			case kind == "SL":
				said.link = true
			case kind == "CL" && len(says) >= 4:
				said.kept = int64(le.Uint32(says))
			case kind == "RE":
				said.moved = true
			case kind == "CE" && len(says) >= 20:
				size := int64(le.Uint32(says[16:]))
				if size > blockSize {
					return said, errors.New("what belongs to a record goes on for more than a block")
				}
				var err error
				if next, err = i.disc.read(int64(le.Uint32(says))*blockSize+int64(le.Uint32(says[8:])), size); err != nil {
					return said, err
				}
			}
		}
		if len(next) == 0 {
			return said, nil
		}
		area = next
	}
	return said, errors.New("what belongs to a record goes on without an end")
}

// content is where a file is, which its records have said already.
func (i *iso) content(file node) (*content, error) {
	c := &content{image: i.disc}
	for _, piece := range file.pieces {
		if err := c.add(piece.at, piece.size); err != nil {
			return nil, err
		}
	}
	return c, nil
}
