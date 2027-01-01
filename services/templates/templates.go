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
	"github.com/gonetboot/netboot/services/answers"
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
	// neither what uses it nor a starter file says so.
	System string
	Uses
}

// Uses is what an answer file has been chosen for, all by name.
type Uses struct {
	Entries  []models.BootEntry
	Groups   []models.Group
	Machines []models.Machine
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
	used, err := usedBy(tx)
	if err != nil {
		return nil, err
	}
	all := make([]Template, len(rows))
	for i, row := range rows {
		uses := used[row.ID]
		all[i] = Template{Template: row, AsItCame: asItCame(had.Templates, &row), System: s.system(row.Starter, uses), Uses: uses}
	}
	return all, nil
}

// Systems is whose installer reads each of some templates, by its ID, as Template has it.
func (s *Service) Systems(ctx context.Context, rows []models.Template) (map[uint64]string, error) {
	used, err := usedBy(s.db.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	systems := make(map[uint64]string, len(rows))
	for _, row := range rows {
		systems[row.ID] = s.system(row.Starter, used[row.ID])
	}
	return systems, nil
}

// usedBy is what each template has been chosen for, by its ID. A group and a machine come with what
// they boot.
func usedBy(tx *gorm.DB) (map[uint64]Uses, error) {
	brief := func(tx *gorm.DB) *gorm.DB {
		return tx.Select("id", "name", "icon", "method", "cmdline", answers.ScriptColumn, "template_id").Preload("Template", answers.Brief)
	}
	chosen := tx.Where("template_id IS NOT NULL").Preload("Template", answers.Brief).Session(&gorm.Session{})
	var all Uses
	if err := brief(chosen).Find(&all.Entries).Error; err != nil {
		return nil, err
	}
	if err := chosen.Select("id", "name", "template_id", "boot_entry_id").Preload("BootEntry", brief).Find(&all.Groups).Error; err != nil {
		return nil, err
	}
	err := chosen.Select("id", "name", "template_id", "boot_entry_id", "group_id").
		Preload("BootEntry", brief).Preload("Group.BootEntry", brief).Find(&all.Machines).Error
	if err != nil {
		return nil, err
	}
	slices.SortFunc(all.Entries, func(a, b models.BootEntry) int { return names.Compare(a.Name, b.Name) })
	slices.SortFunc(all.Groups, func(a, b models.Group) int { return names.Compare(a.Name, b.Name) })
	slices.SortFunc(all.Machines, func(a, b models.Machine) int { return names.Compare(a.Name, b.Name) })

	used := map[uint64]Uses{}
	for _, entry := range all.Entries {
		its := used[*entry.TemplateID]
		its.Entries = append(its.Entries, entry)
		used[*entry.TemplateID] = its
	}
	for _, group := range all.Groups {
		its := used[*group.TemplateID]
		its.Groups = append(its.Groups, group)
		used[*group.TemplateID] = its
	}
	for _, machine := range all.Machines {
		its := used[*machine.TemplateID]
		its.Machines = append(its.Machines, machine)
		used[*machine.TemplateID] = its
	}
	return used, nil
}

// system is whose installer reads a template. What boots with it knows better than the starter
// file that it was, which somebody may have made the file of another system from. But it can also
// be chosen for something that cannot read it.
func (s *Service) system(starter string, uses Uses) string {
	reads := func(m *models.Machine, boots *models.BootEntry) bool {
		gets := answers.For(m, boots)
		return gets.Installs() && gets.Wrong == nil && boots.Icon != "other"
	}
	for i := range uses.Entries {
		if entry := &uses.Entries[i]; reads(&models.Machine{}, entry) {
			return entry.Icon
		}
	}
	for i := range uses.Groups {
		if group := &uses.Groups[i]; reads(&models.Machine{Group: group}, group.BootEntry) {
			return group.BootEntry.Icon
		}
	}
	for i := range uses.Machines {
		if machine := &uses.Machines[i]; reads(machine, machine.Boots()) {
			return machine.Boots().Icon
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

// Change changes one. By another format it can be what an installer reads that could not until now.
func (s *Service) Change(ctx context.Context, id uint64, to Change) (*Template, error) {
	to.settles = to.Format != nil
	return s.Put(ctx, id, to)
}

// Put is the same for whoever sees to what the machines boot next.
func (s *Service) Put(ctx context.Context, id uint64, to Change) (*Template, error) {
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

// Delete removes one that has been chosen for nothing.
func (s *Service) Delete(ctx context.Context, id uint64) error {
	return s.remove(ctx, ofTemplates, id, func(tx *gorm.DB) error {
		used, err := usedBy(tx)
		if err != nil {
			return err
		}
		entries, groups, machines, by := []string{}, []string{}, []string{}, []string{}
		for _, entry := range used[id].Entries {
			entries = append(entries, entry.Name)
		}
		for _, group := range used[id].Groups {
			groups = append(groups, group.Name)
		}
		for _, machine := range used[id].Machines {
			machines = append(machines, machine.Name)
		}
		for _, some := range []struct {
			what string
			all  []string
		}{{"boot entry", entries}, {"group", groups}, {"machine", machines}} {
			if len(some.all) > 0 {
				by = append(by, names.The(some.what, some.all))
			}
		}
		if len(by) == 0 {
			return nil
		}
		words := "It is still chosen for %s. Choose another one there first."
		return apierr.InUse(words, names.Some(by)).With("boot_entries", entries).With("groups", groups).With("machines", machines)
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
