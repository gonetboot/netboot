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

package disc

import (
	"crypto/sha1"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// WindowsServer is what the install.wim of Windows Server 2025 says that it can install, down
// to what matters. Microsoft gives the two without a desktop the names that the edition has,
// and does not say in them that there is none.
const WindowsServer = `<WIM><TOTALBYTES>5189130240</TOTALBYTES>` +
	`<IMAGE INDEX="1"><WINDOWS><EDITIONID>ServerStandard</EDITIONID><INSTALLATIONTYPE>Server Core</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERSTANDARDCORE</NAME><FLAGS>ServerStandardCore</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Standard</DISPLAYNAME></IMAGE>` +
	`<IMAGE INDEX="2"><WINDOWS><EDITIONID>ServerStandard</EDITIONID><INSTALLATIONTYPE>Server</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERSTANDARD</NAME><FLAGS>ServerStandard</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Standard (Desktop Experience)</DISPLAYNAME></IMAGE>` +
	`<IMAGE INDEX="3"><WINDOWS><EDITIONID>ServerDatacenter</EDITIONID><INSTALLATIONTYPE>Server Core</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERDATACENTERCORE</NAME><FLAGS>ServerDataCenterCore</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Datacenter</DISPLAYNAME></IMAGE>` +
	`<IMAGE INDEX="4"><WINDOWS><EDITIONID>ServerDatacenter</EDITIONID><INSTALLATIONTYPE>Server</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERDATACENTER</NAME><FLAGS>ServerDataCenter</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Datacenter (Desktop Experience)</DISPLAYNAME></IMAGE>` +
	`</WIM>`

// Wide is text as Windows writes it, with two bytes for each letter.
func Wide(text string) string {
	var b []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		b = binary.LittleEndian.AppendUint16(b, unit)
	}
	return string(b)
}

// wim is a file of Windows images that is being written.
type wim struct {
	data  []byte
	table []byte // what is in it, and where
}

func newWIM() *wim {
	w := &wim{data: make([]byte, 208)}
	copy(w.data, "MSWIM\x00\x00\x00")
	return w
}

// add puts something at the end, and has the header say at a place where that is.
func (w *wim) add(what []byte, place int) string {
	copy(w.data[place:], w.where(what))
	w.data = append(w.data, what...)
	return string(w.data)
}

// where is what is said of something that comes at the end: its size, what it is, its place, and
// its size once more, which is another when it is packed.
func (w *wim) where(what []byte) []byte {
	at := binary.LittleEndian.AppendUint64(nil, uint64(len(what)))
	at[7] = 2 // that it is about the images, and not in one
	at = binary.LittleEndian.AppendUint64(at, uint64(len(w.data)))
	return binary.LittleEndian.AppendUint64(at, uint64(len(what)))
}

// WIM is a file of Windows images with nothing in it but what describes them.
func WIM(description string) string { return newWIM().add([]byte(Wide("\uFEFF"+description)), 72) }

// WIMOf is one of images that have files in them, and starts is the number of the one that starts
// by itself. Nothing is packed. A name with a colon is something beside what is in a file, as in
// a file.txt:Zone.Identifier.
func WIMOf(starts int, images ...map[string]string) string {
	w := newWIM()
	binary.LittleEndian.PutUint32(w.data[120:], uint32(starts))
	for _, files := range images {
		// Who may use which file comes first, of which there is nothing.
		w.keep(w.folder(binary.LittleEndian.AppendUint64(nil, 8), &node{children: []*node{tree(files, nil)}}), 2)
	}
	return w.add(w.table, 48)
}

// keep adds what is in a file, or an image, and gives its SHA-1.
func (w *wim) keep(what []byte, kind byte) []byte {
	sum := sha1.Sum(what)
	at := w.where(what)
	at[7] = kind
	w.table = append(append(append(w.table, at...), 1, 0, 1, 0, 0, 0), sum[:]...)
	w.data = append(w.data, what...)
	return sum[:]
}

// folder writes what is in one, and then the same for each folder in there.
func (w *wim) folder(tree []byte, n *node) []byte {
	at := map[*node]int{}
	for i, child := range n.children {
		if strings.Contains(child.name, ":") {
			continue // It is written with its file, which is in front of it.
		}
		at[child] = len(tree)
		var beside []*node
		for _, next := range n.children[i+1:] {
			if strings.HasPrefix(next.name, child.name+":") {
				beside = append(beside, next)
			}
		}
		tree = append(tree, w.entry(child, beside)...)
	}
	tree = append(tree, make([]byte, 8)...)
	for _, child := range n.children {
		if child.folder {
			binary.LittleEndian.PutUint64(tree[at[child]+16:], uint64(len(tree)))
			tree = w.folder(tree, child)
		}
	}
	return tree
}

// entry is what a tree says of a file, or of a folder but for where that is.
func (w *wim) entry(n *node, beside []*node) []byte {
	named := func(b []byte, at int, name string) []byte {
		binary.LittleEndian.PutUint16(b[at:], uint16(len(Wide(name))))
		b = append(append(b, Wide(name)...), 0, 0)
		b = append(b, make([]byte, -len(b)&7)...)
		binary.LittleEndian.PutUint64(b, uint64(len(b)))
		return b
	}
	b := make([]byte, 102)
	var sum []byte
	if n.folder {
		b[8] = 0x10
	} else if n.body != "" {
		sum = w.keep([]byte(n.body), 0)
	}
	if len(beside) == 0 {
		copy(b[64:], sum)
		return named(b, 100, n.name)
	}
	// With more than one thing in it, all of them come after it, and what it is for has no name.
	binary.LittleEndian.PutUint16(b[96:], uint16(1+len(beside)))
	b = named(b, 100, n.name)
	for _, one := range append([]*node{{body: n.body}}, beside...) {
		_, name, _ := strings.Cut(one.name, ":")
		stream := make([]byte, 38)
		copy(stream[16:], w.keep([]byte(one.body), 0))
		b = append(b, named(stream, 36, name)...)
	}
	return b
}
