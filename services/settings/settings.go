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

// Package settings is what the server can be told while it runs: on its pages, by an admin.
//
// A setting is a line of text wherever it comes from, which is a page or the database, and one
// function reads it from both. What the server has to know before it has a database is not here:
// that is in the environment, and config reads it.
package settings

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// pace is how often the settings are read again, for what another server on the same
// database has changed.
const pace = 15 * time.Second

// Service keeps them.
type Service struct {
	db   *gorm.DB
	log  *slog.Logger
	pace time.Duration

	values atomic.Pointer[Values]

	// mu is held while they change, so that everybody is told of changes in the order they
	// were made in.
	mu    sync.Mutex
	saved map[string]models.Setting
	told  []func(Values)
}

// valuesOf reads what was saved. It was checked, but maybe by another version of this server:
// what this one cannot read counts as not set.
func valuesOf(saved map[string]models.Setting, unread func(name string, err error)) Values {
	var values Values
	for _, s := range all {
		if err := s.read(&values, saved[s.name].Value); err != nil {
			unread(s.name, err)
			_ = s.read(&values, "") // Nothing can always be read.
		}
	}
	return values
}

// New reads what was saved.
func New(ctx context.Context, gdb *gorm.DB, log *slog.Logger) (*Service, error) {
	s := &Service{db: gdb, log: log, pace: pace}
	return s, s.Refresh(ctx)
}

// Now is what the server goes by.
func (s *Service) Now() Values { return *s.values.Load() }

// Tell hands somebody the values now, and again whenever they have changed.
func (s *Service) Tell(who func(Values)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.told = append(s.told, who)
	who(s.Now())
}

// Refresh reads what was saved again.
func (s *Service) Refresh(ctx context.Context) error {
	saved, err := load(s.db.WithContext(ctx))
	if err != nil {
		return err
	}
	s.take(saved)
	return nil
}

func load(tx *gorm.DB) (map[string]models.Setting, error) {
	var rows []models.Setting
	if err := tx.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the settings: %w", err)
	}
	saved := map[string]models.Setting{}
	for _, row := range rows {
		saved[row.Name] = row
	}
	return saved, nil
}

// take goes by what was saved from now on.
func (s *Service) take(saved map[string]models.Setting) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saved != nil && maps.EqualFunc(saved, s.saved, func(a, b models.Setting) bool {
		return a.Value == b.Value && a.UpdatedAt.Equal(b.UpdatedAt)
	}) {
		return
	}
	s.saved = saved
	values := valuesOf(saved, func(name string, err error) {
		s.log.Warn("a setting that was saved cannot be read, and is left out", "setting", name, "error", err)
	})
	s.values.Store(&values)
	for _, who := range s.told {
		who(values)
	}
}

// Follow reads them again now and then, until ctx is done.
func (s *Service) Follow(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.pace):
		}
		if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("could not see whether the settings have changed", "error", err)
		}
	}
}

// Texts is what the settings of a section say, each as it would be written by hand.
func (s *Service) Texts(section Section) map[string]string { return section.Texts(s.Now()) }

// With is what the server would go by if settings of a section were changed, by their names, and
// everything else stayed. Whoever goes by several of them together says in fits what would not
// work of that. It is refused as well, but for what was no better before.
func (s *Service) With(section Section, changes map[string]string, fits ...func(Values) apierr.Fields) (Values, error) {
	wrong := apierr.Fields{}
	values := s.Now()
	for name, text := range changes {
		i := slices.IndexFunc(section, func(one setting) bool { return one.name == name })
		if i < 0 {
			return Values{}, apierr.BadRequest("There is no setting called %s here.", name)
		}
		if err := section[i].read(&values, text); err != nil {
			wrong.Add(name, "%s", err)
		}
	}
	for _, fit := range fits {
		before := fit(s.Now())
		for name, says := range fit(values) {
			if says != before[name] {
				wrong.Add(name, "%s", says)
			}
		}
	}
	return values, wrong.Err()
}

// Save makes a change that With has nothing against.
func (s *Service) Save(ctx context.Context, section Section, changes map[string]string, fits ...func(Values) apierr.Fields) error {
	rows, err := s.rows(section, changes, fits...)
	if err != nil {
		return err
	}
	if err := s.keep(ctx, rows...); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "settings were changed", "settings", slices.Sorted(maps.Keys(changes)))
	return nil
}

func (s *Service) rows(section Section, changes map[string]string, fits ...func(Values) apierr.Fields) ([]models.Setting, error) {
	values, err := s.With(section, changes, fits...)
	if err != nil {
		return nil, err
	}
	rows := make([]models.Setting, 0, len(changes))
	for _, one := range section {
		if _, changed := changes[one.name]; changed {
			rows = append(rows, models.Setting{Name: one.name, Value: one.write(values), UpdatedAt: db.Now()})
		}
	}
	return rows, nil
}

// SaveFirst is for what a server makes for itself. Another one on the same database may have
// done so at the same moment, and then both go by that.
func (s *Service) SaveFirst(ctx context.Context, section Section, texts map[string]string) error {
	rows, err := s.rows(section, texts)
	if err != nil {
		return err
	}
	err = db.InTx(ctx, s.db, func(tx *gorm.DB) error { return tx.Create(&rows).Error })
	if err != nil && !db.IsDuplicateKey(err) {
		return err
	}
	return s.Refresh(ctx)
}

// keep writes settings down, and goes by them. One with nothing in it is not kept.
func (s *Service) keep(ctx context.Context, rows ...models.Setting) error {
	var saved map[string]models.Setting
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		for _, row := range rows {
			if row.Value == "" {
				if err := tx.Delete(&row).Error; err != nil {
					return err
				}
			} else if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		var err error
		saved, err = load(tx)
		return err
	})
	if err != nil {
		return err
	}
	s.take(saved)
	return nil
}
