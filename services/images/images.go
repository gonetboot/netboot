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

// Package images reads installation images, and says what they are.
//
// An image is opened as a tree of files, whether it is an ISO as it was published or a folder
// that one was unpacked into. Everything else here asks the tree: which system it is and how
// that boots, what a Windows image can install, and for the files themselves.
//
// What is in an image was written by somebody else, and may be broken or made to do harm. No
// size in one is believed before it was held against what is really there, and nothing in one
// can do more than have it refused.
package images

import (
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/gonetboot/netboot/apierr"
)

// Tree is the files of an image.
//
// A name may be given with or without a slash in front, and with the slashes of Windows. Where
// nothing is called exactly so, the case of its letters does not matter, because Windows asks
// for boot/bcd and has Boot/BCD.
type Tree interface {
	// Open opens a file. One that is not there is an fs.ErrNotExist, and so is a folder.
	Open(name string) (File, error)

	// List is what a folder has in it, by name. The top of the tree is "". Links are left out:
	// nothing that boots or installs needs one, and where they lead is up to the image.
	List(folder string) ([]Entry, error)

	// Close is for when nobody reads any more. The files that are open may end with it.
	Close() error
}

// File is a file of a tree. It can be read from any place in it, as somebody who fetches a
// part of it wants.
type File interface {
	io.ReadSeekCloser
	io.ReaderAt
}

// Entry is something in a folder: a file, or another folder.
type Entry struct {
	Name   string
	Folder bool
	Size   int64 // of a file, in bytes

	// Place is where a file begins in its image, if anything says that. A file that has two
	// names is at the same place under both.
	Place int64
}

// Open opens an image, or a folder that one was unpacked into.
func Open(path string) (Tree, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return openFolder(path)
	}
	if !info.Mode().IsRegular() {
		return nil, notAnImage(nil)
	}
	file, err := os.Open(path) //nolint:gosec // whoever calls this says which image it is
	if err != nil {
		return nil, err
	}
	tree, err := openImage(disc{ReaderAt: file, size: info.Size()}, file)
	if err != nil {
		_ = file.Close()
		return nil, notAnImage(err)
	}
	return tree, nil
}

func notAnImage(cause error) error {
	return apierr.Invalid("This is not an installation image, or it is broken.").Because(cause)
}

// clean is a name without what means nothing in it. A climb ends at the top of the tree, as
// there is nothing above that.
func clean(name string) string {
	return strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(name, `\`, "/")), "/")
}

// plain reports whether something can be called this. An image can have names that lead
// somewhere else, and those are not for use.
func plain(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

// pick finds a name among others: exactly as it is written, or else in another case.
func pick[E any](list []E, name string, of func(E) string) (found E, ok bool) {
	for _, e := range list {
		if of(e) == name {
			return e, true
		}
	}
	for _, e := range list {
		if strings.EqualFold(of(e), name) {
			return e, true
		}
	}
	return found, false
}

func missing(name string) error {
	return &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
