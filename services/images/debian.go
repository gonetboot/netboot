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
	"io"
	"slices"
)

// debianReads is what the installer of Debian reads of its disc. The rest is for people, or for
// a machine to start from.
var debianReads = []string{".disk", "dists", "firmware", "pool"}

// What the installer finds in memory besides its disc. Once it has found a disc in a drive it
// asks for more parts of itself, and here nobody else does that. There is no drive to take a disc
// out of again, either. These answers are none of whoever installs the machine, and are not to
// be taken for all that there are.
const (
	debianAnswers = "d-i cdrom-detect/hybrid boolean true\nd-i auto-install/cloak_initrd_preseed boolean true\n"
	debianParts   = "apt-mirror-setup\napt-cdrom-setup\n"
)

// DiscInMemory writes the disc that Debian’s installer is on as an archive that a kernel unpacks
// into memory, after the one that the installer itself is in.
//
// The installer takes all that it installs from a disc in a drive, and a machine that starts
// from the network has none. But what is at /cdrom already is a disc to it.
//
// How far it is, is told as Unpack does.
func DiscInMemory(ctx context.Context, tree Tree, to io.Writer, tell func(Progress)) (Progress, error) {
	if tell == nil {
		tell = func(Progress) {}
	}
	tree, out := part{tree, debianReads}, newArchive(to)
	is, err := lookThrough(ctx, tree, out.expect)
	if err != nil {
		return Progress{}, err
	}

	tell(is)
	for _, write := range []func() error{
		func() error { return out.text("preseed.cfg", debianAnswers) },
		func() error { return out.folder("var/lib/anna-install") },
		func() error { return out.text("var/lib/anna-install/queue", debianParts) },
		func() error { return out.folder("cdrom") },
		func() error {
			return walk(ctx, tree, "", 0, func(name string, e Entry) error {
				if e.Folder {
					return out.folder("cdrom/" + name)
				}
				is.Files++
				return out.file(ctx, "cdrom/"+name, tree, name, e, func(n int64) { is.Bytes += n; tell(is) })
			})
		},
		out.close,
	} {
		if err := write(); err != nil {
			return is, err
		}
	}
	tell(is)
	return is, nil
}

// part is some of the folders at the top of a tree, and nothing else that is there.
type part struct {
	Tree
	folders []string
}

func (p part) List(folder string) ([]Entry, error) {
	list, err := p.Tree.List(folder)
	if clean(folder) == "" {
		list = slices.DeleteFunc(slices.Clone(list), func(e Entry) bool { return !slices.Contains(p.folders, e.Name) })
	}
	return list, err
}
