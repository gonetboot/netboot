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
	"strings"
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
	fixed map[string]said // by the name of the setting
	pace  time.Duration

	values atomic.Pointer[Values]

	// mu is held while they change, so that everybody is told of changes in the order they
	// were made in.
	mu    sync.Mutex
	saved map[string]models.Setting
	told  []func(Values)
}

// said is what the environment says of a setting, and the variable that does.
type said struct{ text, variable string }

// Check says what is wrong with the variables that were set, all of it at once.
func Check(environment map[string]string) error {
	var wrong []error
	fixed := fixedBy(environment)
	for _, s := range all {
		if text, set := environment[s.variable]; set {
			is := fmt.Sprintf("is %q", text)
			if len(text) > longestLine { // or nobody would read what is wrong with it
				is = "is not to be read"
			}
			if err := s.read(&Values{}, fixed[s.name].text); err != nil {
				wrong = append(wrong, fmt.Errorf("%s %s. %w", s.variable, is, err))
			}
		}
	}
	for _, one := range together {
		missing := slices.DeleteFunc(slices.Clone(one.needs), func(name string) bool { return environment[name] != "" })
		if environment[one.variable] != "" && len(missing) > 0 {
			wrong = append(wrong, fmt.Errorf("%s is only good together with what it is for: set %s as well", one.variable, strings.Join(missing, " and ")))
		}
	}
	if environment["SAML_METADATA_URL"] != "" && environment["SAML_METADATA_XML"] != "" {
		wrong = append(wrong, errors.New("SAML_METADATA_URL and SAML_METADATA_XML are two places for the same thing: set one of them"))
	}
	return errors.Join(wrong...)
}

// Before is what the server goes by until it has read what was saved.
func Before(environment map[string]string) Values {
	return valuesOf(fixedBy(environment), nil, func(string, error) {})
}

func fixedBy(environment map[string]string) map[string]said {
	fixed := map[string]said{}
	for _, s := range all {
		if text, set := environment[s.variable]; set {
			fixed[s.name] = said{text, s.variable}
		}
	}
	for _, name := range []string{"directory_bind_password", "oidc_client_secret", "saml_private_key"} {
		if one, set := fixed[name]; set {
			fixed[name] = said{given + unfolded(one.text), one.variable}
		}
	}
	for name, others := range settles {
		one, set := fixed[name]
		if !set {
			continue
		}
		for _, other := range others {
			if _, set := fixed[other]; !set {
				fixed[other] = said{"", one.variable}
			}
		}
	}
	return fixed
}

// valuesOf puts what the environment says over what was saved. What was saved was checked, but
// maybe by another version of this server: what this one cannot read counts as not set.
func valuesOf(fixed map[string]said, saved map[string]models.Setting, unread func(name string, err error)) Values {
	var values Values
	for _, s := range all {
		text := saved[s.name].Value
		if one, set := fixed[s.name]; set {
			text = one.text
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
	return section.Texts(s.Now()), s.Fixed(section)
}

// Fixed is by which variable of the environment the settings of a section are said, for those
// that are.
func (s *Service) Fixed(section Section) map[string]string {
	fixed := map[string]string{}
	for _, one := range section {
		if by, set := s.fixed[one.name]; set {
			fixed[one.name] = by.variable
		}
	}
	return fixed
}

// With is what the server would go by if settings of a section were changed, by their names, and
// everything else stayed. Whoever goes by several of them together says in fits what would not
// work of that. It is refused as well, but for what was no better before and for what cannot be
// changed here.
func (s *Service) With(section Section, changes map[string]string, fits ...func(Values) apierr.Fields) (Values, error) {
	wrong := apierr.Fields{}
	values := s.Now()
	for name, text := range changes {
		i := slices.IndexFunc(section, func(one setting) bool { return one.name == name })
		if i < 0 {
			return Values{}, apierr.BadRequest("There is no setting called %s here.", name)
		}
		if by, set := s.fixed[name]; set {
			wrong.Add(name, "%s says this where the server starts.", by.variable)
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
