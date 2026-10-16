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
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
)

// wim is a file of Windows images. Each image in it is a tree of files, and what is in the
// files is kept once for all of them, by its SHA-1.
type wim struct {
	disc
	table  []byte // what is kept, each in keptSize bytes
	trees  []kept // the images, in their order
	starts int    // the number of the one that starts by itself, if there is one
}

const (
	wimHeader = 208
	wimPart   = 32 << 10 // as much as is packed by itself

	mostKept  = 64 << 20 // bytes of a table. That of Windows Server 2025 has 4 MB
	mostInOne = 64 << 20 // bytes of a file that is read as a whole
)

// headerOf is what a file of Windows images begins with.
func headerOf(file io.ReaderAt) ([]byte, error) {
	header := make([]byte, wimHeader)
	if _, err := file.ReadAt(header, 0); err != nil {
		return nil, fmt.Errorf("it is too short: %w", err)
	}
	if string(header[:8]) != "MSWIM\x00\x00\x00" {
		return nil, errors.New("it is not a file of Windows images")
	}
	return header, nil
}

// kept is where something is in the file, and how large.
type kept struct {
	at, size int64
	whole    int64 // the size once it is unpacked
	packed   bool
	tree     bool // it is an image, and not what is in a file
}

const keptSize = 50

// nothing is in place of a SHA-1 where there is nothing in a file, which is not kept.
var nothing = make([]byte, 20)

// keptAt reads that. A size has seven bytes, and the eighth says what kind of thing it is.
func keptAt(b []byte) kept {
	return kept{
		size: int64(le.Uint64(b) & (1<<56 - 1)), at: int64(le.Uint64(b[8:]) & (1<<62 - 1)), whole: int64(le.Uint64(b[16:]) & (1<<62 - 1)),
		tree: b[7]&2 != 0, packed: b[7]&4 != 0,
	}
}

func openWIM(file disc) (*wim, error) {
	header, err := headerOf(file)
	if err != nil {
		return nil, err
	}
	const packed, asLZX = 0x2, 0x40000
	if kinds := le.Uint32(header[16:]); kinds&packed != 0 && (kinds&asLZX == 0 || le.Uint32(header[20:]) != wimPart) {
		return nil, errors.New("it is packed in a way that this server cannot unpack")
	}
	w := &wim{disc: file, starts: int(le.Uint32(header[120:]))}
	if w.table, err = w.whole(keptAt(header[48:]), mostKept); err != nil {
		return nil, err
	}
	for at := 0; at+keptSize <= len(w.table); at += keptSize {
		if one := keptAt(w.table[at:]); one.tree {
			w.trees = append(w.trees, one)
		}
	}
	return w, nil
}

// open is something that is kept, to read from any place in it.
func (w *wim) open(what kept) io.ReaderAt {
	if !what.packed {
		return io.NewSectionReader(w, what.at, what.size)
	}
	return &unpacker{from: w.disc, of: what, part: -1}
}

// whole reads all of it into memory, if that is not more than somebody expects.
func (w *wim) whole(what kept, most int64) ([]byte, error) {
	if what.whole > most {
		return nil, fmt.Errorf("something in it has %d bytes, which cannot be", what.whole)
	}
	all, err := io.ReadAll(io.NewSectionReader(w.open(what), 0, what.whole))
	if err == nil && int64(len(all)) < what.whole {
		err = errCutShort
	}
	return all, err
}

// unpacker reads something that is packed. That is done in parts, each by itself, so only those
// are unpacked that are read from. It keeps the last, and is for one reader at a time.
type unpacker struct {
	from  disc
	of    kept
	part  int64
	plain []byte
}

func (u *unpacker) ReadAt(p []byte, at int64) (read int, err error) {
	for read < len(p) {
		if at >= u.of.whole {
			return read, io.EOF
		}
		if err := u.turnTo(at / wimPart); err != nil {
			return read, err
		}
		n := copy(p[read:], u.plain[at%wimPart:])
		read, at = read+n, at+int64(n)
	}
	return read, nil
}

