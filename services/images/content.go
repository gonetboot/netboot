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
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
)

// errCutShort is an image that ends before it should, as half a download does.
var errCutShort = errors.New("the image ends too early")

// disc is an image as it is read, before anything is known of what is in it.
type disc struct {
	io.ReaderAt
	size int64
}

// ReadAt reads what has to be there. That an image has got shorter must not look like the end
// of a file in it.
func (d disc) ReadAt(p []byte, at int64) (int, error) {
	n, err := d.ReaderAt.ReadAt(p, at)
	if n < len(p) && errors.Is(err, io.EOF) {
		err = errCutShort
	}
	return n, err
}

// blockSize is the least that anything takes up in an image, in both formats. Numbers in it
// have their lowest byte first.
const blockSize = 2048

var le = binary.LittleEndian

// mostAtOnce is how large a folder may be, which is read as a whole. That is enough for four
// times the files that a real image has in one.
const mostAtOnce = 4 << 20

// read takes a part of the image into memory, if there is so much of it.
func (d disc) read(at, size int64) ([]byte, error) {
	if size < 0 || size > mostAtOnce {
		return nil, fmt.Errorf("%d bytes at once, which no image needs", size)
	}
	if at < 0 || at > d.size-size {
		return nil, errCutShort
	}
	part := make([]byte, size)
	_, err := d.ReadAt(part, at)
	return part, err
}

func (d disc) block(number int64) ([]byte, error) { return d.read(number*blockSize, blockSize) }

// piece is a run of a file's bytes, and where in the image it is.
type piece struct {
	from int64 // in the file
	at   int64 // in the image, or nowhere
	size int64
}

// nowhere is the place of a piece that is all zeros, so that nobody wrote it down.
const nowhere = -1

// content is a file's bytes, wherever they are in the image.
type content struct {
	image  disc
	pieces []piece
	size   int64
}

// add puts a piece at the end of a file. Where an empty one is said to be means nothing.
func (c *content) add(at, size int64) error {
	if size == 0 {
		return nil
	}
	if at != nowhere && (at < 0 || at > c.image.size-size) {
		return errCutShort
	}
	c.pieces = append(c.pieces, piece{from: c.size, at: at, size: size})
	c.size += size
	return nil
}

// ReadAt reads from any place in the file.
func (c *content) ReadAt(p []byte, off int64) (read int, err error) {
	at, found := slices.BinarySearchFunc(c.pieces, off, func(p piece, off int64) int { return cmp.Compare(p.from, off) })
	if !found {
		at-- // it is within the piece before
	}
	for ; at >= 0 && at < len(c.pieces) && read < len(p); at++ {
		piece := c.pieces[at]
		into := off + int64(read) - piece.from
		part := p[read:min(int64(len(p)), int64(read)+max(piece.size-into, 0))]
		if piece.at == nowhere {
			clear(part)
			read += len(part)
			continue
		}
		n, err := c.image.ReadAt(part, piece.at+into)
		read += n
		if n < len(part) {
			return read, err
		}
	}
	if read < len(p) {
		return read, io.EOF
	}
	return read, nil
}

// opened is a file that somebody reads. The image stays open for whoever else does.
type opened struct{ *io.SectionReader }

func (c *content) open() File { return opened{io.NewSectionReader(c, 0, c.size)} }

func (opened) Close() error { return nil }
