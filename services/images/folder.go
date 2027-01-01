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
	"io/fs"
	"os"
	"path"
	"strings"
)

// folder is the tree of an image that was unpacked. The root that holds it lets no name lead
// out of it, and no link either.
type folder struct{ root *os.Root }

func openFolder(path string) (Tree, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	return folder{root}, nil
}

// find is what a name is on the disk: itself if that is there, or else the same in another case.
func (f folder) find(name string) (string, fs.FileInfo, error) {
	name = cmp.Or(clean(name), ".")
	if info, err := f.root.Stat(name); err == nil {
		return name, info, nil
	}
	found := "."
	for part := range strings.SplitSeq(name, "/") {
		info, err := f.root.Stat(found)
		if err != nil {
			return "", nil, err
		}
		if !info.IsDir() {
			return "", nil, missing(name)
		}
		list, err := fs.ReadDir(f.root.FS(), found)
		if err != nil {
			return "", nil, err
		}
		next, ok := pick(list, part, fs.DirEntry.Name)
		if !ok {
			return "", nil, missing(name)
		}
		found = path.Join(found, next.Name())
	}
	info, err := f.root.Stat(found)
	return found, info, err
}

// Open opens a file. It is the file of the disk itself, which the system can send to somebody
// without it going through this program.
func (f folder) Open(name string) (File, error) {
	found, info, err := f.find(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, missing(name)
	}
	file, err := f.root.Open(found)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// List is what a folder has in it.
func (f folder) List(name string) ([]Entry, error) {
	found, info, err := f.find(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, missing(name)
	}
	list, err := fs.ReadDir(f.root.FS(), found)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(list))
	for _, e := range list {
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		switch {
		case info.IsDir():
			entries = append(entries, Entry{Name: e.Name(), Folder: true})
		case info.Mode().IsRegular():
			entries = append(entries, Entry{Name: e.Name(), Size: info.Size()})
		}
	}
	return entries, nil
}

// Close lets go of the folder.
func (f folder) Close() error { return f.root.Close() }
