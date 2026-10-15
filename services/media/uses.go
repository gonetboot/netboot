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

package media

import (
	"context"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/states"
)

// use is a boot entry that has something of a system here.
type use struct {
	id   uint64
	name string
	// loads is the files of that system that it starts from, and mentions what its command line
	// and its script have of it. Not all of that needs to be a file.
	loads, mentions []string
}

// boots reports whether it is made for that system. One that only mentions it may be a script
// that lets somebody choose from several.
func (u use) boots() bool { return u.loads != nil }

type usedBy []use // the oldest first

// mentioned finds what is of this server in a command line and in a script. What has a host
// before it is somebody else's.
var mentioned = regexp.MustCompile(`(?:^|[\s"'=}])` + at + `([A-Za-z0-9._-]+)([^\s"'=}]*)`)

// uses is all boot entries that have something of a system here, by the slug of that.
func (s *Service) uses(ctx context.Context) (map[string]usedBy, error) {
	return uses(s.DB.WithContext(ctx))
}

func uses(tx *gorm.DB) (map[string]usedBy, error) {
	var all []models.BootEntry
	err := tx.Select("id", "name", "kernel", "initrds", "shim", "cmdline", "files", "image", "script").Order("id").Find(&all).Error
	if err != nil {
		return nil, err
	}
	uses := map[string]usedBy{}
	for _, e := range all {
		found := map[string]*use{} // by the slug
		of := func(slug string) *use {
			slug = strings.ToLower(slug)
			if found[slug] == nil {
				found[slug] = &use{id: e.ID, name: e.Name}
			}
			return found[slug]
		}
		for _, text := range []string{e.Cmdline, e.Script} {
			for _, match := range mentioned.FindAllStringSubmatch(text, -1) {
				one := of(match[1])
				one.mentions = append(one.mentions, within(match[2]))
			}
		}
		for _, file := range slices.Concat([]string{e.Kernel, e.Shim, e.Image}, e.Initrds, slices.Sorted(maps.Values(e.Files))) {
			if name, here := strings.CutPrefix(file, at); here {
				slug, name, _ := strings.Cut(name, "/")
				one := of(slug)
				one.loads = append(one.loads, within(name))
			}
		}
		for slug, one := range found {
			uses[slug] = append(uses[slug], *one)
		}
	}
	return uses, nil
}

// within is what a file is called in the folder of its system that machines ask for at the end
// of an address.
func within(address string) string {
	name, _, _ := strings.Cut(address, "?")
	if plain, err := url.PathUnescape(name); err == nil {
		name = plain
	}
	return strings.Trim(name, "/")
}

// Missing is a system whose files boot entries load, and that is not here.
type Missing struct {
	Slug    string
	Entries []string // that load them, by name
	// Label is what somebody has to get, such as Debian 13 (Trixie) for x86_64. It is empty for
	// one that is not in the catalogue.
	Label string
}

// MissingFor is every one of them, for whoever brings boot entries that were made elsewhere.
func MissingFor(tx *gorm.DB, known *catalogue.Catalogue) ([]Missing, error) {
	used, err := uses(tx)
	if err != nil {
		return nil, err
	}
	var here []string
	if err := tx.Model(&models.Media{}).Where("files > 0").Pluck("slug", &here).Error; err != nil {
		return nil, err
	}
	var missing []Missing
	for _, slug := range slices.Sorted(maps.Keys(used)) {
		one := Missing{Slug: slug}
		for _, by := range used[slug] {
			if by.boots() {
				one.Entries = append(one.Entries, by.name)
			}
		}
		if one.Entries != nil && !slices.Contains(here, slug) {
			slices.SortFunc(one.Entries, names.Compare)
			one.Label = label(known, slug)
			missing = append(missing, one)
		}
	}
	return missing, nil
}

// label is what the catalogue calls the system that is kept under a slug.
func label(known *catalogue.Catalogue, slug string) string {
	for _, system := range known.Systems() {
		for _, release := range system.Releases {
			for _, arch := range release.Arches {
				if catalogue.Slug(system.Name, release.Version, arch) == slug {
					return system.Label + " " + release.Label + " for " + string(arch)
				}
			}
		}
	}
	return ""
}

// boots is the entry that came with a system, as nobody could have made one sooner.
func (u usedBy) boots() (id *uint64, name string) {
	for _, one := range u {
		if one.boots() {
			return new(one.id), one.name
		}
	}
	return nil, ""
}

func (u usedBy) ids() []uint64 { return append(u.those(true), u.those(false)...) }

func (u usedBy) those(boots bool) []uint64 {
	var ids []uint64
	for _, one := range u {
		if one.boots() == boots {
			ids = append(ids, one.id)
		}
	}
	return ids
}

func (u usedBy) machines(fleet *states.Fleet) []states.Machine {
	ids := u.ids()
	return fleet.Of(func(m *states.Machine) bool { return m.BootEntryID != nil && slices.Contains(ids, *m.BootEntryID) })
}
