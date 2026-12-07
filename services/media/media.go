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
	"log/slog"
	"slices"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/fetch"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/templates"
)

// Deps is what the service works with.
type Deps struct {
	DB        *gorm.DB
	Log       *slog.Logger
	Store     *Store
	Fetch     *fetch.Client
	Catalogue *catalogue.Catalogue
	// NewestList is the address of the newest one of what is in the catalogue.
	NewestList string

	Entries   *entries.Service
	Templates *templates.Service
	Machines  *states.Service
}

// Service gets systems, and removes them.
type Service struct {
	Deps

	// changing is held by whoever adds, stops or removes one, so that nobody does something
	// else with the same one meanwhile.
	changing sync.Mutex

	mu       sync.Mutex // for the two below
	jobs     map[uint64]*job
	stopping bool
	running  sync.WaitGroup

	silence time.Duration // after which an upload is given up
	pause   time.Duration // before the database is asked again
}

// New makes one. It goes on with what was on its way once it runs.
func New(d Deps) *Service {
	return &Service{Deps: d, jobs: map[uint64]*job{}, silence: 2 * time.Minute, pause: 5 * time.Second}
}

// System is one that is here, or on its way.
type System struct {
	models.Media
	Life

	// Progress is there while it is on its way.
	Progress *Progress

	// EntryID is the boot entry that came with it, or nil when nothing boots its files, and
	// EntryName what that is called.
	EntryID   *uint64
	EntryName string
	// Machines is those that boot it, by their own choice or their group's.
	Machines []states.Machine
	// Groups is those that are set to it, and Entries the boot entries that go with it when it is
	// removed, each with its name. List says neither.
	Groups  []models.Group
	Entries []models.BootEntry
}

// List is all of them by name.
func (s *Service) List(ctx context.Context) ([]System, error) {
	// These come first: one that is done by the time its row is read is ready in that.
	jobs := s.allJobs()
	var rows []models.Media
	if err := s.DB.WithContext(ctx).Where("system_name <> ?", s.Catalogue.Loaders().ID).Find(&rows).Error; err != nil {
		return nil, err
	}
	uses, err := s.uses(ctx)
	if err != nil {
		return nil, err
	}
	fleet, err := s.Machines.All(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b models.Media) int { return names.Compare(a.Name, b.Name) })
	all := make([]System, len(rows))
	for i, row := range rows {
		all[i] = s.asItIs(row, jobs[row.ID])
		all[i].EntryID, all[i].EntryName = uses[row.Slug].boots()
		all[i].Machines = uses[row.Slug].machines(fleet)
	}
	return all, nil
}

// Count is how many there are that machines can have. Every page that is open asks for it again
// and again, so it does without all that List says.
func (s *Service) Count(ctx context.Context) (int, error) {
	var slugs []string
	err := s.DB.WithContext(ctx).Model(&models.Media{}).
		Where("system_name <> ? AND files > 0", s.Catalogue.Loaders().ID).Pluck("slug", &slugs).Error
	return len(slices.DeleteFunc(slugs, func(slug string) bool { return !s.Store.has(slug) })), err
}

// Get is one of them.
func (s *Service) Get(ctx context.Context, id uint64) (*System, error) {
	jobs := s.allJobs()
	row, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	uses, err := s.uses(ctx)
	if err != nil {
		return nil, err
	}
	fleet, err := s.Machines.All(ctx)
	if err != nil {
		return nil, err
	}
	system, by := s.asItIs(*row, jobs[id]), uses[row.Slug]
	system.EntryID, system.EntryName = by.boots()
	system.Machines = by.machines(fleet)
	for _, one := range by {
		if one.boots() {
			system.Entries = append(system.Entries, models.BootEntry{ID: one.id, Name: one.name})
		}
	}
	err = s.DB.WithContext(ctx).Select("id", "name").Where("boot_entry_id IN ?", by.ids()).Find(&system.Groups).Error
	slices.SortFunc(system.Groups, func(a, b models.Group) int { return names.Compare(a.Name, b.Name) })
	return &system, err
}

// find is the row of one. The bootloaders are none of these systems.
func (s *Service) find(ctx context.Context, id uint64) (*models.Media, error) {
	var row models.Media
	if err := s.DB.WithContext(ctx).Where("system_name <> ?", s.Catalogue.Loaders().ID).Take(&row, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("This system is not here.")
		}
		return nil, err
	}
	return &row, nil
}

// asItIs is a row with what is only known now: how far it is, and whether somebody has deleted
// its files.
func (s *Service) asItIs(row models.Media, j *job) System {
	if row.Here() && !s.Store.has(row.Slug) {
		row.Files, row.Bytes = 0, 0
		if row.State == models.MediaReady {
			row.State, row.Reason = models.MediaFailed, "Its files are no longer on this server."
			row.Came, row.All = 0, 0
		}
	}
	system := System{Media: row}
	if _, release, err := s.Catalogue.Find(row.System, row.Version, row.Arch); err == nil {
		system.Life = lifeOf(release)
	}
	if row.State != models.MediaComing {
		return system
	}
	system.Progress = &Progress{Came: row.Came, All: row.All}
	if j != nil {
		system.Progress = j.progress()
	}
	return system
}

// Taken is how much of the disk all of it takes, in bytes: what is here, and what came so far
// of the rest.
func (s *Service) Taken(ctx context.Context) (int64, error) {
	jobs := s.allJobs()
	var rows []models.Media
	if err := s.DB.WithContext(ctx).Find(&rows).Error; err != nil {
		return 0, err
	}
	var sum int64
	for _, row := range rows {
		system := s.asItIs(row, jobs[row.ID])
		sum += system.Bytes
		switch {
		case system.Progress != nil:
			sum += system.Progress.Came
		case system.State == models.MediaFailed && keeps(system.Coming().Source):
			sum += system.Came
		}
	}
	return sum, nil
}

// keeps reports whether what came so far stays when the rest did not. It can go on from there
// only where this server asks for the rest itself.
func keeps(from models.MediaSource) bool {
	return from == models.MediaMirror || from == models.MediaAddress
}
