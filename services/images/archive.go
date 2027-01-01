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
	"context"
	"fmt"
	"io"
	"math"

	"github.com/gonetboot/netboot/apierr"
)

// archive is written for a kernel, which unpacks it into memory when it starts. The format is
// the one of cpio that is called newc: one file after another, each with numbers in front that
// say what it is, and at the end one with a name that no file has.
type archive struct {
	to     io.Writer
	buffer []byte
	number int           // of the file before
	names  map[place]int // how many names a file has
	known  map[place]int // the number that a file has by the first of them
}

// place is where a file is on its disc. What has the same one is the same file under another
// name.
type place struct{ at, size int64 }

// What a file is, and who may do what with it. All of them are from the first second of the year
// 2000, so that an image makes the same archive whenever it is packed.
const (
	aFolder = 0o040755
	aFile   = 0o100644
	made    = 946_684_800
)

func newArchive(to io.Writer) *archive {
	return &archive{to: to, buffer: make([]byte, 1<<20), names: map[place]int{}, known: map[place]int{}}
}

// expect says that a file is going to come, so that it is known by then how many names it has.
func (a *archive) expect(e Entry) { a.names[place{e.Place, e.Size}]++ }

func (a *archive) folder(name string) error {
	a.number++
	return a.begin(name, aFolder, a.number, 2, 0)
}

// text is a file that nobody has on a disc.
func (a *archive) text(name, body string) error {
	a.number++
	if err := a.begin(name, aFile, a.number, 1, int64(len(body))); err != nil {
		return err
	}
	_, err := a.to.Write(filled([]byte(body)))
	return err
}

// file takes one from a tree. What it has in it is only there once, whatever number of names it
// has. wrote is told how much of it is there, each time that there is more.
func (a *archive) file(ctx context.Context, name string, tree Tree, of string, e Entry, wrote func(int64)) error {
	if e.Size > math.MaxUint32 {
		return apierr.Invalid("%s in this image has more than 4 GB, and no installer gets that into memory.", of)
	}
	at, names := place{e.Place, e.Size}, 1
	if e.Place != 0 && e.Size != 0 {
		names = a.names[at]
	}
	if number, ok := a.known[at]; ok && names > 1 {
		wrote(e.Size)
		return a.begin(name, aFile, number, names, 0)
	}

	a.number++
	a.known[at] = a.number
	if err := a.begin(name, aFile, a.number, names, e.Size); err != nil {
		return err
	}
	file, err := tree.Open(of)
	if err != nil {
		return broken(of, err)
	}
	defer func() { _ = file.Close() }()
	if err := pour(a.to, stoppable{ctx, file}, a.buffer, wrote, func(cause error) error { return broken(of, cause) }); err != nil {
		return err
	}
	_, err = a.to.Write(make([]byte, -e.Size&3))
	return err
}

func (a *archive) close() error { return a.begin("TRAILER!!!", 0, 0, 1, 0) }

// begin writes what is in front of a file.
func (a *archive) begin(name string, mode, number, names int, size int64) error {
	const nobody, device = 0, 0
	_, err := a.to.Write(filled(fmt.Appendf(nil, "070701%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%s\x00",
		number, mode, nobody, nobody, names, made, size, device, device, device, device, len(name)+1, 0, name)))
	return err
}

// filled is a part of an archive with as many zeros after it as it takes for the next one to
// begin where four goes into.
func filled(part []byte) []byte { return append(part, make([]byte, -len(part)&3)...) }
