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

// Package entries is what machines can be told to boot: which files that is, how they are
// handed over, and the answer file that lets it install by itself.
package entries

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/states"
)

// Service looks after them.
type Service struct {
	db       *gorm.DB
	log      *slog.Logger
	machines *states.Service
}

// New makes one.
func New(gdb *gorm.DB, log *slog.Logger, machines *states.Service) *Service {
	return &Service{db: gdb, log: log, machines: machines}
}

// Entry is a boot entry, and who boots it.
type Entry struct {
	models.BootEntry

	// Machines is those that boot it, by their own choice or their group's.
	Machines []states.Machine
	// Usual is how long an install of it takes here, and nothing before one has ended.
	Usual time.Duration
	// Groups is those that are set to it, which List does not say.
	Groups []models.Group
}

// List is all of them by name, with what a list says of each.
func (s *Service) List(ctx context.Context) ([]Entry, error) {
	var rows []models.BootEntry
	// What it loads is only there to say what is missing. Of a script it is enough to know that
	// there is one: they can be long.
	err := withTemplate(s.db.WithContext(ctx)).
		Select("id", "name", "slug", "description", "icon", "arch", "method", "template_id",
			"kernel", "files", "image", "SUBSTR(script, 1, 1) AS script").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b models.BootEntry) int { return names.Compare(a.Name, b.Name) })
	all := make([]Entry, len(rows))
	for i, row := range rows {
		all[i] = with(fleet, row)
	}
	return all, nil
}

// Get is one of them.
func (s *Service) Get(ctx context.Context, id uint64) (*Entry, error) {
	tx := s.db.WithContext(ctx)
	row, err := find(tx, id)
	if err != nil {
		return nil, err
	}
	var groups []models.Group
	if err := tx.Select("id", "name").Where("boot_entry_id = ?", id).Find(&groups).Error; err != nil {
		return nil, err
	}
	slices.SortFunc(groups, func(a, b models.Group) int { return names.Compare(a.Name, b.Name) })
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	entry := with(fleet, *row)
	entry.Groups = groups
	return &entry, nil
}

// with is an entry with what the fleet says of it.
func with(fleet *states.Fleet, row models.BootEntry) Entry {
	booting := fleet.Of(func(m *states.Machine) bool { return m.BootEntryID != nil && *m.BootEntryID == row.ID })
	usual, _ := fleet.Usual(row.ID)
	return Entry{BootEntry: row, Machines: booting, Usual: usual}
}

// withTemplate has a query bring the name of the answer file along.
func withTemplate(tx *gorm.DB) *gorm.DB {
	return tx.Preload("Template", func(tx *gorm.DB) *gorm.DB { return tx.Select("id", "name") })
}

func find(tx *gorm.DB, id uint64) (*models.BootEntry, error) {
	var row models.BootEntry
	if err := withTemplate(tx).Take(&row, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("This boot entry is not here.")
		}
		return nil, err
	}
	return &row, nil
}

// Change is what is to be different about an entry, or what a new one is to be. What is
// nothing stays as it is.
type Change struct {
	Name        *string
	Slug        *string
	Description *string
	Icon        *string
	Arch        *models.Arch
	Method      *models.Method

	Kernel      *string
	Initrds     *[]string
	Shim        *string
	Cmdline     *string
	Files       *map[string]string
	WimbootArgs *string
	Image       *string
	Script      *string

	TemplateID **uint64 // which can be changed to none
	Variables  *map[string]string
}

func (c Change) put(e *models.BootEntry) {
	put(&e.Name, c.Name)
	put(&e.Slug, c.Slug)
	put(&e.Description, c.Description)
	put(&e.Icon, c.Icon)
	put(&e.Arch, c.Arch)
	put(&e.Method, c.Method)
	put(&e.Kernel, c.Kernel)
	put(&e.Initrds, c.Initrds)
	put(&e.Shim, c.Shim)
	put(&e.Cmdline, c.Cmdline)
	put(&e.Files, c.Files)
	put(&e.WimbootArgs, c.WimbootArgs)
	put(&e.Image, c.Image)
	put(&e.Script, c.Script)
	put(&e.TemplateID, c.TemplateID)
	put(&e.Variables, c.Variables)
}

func put[T any](field, value *T) {
	if value != nil {
		*field = *value
	}
}

