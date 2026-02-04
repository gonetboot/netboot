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

// Package disc makes small installation images, in the ways that those of Linux and of Windows
// are made, so that a test can say what is on one.
package disc

import (
	"cmp"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// block is the least that anything takes up on a disc.
const block = 2048

// Write puts an image into a file, and says where that is.
func Write(t testing.TB, image []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "image.iso")
	if err := os.WriteFile(path, image, 0o600); err != nil {
		t.Fatalf("write an image: %v", err)
	}
	return path
}

// node is a file, a folder or a link.
type node struct {
	name     string
	body     string
	link     string
	folder   bool
	moved    bool // a folder that is kept somewhere else than where it is seen
	children []*node

	at   [2]int // where it is, in each of the two trees that an image may have
	size [2]int
	data int
}

// tree makes folders of paths. A path with a slash at its end is a folder with nothing in it.
func tree(files, links map[string]string) *node {
	root := &node{folder: true}
	for path, body := range files {
		n := root.make(strings.TrimSuffix(path, "/"))
		n.body, n.folder = body, strings.HasSuffix(path, "/")
	}
	for path, target := range links {
		root.make(path).link = target
	}
	return root
}

// make finds what a path leads to, and makes what is missing on the way there.
func (n *node) make(path string) *node {
	name, rest, deeper := strings.Cut(path, "/")
	at, found := slices.BinarySearchFunc(n.children, name, func(c *node, name string) int { return cmp.Compare(c.name, name) })
	if !found {
		n.children = slices.Insert(n.children, at, &node{name: name})
	}
	child := n.children[at]
	if !deeper {
		return child
	}
	child.folder = true
	return child.make(rest)
}

// all is this and everything below it.
func (n *node) all() []*node {
	list := []*node{n}
	for _, child := range n.children {
		list = append(list, child.all()...)
	}
	return list
}

func blocks(size int) int { return (size + block - 1) / block }

// both32 writes a number the way of Intel and then the other way, as ISO 9660 has them all.
func both32(at []byte, value int) {
	binary.LittleEndian.PutUint32(at, uint32(value))
	binary.BigEndian.PutUint32(at[4:], uint32(value))
}

func both16(at []byte, value int) {
	binary.LittleEndian.PutUint16(at, uint16(value))
	binary.BigEndian.PutUint16(at[2:], uint16(value))
}
