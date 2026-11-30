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

package catalogue

import (
	"errors"
	"maps"
	"os"
	"slices"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

// understands is which lists this Netboot can follow. They go on to be read by every Netboot that
// was released, so what a later one brings must not trouble this one: a word that is new is passed
// over. Where a system cannot do without it, the list says that it needs a higher number than this.
const understands = 1

// Renew has a list count that somebody just got, from now on and after the next start. One that is
// older than what this server knows changes nothing.
func (c *Catalogue) Renew(text []byte) error {
	c.renewing.Lock()
	defer c.renewing.Unlock()
	newer, err := c.newer(text)
	if err != nil {
		return apierr.Unavailable("This Netboot can’t read the newest list, and keeps the one that it has: %s.", err)
	}
	if newer.updated.Before(c.Updated()) {
		return nil
	}
	// It takes the place of the last one as a whole, whenever this is cut short.
	if err := os.WriteFile(c.path+".new", text, 0o640); err != nil { //nolint:gosec // anybody may read the same on GitHub
		return err
	}
	if err := os.Rename(c.path+".new", c.path); err != nil {
		return err
	}
	c.now.Store(newer)
	return nil
}

// newer is what counts with a list that may be made for a later Netboot.
func (c *Catalogue) newer(text []byte) (*list, error) {
	said, err := parse(text, false)
	said.leaveOut()
	loads := func(s fileSystem) bool { return s.Kind == "bootloader" && len(s.Releases) > 0 }
	if err == nil && (said.Updated.IsZero() || !slices.ContainsFunc(said.Families, loads)) {
		err = errors.New("it is no list of systems") // such as what a server says that has none
	}
	return c.with(said, err)
}

// leaveOut takes away what only a later Netboot knows what to do with.
func (f *file) leaveOut() {
	f.Families = slices.DeleteFunc(f.Families, func(s fileSystem) bool { return s.Needs > understands })
	for i := range f.Families {
		all := f.Families[i].Releases
		for j := range all {
			r := &all[j]
			r.Arches = slices.DeleteFunc(r.Arches, unheardOf)
			heardOf(r.Megabytes)
			heardOf(r.MirrorURLs)
			heardOf(r.Shim)
			heardOf(r.ArchVariables)
		}
		f.Families[i].Releases = slices.DeleteFunc(all, func(r fileRelease) bool { return r.Needs > understands || len(r.Arches) == 0 })
	}
}

func unheardOf(arch models.Arch) bool { return !slices.Contains(models.Arches, arch) }

func heardOf[V any](of map[models.Arch]V) {
	maps.DeleteFunc(of, func(arch models.Arch, _ V) bool { return unheardOf(arch) })
}