// Add makes one.
func (s *Service) Add(ctx context.Context, want Change) (*Entry, error) {
	var entry models.BootEntry
	err := s.alone(ctx, func(tx *gorm.DB) error {
		entry = models.BootEntry{}
		want.put(&entry)
		if err := check(tx, &entry); err != nil {
			return err
		}
		return tx.Omit("Template").Create(&entry).Error
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a boot entry was added", "boot_entry", entry.Name)
	return &Entry{BootEntry: entry}, nil
}

// Draft is what one would be with a change, checked as it is when that is saved.
func (s *Service) Draft(ctx context.Context, id uint64, change Change) (*models.BootEntry, error) {
	tx := s.db.WithContext(ctx)
	entry, err := find(tx, id)
	if err != nil {
		return nil, err
	}
	change.put(entry)
	return entry, check(tx, entry)
}

// Change changes one. One that is given an answer file installs from then on, and no machine does
// so because of that which nobody has asked to: see installs.Settle.
func (s *Service) Change(ctx context.Context, id uint64, change Change) (*Entry, error) {
	return s.change(ctx, id, func(tx *gorm.DB) (name string, err error) {
		waiting, err := installs.Waiting(tx)
		if err != nil {
			return "", err
		}
		if name, err = save(tx, id, change); err != nil {
			return "", err
		}
		return name, installs.Settle(tx, waiting)
	})
}

// Put is the same for whoever sees to what the machines boot next.
func (s *Service) Put(ctx context.Context, id uint64, change Change) (*Entry, error) {
	return s.change(ctx, id, func(tx *gorm.DB) (string, error) { return save(tx, id, change) })
}

func (s *Service) change(ctx context.Context, id uint64, do func(*gorm.DB) (string, error)) (*Entry, error) {
	var name string
	err := s.alone(ctx, func(tx *gorm.DB) (err error) {
		name, err = do(tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a boot entry was changed", "boot_entry", name)
	return s.Get(ctx, id)
}

func save(tx *gorm.DB, id uint64, change Change) (name string, err error) {
	entry, err := find(tx, id)
	if err != nil {
		return "", err
	}
	change.put(entry)
	if err := check(tx, entry); err != nil {
		return "", err
	}
	return entry.Name, tx.Select("*").Omit("Template").Updates(entry).Error
}

// Delete removes entries that nothing is set to, and that nothing installs: all of these, or
// none of them.
func (s *Service) Delete(ctx context.Context, ids ...uint64) error {
	var gone []string
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		gone = nil
		if err := unused(tx, ids); err != nil {
			return err
		}
		for _, id := range ids {
			entry, err := find(tx, id)
			if err != nil {
				return err
			}
			if err := tx.Delete(entry).Error; err != nil {
				return err
			}
			gone = append(gone, entry.Name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, name := range gone {
		s.log.InfoContext(ctx, "a boot entry was deleted", "boot_entry", name)
	}
	return nil
}

// Unused refuses the entries that Delete does, and leaves all of them.
func (s *Service) Unused(ctx context.Context, ids ...uint64) error {
	return unused(s.db.WithContext(ctx), ids)
}

// alone runs fn while nobody else adds or changes an entry. Two at once would otherwise both
// find a name free, or one of them would write back what the other has just changed. No machine
// and no group is set to another one meanwhile: whether they install hangs on this one.
func (s *Service) alone(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, models.Machine{}.TableName(), models.Group{}.TableName(), models.BootEntry{}.TableName()); err != nil {
			return err
		}
		return fn(tx)
	})
}

// unused refuses to go on while something is set to one of these entries, and says what. A
// machine that boots it through its group is not named: it is the group that has to change.
//
// One can also be needed by a machine that was set to something else after its installer had
// started. That has yet to ask for its answers, or fetches the rest from here for a while.
func unused(tx *gorm.DB, ids []uint64) error {
	groups, err := setTo(tx, &models.Group{}, ids)
	if err != nil {
		return err
	}
	machines, err := setTo(tx, &models.Machine{}, ids)
	if err != nil {
		return err
	}
	var still []string
	if len(groups) > 0 {
		still = append(still, named("group", groups))
	}
	if len(machines) > 0 {
		still = append(still, named("machine", machines))
	}
	if still != nil {
		return apierr.InUse("It is still set for %s. Choose something else there first.", strings.Join(still, " and ")).
			With("groups", groups).With("machines", machines)
	}
	at, err := installs.At(tx, ids...)
	if err != nil || at == nil {
		return err
	}
	words := "%s are installing it. Wait until they are done."
	if len(at) == 1 {
		words = "%s is installing it. Wait until that is done."
	}
	return apierr.InUse(words, names.Some(at)).With("machines", at)
}

// setTo is the names of what is set to one of these entries itself.
func setTo(tx *gorm.DB, what any, ids []uint64) ([]string, error) {
	var all []string
	err := tx.Model(what).Where("boot_entry_id IN ?", ids).Pluck("name", &all).Error
	slices.SortFunc(all, names.Compare)
	return all, err
}

func named(what string, all []string) string {
	if len(all) > 1 {
		what += "s"
	}
	return "the " + what + " " + names.Some(all)
}
