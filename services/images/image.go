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
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
)

// volume is what is in an image, in one of the two formats there are.
type volume interface {
	// list reads what a folder has in it. What cannot be asked for by a name is left out.
	list(folder node) ([]node, error)

	// content finds the places that a file is in.
	content(file node) (*content, error)
}

// node is an entry, with where it is.
type node struct {
	Entry
	at     int64   // the block that says what is in it. No two folders share one
	pieces []piece // the places of a file, where its folder says so
}

// image is the tree of an image that is one large file.
type image struct {
	file   io.Closer
	volume volume
	top    node

	mu    sync.Mutex
	known map[int64][]node // folders that were read, by where they are
	held  int              // how many entries those have
}

// mostHeld is how many entries are kept in memory, of all folders together. The largest images
// have half as many.
const mostHeld = 20_000

// openImage opens an image in either format. UDF comes first: where an image has both, as
// those of Windows do, the other one is a note that says to look at the first.
func openImage(d disc, file io.Closer) (Tree, error) {
	volume, top, udfErr := openUDF(d)
	if udfErr != nil {
		var isoErr error
		if volume, top, isoErr = openISO(d); isoErr != nil {
			return nil, errors.Join(udfErr, isoErr)
		}
	}
	return &image{file: file, volume: volume, top: top, known: map[int64][]node{}}, nil
}

// folder is what one has in it. It is kept, as the same few are asked for all the time.
func (i *image) folder(folder node) ([]node, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if list, ok := i.known[folder.at]; ok {
		return list, nil
	}
	list, err := i.volume.list(folder)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(list, func(a, b node) int { return cmp.Compare(a.Name, b.Name) })
	if i.held += len(list); i.held > mostHeld {
		clear(i.known)
		i.held = len(list)
	}
	i.known[folder.at] = list
	return list, nil
}

func (i *image) find(name string) (node, error) {
	at := i.top
	for part := range strings.SplitSeq(clean(name), "/") {
		if part == "" {
			break // the top itself
		}
		if !at.Folder {
			return node{}, missing(name)
		}
		list, err := i.folder(at)
		if err != nil {
			return node{}, err
		}
		next, ok := pick(list, part, func(n node) string { return n.Name })
		if !ok {
			return node{}, missing(name)
		}
		at = next
	}
	return at, nil
}

// Open opens a file.
func (i *image) Open(name string) (File, error) {
	found, err := i.find(name)
	if err != nil {
		return nil, err
	}
	if found.Folder {
		return nil, missing(name)
	}
	content, err := i.volume.content(found)
	if err != nil {
		return nil, err
	}
	return content.open(), nil
}

// List is what a folder has in it.
func (i *image) List(folder string) ([]Entry, error) {
	found, err := i.find(folder)
	if err != nil {
		return nil, err
	}
	if !found.Folder {
		return nil, missing(folder)
	}
	list, err := i.folder(found)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, len(list))
	for n := range list {
		entries[n] = list[n].Entry
	}
	return entries, nil
}

// Close closes the image.
func (i *image) Close() error { return i.file.Close() }
