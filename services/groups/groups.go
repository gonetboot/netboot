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

// Package groups is machines that boot the same, set in one place: what that is, and what is
// added to it for all of them.
package groups

import (
	"cmp"
	"context"
	"log/slog"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/states"
)

// Service looks after them.
type Service struct {
	db       *gorm.DB
	log      *slog.Logger
	machines *states.Service
	installs *installs.Service
}

// New makes one.
func New(gdb *gorm.DB, log *slog.Logger, machines *states.Service, asks *installs.Service) *Service {
	return &Service{db: gdb, log: log, machines: machines, installs: asks}
}

// Group is one of them, and who is in it.
type Group struct {
	models.Group
	Machines []states.Machine
}

// rank is what comes before how large a group is: whether somebody has to look after it.
func (g *Group) rank() int {
	if slices.ContainsFunc(g.Machines, func(m states.Machine) bool { return m.State.NeedsSomebody() }) {
		return 1
	}
	return 0
}

// List is all of them: those first that somebody has to look after, then the largest.
func (s *Service) List(ctx context.Context) ([]Group, error) {
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	return s.Of(ctx, fleet)
}

// Of is all of them, for whoever has all the machines already.
func (s *Service) Of(ctx context.Context, fleet *states.Fleet) ([]Group, error) {
	var rows []models.Group
	if err := withWhat(s.db.WithContext(ctx)).Find(&rows).Error; err != nil {
		return nil, err
	}
	in := map[uint64][]states.Machine{}
	for _, machine := range fleet.Machines {
		if machine.GroupID != nil {
			in[*machine.GroupID] = append(in[*machine.GroupID], machine)
		}
	}
	all := make([]Group, len(rows))
	for i, row := range rows {
		all[i] = Group{Group: row, Machines: in[row.ID]}
	}
	slices.SortFunc(all, func(a, b Group) int {
		return cmp.Or(cmp.Compare(b.rank(), a.rank()), cmp.Compare(len(b.Machines), len(a.Machines)), names.Compare(a.Name, b.Name))
	})
	return all, nil
}

// Get is one of them.
func (s *Service) Get(ctx context.Context, id uint64) (*Group, error) {
	row, err := find(s.db.WithContext(ctx), id)
	if err != nil {
		return nil, err
	}
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	in := fleet.Of(func(m *states.Machine) bool { return m.GroupID != nil && *m.GroupID == id })
	return &Group{Group: *row, Machines: in}, nil
}

// withWhat has a query bring along the name and the icon of what is booted, and what the answer
// file for that is called.
func withWhat(tx *gorm.DB) *gorm.DB {
	return tx.Preload("BootEntry", func(tx *gorm.DB) *gorm.DB { return tx.Select("id", "name", "icon") }).Preload("Template", answers.Brief)
}

func find(tx *gorm.DB, id uint64) (*models.Group, error) {
	var row models.Group
	if err := withWhat(tx).Take(&row, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("This group is not here.")
		}
		return nil, err
	}
	return &row, nil
}

// Change is what is to be different about a group, or what a new one is to be. What is
// nothing stays as it is.
type Change struct {
	Name        *string
	Description *string
	BootEntryID **uint64 // which can be changed to none
	TemplateID  **uint64 // and so can this
	Cmdline     *string
	Variables   *map[string]string
	Paused      *bool
}

func (c Change) put(g *models.Group) {
	put(&g.Name, c.Name)
	put(&g.Description, c.Description)
	put(&g.BootEntryID, c.BootEntryID)
	put(&g.TemplateID, c.TemplateID)
	put(&g.Cmdline, c.Cmdline)
	put(&g.Variables, c.Variables)
	put(&g.Paused, c.Paused)
}

func put[T any](field, value *T) {
	if value != nil {
		*field = *value
	}
}

// Add makes one, which nobody is in yet.
func (s *Service) Add(ctx context.Context, want Change) (*Group, error) {
	var group models.Group
	err := s.alone(ctx, func(tx *gorm.DB) error {
		group = models.Group{}
		want.put(&group)
		if err := check(tx, &group); err != nil {
			return err
		}
		return tx.Omit("BootEntry", "Template").Create(&group).Error
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a group was added", "group", group.Name)
	return &Group{Group: group}, nil
}

// Draft is what one would be with a change, checked as it is when that is saved.
func (s *Service) Draft(ctx context.Context, id uint64, change Change) (*models.Group, error) {
	tx := s.db.WithContext(ctx)
	group, err := find(tx, id)
	if err != nil {
		return nil, err
	}
	change.put(group)
	return group, check(tx, group)
}

// Change changes one. No machine installs because of that which nobody has asked to: see
// installs.Settle.
func (s *Service) Change(ctx context.Context, id uint64, change Change) (*Group, error) {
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
func (s *Service) Put(ctx context.Context, id uint64, change Change) (*Group, error) {
	return s.change(ctx, id, func(tx *gorm.DB) (string, error) { return save(tx, id, change) })
}

func (s *Service) change(ctx context.Context, id uint64, do func(*gorm.DB) (string, error)) (*Group, error) {
	var name string
	err := s.alone(ctx, func(tx *gorm.DB) (err error) {
		name, err = do(tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a group was changed", "group", name)
	return s.Get(ctx, id)
}

func save(tx *gorm.DB, id uint64, change Change) (name string, err error) {
	group, err := find(tx, id)
	if err != nil {
		return "", err
	}
	change.put(group)
	if err := check(tx, group); err != nil {
		return "", err
	}
	return group.Name, tx.Select("*").Omit("BootEntry", "Template").Updates(group).Error
}

// Delete removes one that nobody is in.
func (s *Service) Delete(ctx context.Context, id uint64) error {
	var name string
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		group, err := find(tx, id)
		if err != nil {
			return err
		}
		if err := empty(tx, id); err != nil {
			return err
		}
		name = group.Name
		return tx.Delete(group).Error
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "a group was deleted", "group", name)
	return nil
}

// alone runs fn while nobody else adds or changes a group. Two at once would otherwise both
// find a name free, or one of them would write back what the other has just changed. No machine
// is changed meanwhile either: what it boots next hangs on its group.
func (s *Service) alone(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, models.Machine{}.TableName(), models.Group{}.TableName()); err != nil {
			return err
		}
		return fn(tx)
	})
}

// empty refuses to go on while there are machines in a group, and says which.
func empty(tx *gorm.DB, id uint64) error {
	var in []string
	if err := tx.Model(&models.Machine{}).Where("group_id = ?", id).Pluck("name", &in).Error; err != nil {
		return err
	}
	if len(in) == 0 {
		return nil
	}
	slices.SortFunc(in, names.Compare)
	words := "%s are still in it. Move them to another group, or take them out."
	if len(in) == 1 {
		words = "%s is still in it. Move it to another group, or take it out."
	}
	return apierr.InUse(words, names.Some(in)).With("machines", in)
}