// turnTo unpacks a part. In front of the first is a table that says where each of the others
// begins, after that table.
func (u *unpacker) turnTo(part int64) error {
	if u.part == part {
		return nil
	}
	parts, wide := (u.of.whole+wimPart-1)/wimPart, int64(4)
	if u.of.whole > 1<<32 {
		wide = 8
	}
	table := (parts - 1) * wide
	begins := func(n int64) (int64, error) {
		switch n {
		case 0:
			return table, nil
		case parts:
			return u.of.size, nil
		}
		b, err := u.from.read(u.of.at+(n-1)*wide, wide)
		if err != nil {
			return 0, err
		}
		return table + int64(le.Uint64(append(b, 0, 0, 0, 0))&(1<<56-1)), nil
	}
	from, err := begins(part)
	if err != nil {
		return err
	}
	to, err := begins(part + 1)
	if err != nil {
		return err
	}
	size := min(u.of.whole-part*wimPart, wimPart)
	if to <= from || to-from > size || to > u.of.size {
		return errPacked
	}
	packed, err := u.from.read(u.of.at+from, to-from)
	if err != nil {
		return err
	}
	// What would not have become smaller is there as it was.
	if to-from < size {
		if packed, err = unLZX(packed, int(size)); err != nil {
			return err
		}
	}
	u.part, u.plain = part, packed
	return nil
}

// wimTree is the files of one of the images.
type wimTree struct {
	disc // the tree
	in   *wim
	top  wimFile
}

// wimFile is one of them, or a folder.
type wimFile struct {
	name   string
	folder int64  // where what is in it is in the tree, if it is a folder
	sum    []byte // the SHA-1 of what is in it, if it is a file
}

func (f wimFile) called() string { return f.name }

// leastEntry is what a tree says at least of a file, in bytes. Its name comes after that.
const leastEntry = 102

func (t *wimTree) fileAt(b []byte) wimFile {
	const isFolder = 0x10
	one := wimFile{name: windowsText(b[leastEntry:min(leastEntry+int(le.Uint16(b[100:])), len(b))]), sum: b[64:84]}
	if le.Uint32(b[8:])&isFolder != 0 {
		one.folder = int64(le.Uint64(b[16:]) & (1<<62 - 1))
	}
	return one
}

// image is one of the images by its number, of which the first is 1.
func (w *wim) image(number int) (*wimTree, error) {
	if number < 1 || number > len(w.trees) {
		return nil, fmt.Errorf("it has no image %d", number)
	}
	tree := w.trees[number-1]
	t := &wimTree{disc: disc{w.open(tree), tree.whole}, in: w}
	// It begins with who may use which file, and after that is the one folder that has all others.
	size, err := t.read(0, 4)
	if err != nil {
		return nil, err
	}
	top, err := t.read((int64(le.Uint32(size))+7)&^7, leastEntry)
	if err != nil {
		return nil, err
	}
	t.top = t.fileAt(top)
	return t, nil
}

// list is what a folder has in it.
func (t *wimTree) list(folder wimFile) ([]wimFile, error) {
	if folder.folder == 0 {
		return nil, nil // It is empty, or no folder.
	}
	var all []wimFile
	for at := folder.folder; at < folder.folder+mostAtOnce; {
		b, err := t.read(at, 8)
		if err != nil {
			return nil, err
		}
		size := int64(le.Uint64(b) & (1<<62 - 1))
		if size == 0 {
			return all, nil
		}
		if b, err = t.read(at, max(size, leastEntry)); err != nil {
			return nil, err
		}
		one := t.fileAt(b)
		at += (int64(len(b)) + 7) &^ 7
		// There can be more in a file than what it is for, and that comes after it. What it is for
		// is there as well then, as the one without a name.
		for range le.Uint16(b[96:]) {
			if b, err = t.read(at, 38); err != nil {
				return nil, err
			}
			if sum := b[16:36]; le.Uint16(b[36:]) == 0 && !bytes.Equal(sum, nothing) {
				one.sum = sum
			}
			at += (max(int64(le.Uint32(b)), 38) + 7) &^ 7
		}
		all = append(all, one)
	}
	return nil, errors.New("a folder in it has no end")
}

// find goes from a folder to a file or a folder in it.
func (t *wimTree) find(from wimFile, name string) (wimFile, error) {
	for part := range strings.SplitSeq(name, "/") {
		list, err := t.list(from)
		if err != nil {
			return from, err
		}
		next, ok := pick(list, part, wimFile.called)
		if !ok {
			return from, missing(name)
		}
		from = next
	}
	return from, nil
}

// content is what is in a file.
func (t *wimTree) content(of wimFile) ([]byte, error) {
	table := t.in.table
	for at := 0; at+keptSize <= len(table); at += keptSize {
		if bytes.Equal(table[at+30:at+keptSize], of.sum) {
			return t.in.whole(keptAt(table[at:]), mostInOne)
		}
	}
	if bytes.Equal(of.sum, nothing) {
		return nil, nil
	}
	return nil, fmt.Errorf("what is in %s is not there", of.name)
}

// windowsText is text as Windows writes it, with two bytes for each letter.
func windowsText(b []byte) string {
	units := make([]uint16, len(b)/2)
	for n := range units {
		units[n] = le.Uint16(b[2*n:])
	}
	return string(utf16.Decode(units))
}
