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
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/names"
)

// Take copies a few files of a tree to a folder. files has the name that each is to have, and
// the name that it has in the tree. It says how many bytes they were.
func Take(ctx context.Context, tree Tree, files map[string]string, folder string) (int64, error) {
	out, err := newSaver(folder)
	if err != nil {
		return 0, err
	}
	defer out.close()

	var size int64
	var lacks []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		of := clean(files[name])
		file, err := tree.Open(of)
		if errors.Is(err, fs.ErrNotExist) {
			lacks = append(lacks, of)
			continue
		}
		if err != nil {
			return 0, broken(of, err)
		}
		n, err := out.take(ctx, name, of, file)
		if err := errors.Join(err, file.Close()); err != nil {
			return 0, err
		}
		size += n
	}
	if len(lacks) > 0 {
		return 0, apierr.Invalid("The image lacks %s.", names.Some(lacks))
	}
	return size, nil
}

// TakeFromArchive does the same with a .tar.gz while that arrives. It reads no further than
// the last of the files.
//
// The names in the archive are only compared with those that are asked for. None of them
// says where anything is written.
func TakeFromArchive(ctx context.Context, archive io.Reader, files map[string]string, folder string) (int64, error) {
	wanted := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		of := clean(files[name])
		if other, twice := wanted[of]; twice {
			return 0, fmt.Errorf("%s is to be both %s and %s", of, other, name)
		}
		wanted[of] = name
	}
	out, err := newSaver(folder)
	if err != nil {
		return 0, err
	}
	defer out.close()

	notWhole := func(cause error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return apierr.Invalid("The archive is not whole, or it is no .tar.gz.").Because(cause)
	}
	unzipped, err := gzip.NewReader(stoppable{ctx, archive})
	if err != nil {
		return 0, notWhole(err)
	}
	entries := tar.NewReader(io.LimitReader(unzipped, mostBytes))

	var size int64
	for len(wanted) > 0 {
		entry, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return 0, apierr.Invalid("The archive lacks %s.", names.Some(slices.Sorted(maps.Keys(wanted))))
		}
		if err != nil {
			return 0, notWhole(err)
		}
		of := clean(entry.Name)
		name, found := wanted[of]
		if !found || entry.Typeflag != tar.TypeReg {
			continue
		}
		if entry.Size == 0 {
			return 0, apierr.Invalid("The archive has an empty %s.", of)
		}
		if entry.Size > mostBytes-size {
			return 0, errTooMuch() // zeros take no room in an archive, and all of it on a disk
		}
		if err := out.save(name, entries, notWhole); err != nil {
			return 0, err
		}
		size += entry.Size
		delete(wanted, of)
	}
	return size, nil
}

// saver writes files to a folder, and nowhere else whatever they are called.
type saver struct {
	root   *os.Root
	wrote  func(int64) // is told how much each time
	buffer []byte
}

func newSaver(folder string) (*saver, error) {
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	return &saver{root: root, wrote: func(int64) {}, buffer: make([]byte, 1<<20)}, nil
}

func (s *saver) close() { _ = s.root.Close() }

// take saves one file of a tree, under another name.
func (s *saver) take(ctx context.Context, name, of string, file File) (size int64, err error) {
	if size, err = file.Seek(0, io.SeekEnd); err != nil {
		return 0, err
	}
	if size == 0 {
		return 0, apierr.Invalid("The image has an empty %s.", of)
	}
	if size > mostBytes {
		return 0, errTooMuch()
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	return size, s.save(name, stoppable{ctx, file}, func(cause error) error { return broken(of, cause) })
}

// save writes one file, which must not be there yet. How large it can get is known by then.
// What to say when it cannot be read is up to whoever knows where it comes from.
func (s *saver) save(name string, from io.Reader, broken func(cause error) error) (err error) {
	if err := s.root.MkdirAll(path.Dir(name), 0o750); err != nil {
		return err
	}
	file, err := s.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return pour(file, from, s.buffer, s.wrote, broken)
}

// pour copies all of from, and tells each time how much more there is.
func pour(to io.Writer, from io.Reader, buffer []byte, wrote func(int64), broken func(cause error) error) error {
	for {
		n, readErr := from.Read(buffer)
		if _, err := to.Write(buffer[:n]); err != nil {
			return err
		}
		wrote(int64(n))
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return broken(readErr)
		}
	}
}

// stoppable is something to read that ends when nobody wants it any more.
type stoppable struct {
	ctx  context.Context
	from io.Reader
}

func (s stoppable) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.from.Read(p)
}
