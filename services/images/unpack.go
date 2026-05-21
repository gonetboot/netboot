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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"github.com/gonetboot/netboot/apierr"
)

// How much an image may have in it. A small one that somebody made for it could otherwise fill
// the disk, or have a folder that is in itself. No real one comes near.
const (
	mostBytes   = 64 << 30
	mostEntries = 500_000 // files and folders
	mostDeep    = 32      // folders in folders
)

// Progress is how far unpacking is. What there is altogether is known from the start.
type Progress struct {
	Files, AllFiles int
	Bytes, AllBytes int64
}

// Unpack writes all files of a tree to a folder. It is made if there is none, and has to be
// empty. Nothing is written outside of it.
//
// How far it is, is told before the first file and then after every megabyte, so whoever is
// told must not take long. When it ends early, what is there by then is left for the caller to
// delete.
func Unpack(ctx context.Context, tree Tree, folder string, tell func(Progress)) (Progress, error) {
	if tell == nil {
		tell = func(Progress) {}
	}
	is, err := lookThrough(ctx, tree, func(Entry) {})
	if err != nil {
		return Progress{}, err
	}
	if there, err := os.ReadDir(folder); err == nil && len(there) > 0 {
		return Progress{}, fmt.Errorf("unpack to %s: it is not empty", folder)
	}
	out, err := newSaver(folder)
	if err != nil {
		return Progress{}, err
	}
	defer out.close()
	out.wrote = func(n int64) { is.Bytes += n; tell(is) }

	tell(is)
	err = walk(ctx, tree, "", 0, func(name string, e Entry) error {
		if e.Folder {
			if err := out.root.Mkdir(name, 0o750); !errors.Is(err, fs.ErrExist) {
				return err
			}
			return nil
		}
		file, err := tree.Open(name)
		if err != nil {
			return broken(name, err)
		}
		defer func() { _ = file.Close() }()
		err = out.save(name, stoppable{ctx, file}, func(cause error) error { return broken(name, cause) })
		if errors.Is(err, fs.ErrExist) {
			// Two names that differ in case are one on some disks. The first is what is opened
			// in the image too.
			out.wrote(e.Size)
			err = nil
		}
		is.Files++
		return err
	})
	tell(is)
	return is, err
}

// lookThrough finds out how much there is, and whether all of it can be read, before anything
// is written. Half a download is refused here, and not after an hour. Each file is told of.
func lookThrough(ctx context.Context, tree Tree, tell func(Entry)) (Progress, error) {
	var all Progress
	entries := 0
	err := walk(ctx, tree, "", 0, func(name string, e Entry) error {
		if entries++; entries > mostEntries {
			return apierr.Invalid("There are more files in this than in any real image.")
		}
		if e.Folder {
			return nil
		}
		if e.Size > mostBytes-all.AllBytes {
			return errTooMuch()
		}
		tell(e)
		all.AllFiles++
		all.AllBytes += e.Size
		file, err := tree.Open(name)
		if err != nil {
			return broken(name, err)
		}
		return file.Close()
	})
	return all, err
}

// walk visits everything in a folder of a tree, and a folder before what is in it.
func walk(ctx context.Context, tree Tree, folder string, deep int, visit func(string, Entry) error) error {
	if deep > mostDeep {
		return apierr.Invalid("This image has folders in folders without an end, which no real one has.")
	}
	list, err := tree.List(folder)
	if err != nil {
		return broken(cmp.Or(folder, "the list of its files"), err)
	}
	for _, e := range list {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := path.Join(folder, e.Name)
		if err := visit(name, e); err != nil {
			return err
		}
		if e.Folder {
			if err := walk(ctx, tree, name, deep+1, visit); err != nil {
				return err
			}
		}
	}
	return nil
}

func errTooMuch() error {
	return apierr.Invalid("There is more than %d GB in this, which no real image has.", mostBytes>>30)
}

// broken is what to tell somebody whose image cannot be read. That it was stopped is no fault
// of the image.
func broken(name string, cause error) error {
	switch {
	case errors.Is(cause, context.Canceled), errors.Is(cause, context.DeadlineExceeded):
		return cause
	case errors.Is(cause, errCutShort):
		return apierr.Invalid("This image is not whole: it ends before %s does.", name).Because(cause)
	default:
		return apierr.Invalid("This image is broken: %s cannot be read.", name).Because(cause)
	}
}
