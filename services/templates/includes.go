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

package templates

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/render"
)

// Shelf is the snippets there are, by what a file may include them as.
type Shelf struct {
	Names []string

	names, slugs map[string]uint64
}

// Shelf is the snippets that there are now.
func (s *Service) Shelf(ctx context.Context) (*Shelf, error) { return readShelf(s.db.WithContext(ctx)) }

func readShelf(tx *gorm.DB) (*Shelf, error) {
	var all []models.Snippet
	if err := tx.Select("id", "name").Find(&all).Error; err != nil {
		return nil, err
	}
	here := &Shelf{names: map[string]uint64{}, slugs: map[string]uint64{}}
	for _, one := range all {
		here.Names = append(here.Names, one.Name)
		here.names[one.Name] = one.ID
		here.slugs[names.Slug(one.Name)] = one.ID
	}
	delete(here.slugs, "") // Another one whose name comes to nothing is not this one.
	return here, nil
}

// Find is the snippet that a file means which includes one by this name. That may be written
// as it is in an address: "find-disk" is also what somebody has called Find disk since.
func (s *Shelf) Find(name string) (id uint64, found bool) {
	if id, found = s.names[name]; !found {
		id, found = s.slugs[names.Slug(name)]
	}
	return id, found
}

// finds is whether a file that includes a snippet by this name finds the one called that.
func finds(called, name string) bool {
	slug := names.Slug(name)
	return called == name || slug != "" && slug == names.Slug(called)
}

// Includer is something that is filled in for a machine and includes a snippet.
type Includer struct {
	Kind string // template, snippet, boot_entry, group or machine
	ID   uint64
	Name string

	// Format is that of a template or a snippet, and System whose installer reads a template, or
	// what a boot entry is drawn as.
	Format models.Format
	System string

	starter string
	as      []string // the names by which it includes the snippet
}

// source is where some of them say what they include. text is what is filled in, and more is
// what else is worth knowing of one.
type source struct {
	kind, table, text, where string
	more                     []string
}

var sources = []source{
	{"template", "templates", "body", "body LIKE '%include%'", []string{"format", "starter"}},
	{"snippet", "snippets", "body", "body LIKE '%include%'", []string{"format"}},
	{"boot_entry", "boot_entries", "script", "script LIKE '%include%'", []string{"icon"}},
	{"boot_entry", "boot_entries", "cmdline", "cmdline LIKE '%include%'", []string{"icon"}},
	// What Windows PE runs is asked for by its name, whenever a Windows is installed.
	{"boot_entry", "boot_entries", `'{% include "` + library.WindowsInstall + `" %}'`, installsWindows, []string{"icon"}},
	{"group", "machine_groups", "cmdline", "cmdline LIKE '%include%'", nil},
	{"machine", "machines", "cmdline", "cmdline LIKE '%include%'", nil},
}

// installsWindows is the entries of Windows that something installs: whatever boots them, or only
// those that have the answers for that.
const installsWindows = `method = 'wimboot' AND (template_id IS NOT NULL
	OR id IN (SELECT boot_entry_id FROM machine_groups WHERE template_id IS NOT NULL)
	OR id IN (SELECT COALESCE(m.boot_entry_id, g.boot_entry_id) FROM machines m LEFT JOIN machine_groups g ON g.id = m.group_id
		WHERE m.template_id IS NOT NULL OR g.template_id IS NOT NULL))`

// includers is what includes each snippet itself, and not by way of another, by the ID of the
// snippet.
func includers(tx *gorm.DB) (map[uint64][]*Includer, error) {
	here, err := readShelf(tx)
	if err != nil {
		return nil, err
	}
	type place struct {
		snippet uint64
		kind    string
		id      uint64
	}
	known, found := map[place]*Includer{}, map[uint64][]*Includer{}
	for _, from := range sources {
		var rows []struct {
			ID                        uint64 `gorm:"primaryKey"`
			Name, Text, Starter, Icon string
			Format                    models.Format
		}
		read := func(*gorm.DB, int) error {
			for _, row := range rows {
				for _, name := range included(row.Text) {
					id, any := here.Find(name)
					if !any {
						continue
					}
					at := place{id, from.kind, row.ID}
					if known[at] == nil {
						known[at] = &Includer{Kind: from.kind, ID: row.ID, Name: row.Name, Format: row.Format, System: row.Icon, starter: row.Starter}
						found[id] = append(found[id], known[at])
					}
					known[at].as = append(known[at].as, name)
				}
			}
			return nil
		}
		// A file can be long and there can be many, so they are never all here at once.
		query := tx.Table(from.table).Select(append([]string{"id", "name", from.text + " AS text"}, from.more...)).Where(from.where)
		if err := query.FindInBatches(&rows, 50, read).Error; err != nil {
			return nil, err
		}
	}
	for _, by := range found {
		slices.SortStableFunc(by, func(a, b *Includer) int {
			return cmp.Or(cmp.Compare(a.order(), b.order()), names.Compare(a.Name, b.Name))
		})
	}
	return found, nil
}

// order is where its kind comes among the others.
func (i *Includer) order() int {
	return slices.IndexFunc(sources, func(from source) bool { return from.kind == i.Kind })
}

// included is the names of what a text includes, each of them once.
func included(text string) []string {
	var all []string
	for _, one := range render.Includes(text) {
		all = append(all, one.Name)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// checkIncludes has a snippet keep a name that it can be included by, and is.
func checkIncludes(tx *gorm.DB, wrong apierr.Fields, row *models.Template, was string) error {
	if strings.ContainsAny(row.Name, `"\`) {
		wrong.Add("name", `This cannot have a " or a \ in it, because a file has the name in quotes that includes it.`)
	}
	if was == "" || was == row.Name {
		return nil
	}
	all, err := includers(tx)
	if err != nil {
		return err
	}
	var lost []string
	for _, by := range all[row.ID] {
		if slices.ContainsFunc(by.as, func(name string) bool { return !finds(row.Name, name) }) {
			lost = append(lost, by.Name)
		}
	}
	if lost != nil {
		wrong.Add("name", "It is included as %s by %s, which would not find it any more. Change that there first.", was, names.Some(lost))
	}
	return nil
}
