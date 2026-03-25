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
// A setting is a line of text wherever it comes from, which is a page, the database or a
// variable of the environment, and one function reads it from each of them. A variable that
// is set wins over what was saved, one setting at a time, and is never written to the
// database. So whoever starts the server has the last word, and what was saved is there
// again once they leave it out.
package settings

import (
	"context"
	"errors"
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
	db    *gorm.DB
	log   *slog.Logger
	fixed map[string]string // what the environment says, by the name of the setting
	pace  time.Duration

	values atomic.Pointer[Values]

	// mu is held while they change, so that everybody is told of changes in the order they
	// were made in.
	mu    sync.Mutex
	saved map[string]models.Setting
	told  []func(Values)
}

// Check says what is wrong with the variables that were set, all of it at once.
func Check(environment map[string]string) error {
	var wrong []error
	for _, s := range all {
		if text, set := environment[s.variable]; set {
			if err := s.read(&Values{}, text); err != nil {
				wrong = append(wrong, fmt.Errorf("%s is %q. %w", s.variable, text, err))
			}
		}
	}
	return errors.Join(wrong...)
}

// Before is what the server goes by until it has read what was saved.
func Before(environment map[string]string) Values {
	return valuesOf(fixedBy(environment), nil, func(string, error) {})
}

func fixedBy(environment map[string]string) map[string]string {
	fixed := map[string]string{}
	for _, s := range all {
		if text, set := environment[s.variable]; set {
			fixed[s.name] = text
		}
	}
	return fixed
}

// valuesOf puts what the environment says over what was saved. What was saved was checked, but
// maybe by another version of this server: what this one cannot read counts as not set.
func valuesOf(fixed map[string]string, saved map[string]models.Setting, unread func(name string, err error)) Values {
	var values Values
	for _, s := range all {
		text, set := fixed[s.name]
		if !set {
			text = saved[s.name].Value
		}
		if err := s.read(&values, text); err != nil {
			unread(s.name, err)
			_ = s.read(&values, "") // Nothing can always be read.
		}
	}
	return values
}

// New reads what was saved.
func New(ctx context.Context, gdb *gorm.DB, environment map[string]string, log *slog.Logger) (*Service, error) {
	if err := Check(environment); err != nil {
		return nil, err
	}
	s := &Service{db: gdb, log: log, fixed: fixedBy(environment), pace: pace}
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
	values := valuesOf(s.fixed, saved, func(name string, err error) {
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

// Texts is what the settings of a section say, each as it would be written by hand, and by
// which variable of the environment it is said where that is so.
func (s *Service) Texts(section Section) (texts, fixed map[string]string) {
	values := s.Now()
	texts, fixed = map[string]string{}, map[string]string{}
	for _, one := range section {
		texts[one.name] = one.write(values)
		if _, set := s.fixed[one.name]; set {
			fixed[one.name] = one.variable
		}
	}
	return texts, fixed
}

// Save changes settings of a section, by their names. What is not among them stays. Whoever goes
// by several of them together says in fits what would not work of the values that come of this.
// That is refused as well, but for what was no better before and for what cannot be changed here.
func (s *Service) Save(ctx context.Context, section Section, changes map[string]string, fits ...func(Values) apierr.Fields) error {
	wrong := apierr.Fields{}
	values := s.Now()
	for name, text := range changes {
		i := slices.IndexFunc(section, func(one setting) bool { return one.name == name })
		if i < 0 {
			return apierr.BadRequest("There is no setting called %s here.", name)
		}
		if _, set := s.fixed[name]; set {
			wrong.Add(name, "%s says this where the server starts.", section[i].variable)
		} else if err := section[i].read(&values, text); err != nil {
			wrong.Add(name, "%s", err)
		}
	}
	for _, fit := range fits {
		before := fit(s.Now())
		for name, says := range fit(values) {
			if _, set := s.fixed[name]; !set && says != before[name] {
				wrong.Add(name, "%s", says)
			}
		}
	}
	if err := wrong.Err(); err != nil {
		return err
	}
	rows := make([]models.Setting, 0, len(changes))
	for _, one := range section {
		if _, changed := changes[one.name]; changed {
			rows = append(rows, models.Setting{Name: one.name, Value: one.write(values), UpdatedAt: db.Now()})
		}
	}
	if err := s.keep(ctx, rows...); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "settings were changed", "settings", slices.Sorted(maps.Keys(changes)))
	return nil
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
