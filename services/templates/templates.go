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

// Package templates is the answer files: what an installer would ask, answered beforehand, and
// the snippets that several of them share.
package templates

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/names"
)

// Service looks after them.
type Service struct {
	db    *gorm.DB
	log   *slog.Logger
	files *library.Library
}

// New makes one. The files are those that Netboot comes with.
func New(gdb *gorm.DB, log *slog.Logger, files *library.Library) *Service {
	return &Service{db: gdb, log: log, files: files}
}

// Template is an answer file, and what it is to everything else here.
type Template struct {
	models.Template

	// AsItCame is whether it is a starter file that nobody has changed.
	AsItCame bool
	// System is whose installer reads it, by the name that its picture has. It is empty where
	// neither a boot entry nor a starter file says so.
	System string
	// Entries is the boot entries that use it.
	Entries []models.BootEntry
}

// List is all of them by name, each with only its beginning.
func (s *Service) List(ctx context.Context) ([]Template, error) {
	tx := s.db.WithContext(ctx)
	rows, err := ofTemplates.list(tx)
	if err != nil {
		return nil, err
	}
	all, err := s.known(tx, rows)
	for i := range all {
		all[i].Body = beginning(all[i].Body)
	}
	return all, err
}

// Get is one of them, whole.
func (s *Service) Get(ctx context.Context, id uint64) (*Template, error) {
	return get(s.db.WithContext(ctx), ofTemplates, id, s.known)
}

// known is templates with what they are to everything else.
func (s *Service) known(tx *gorm.DB, rows []models.Template) ([]Template, error) {
	had, err := readGiven(tx)
	if err != nil {
		return nil, err
	}
	entries, err := usedBy(tx)
	if err != nil {
		return nil, err
	}
	all := make([]Template, len(rows))
	for i, row := range rows {
		using := entries[row.ID]
		all[i] = Template{Template: row, AsItCame: asItCame(had.Templates, &row), System: s.system(row.Starter, using), Entries: using}
	}
	return all, nil
}

// Systems is whose installer reads each of some templates, by its ID, as Template has it.
func (s *Service) Systems(ctx context.Context, rows []models.Template) (map[uint64]string, error) {
	entries, err := usedBy(s.db.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	systems := make(map[uint64]string, len(rows))
	for _, row := range rows {
		systems[row.ID] = s.system(row.Starter, entries[row.ID])
	}
	return systems, nil
}

// usedBy is the boot entries that use each template, by its ID.
func usedBy(tx *gorm.DB) (map[uint64][]models.BootEntry, error) {
	var entries []models.BootEntry
	if err := tx.Select("id", "name", "icon", "template_id").Where("template_id IS NOT NULL").Find(&entries).Error; err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b models.BootEntry) int { return names.Compare(a.Name, b.Name) })
	used := map[uint64][]models.BootEntry{}
	for _, entry := range entries {
		used[*entry.TemplateID] = append(used[*entry.TemplateID], entry)
	}
	return used, nil
}

// system is whose installer reads a template. What boots it knows better than the starter file
// that it was, which somebody may have made the file of another system from.
func (s *Service) system(starter string, entries []models.BootEntry) string {
	for _, entry := range entries {
		if entry.Icon != "other" {
			return entry.Icon
		}
	}
	for _, file := range s.files.Starters {
		if file.Name == starter {
			return file.System
		}
	}
	return ""
}

// Add makes one.
func (s *Service) Add(ctx context.Context, want Change) (*Template, error) {
	return add(ctx, s, ofTemplates, want, s.known)
}

// Change changes one.
func (s *Service) Change(ctx context.Context, id uint64, to Change) (*Template, error) {
	return change(ctx, s, ofTemplates, id, to, s.known)
}

// Draft is what one would be with a change, checked as it is when that is saved.
func (s *Service) Draft(ctx context.Context, id uint64, to Change) (*Template, error) {
	template, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	to.put(&template.Template)
	return template, ofTemplates.check(s.db.WithContext(ctx), &template.Template, "")
}

// Delete removes one that no boot entry uses.
func (s *Service) Delete(ctx context.Context, id uint64) error {
	return s.remove(ctx, ofTemplates, id, func(tx *gorm.DB) error {
		used, err := usedBy(tx)
		if err != nil || used[id] == nil {
			return err
		}
		var by []string
		for _, entry := range used[id] {
			by = append(by, entry.Name)
		}
		words := "%s use it. Give them another answer file first."
		if len(by) == 1 {
			words = "%s uses it. Give it another answer file first."
		}
		return apierr.InUse(words, names.Some(by)).With("boot_entries", by)
	})
}

const (
	// shownLines is how many lines a page has room for where it shows files beside each other,
	// and shownWidth how much of each.
	shownLines = 14
	shownWidth = 80
	// shown is what is read of a file for that, which is enough for any but the strangest.
	shown = 8000
)

// remark is what a file has before it says anything: which kind of file it is, and what somebody
// has written about it. Those of the starter files are long, and all alike.
var remark = regexp.MustCompile(`^(?:[ \t\r]*(?:\n|#[^\n]*(?:\n|$)|(?s:<\?.*?\?>|<!--.*?-->|\{#.*?#\})))+`)

// beginning is what a page shows of a file among others. That is where it begins to say
// something, if it does.
func beginning(body string) string {
	if begins := body[len(remark.FindString(body)):]; begins != "" {
		body = begins
	}
	lines := strings.SplitN(body, "\n", shownLines+1)
	lines = lines[:min(len(lines), shownLines)]
	for i, line := range lines {
		if letters := []rune(strings.TrimRight(line, "\r")); len(letters) > shownWidth {
			lines[i] = string(letters[:shownWidth])
		} else {
			lines[i] = string(letters)
		}
	}
	return strings.Join(lines, "\n")
}
