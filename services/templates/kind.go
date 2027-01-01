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
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/names"
)

// kind is which of the two something is, a template or a snippet. Their tables have the same
// columns, so what is done to one of either is written here once.
type kind struct {
	table   string
	name    string // what one is called in a sentence
	formats []models.Format
}

var (
	ofTemplates = kind{table: "templates", name: "template", formats: models.Formats}
	ofSnippets  = kind{table: "snippets", name: "snippet", formats: append([]models.Format{models.FormatAny}, models.Formats...)}
)

// list is all of a kind by name. Of what is in them there is the beginning, and all of a
// starter file, because it takes that to see whether somebody has changed it.
func (k kind) list(tx *gorm.DB) ([]models.Template, error) {
	var rows []models.Template
	err := tx.Table(k.table).
		Select("id", "name", "comment", "format", "starter", "created_at", "updated_at",
			fmt.Sprintf("CASE WHEN starter <> '' THEN body ELSE SUBSTR(body, 1, %d) END AS body", shown)).
		Find(&rows).Error
	slices.SortFunc(rows, func(a, b models.Template) int { return names.Compare(a.Name, b.Name) })
	return rows, err
}

func (k kind) find(tx *gorm.DB, id uint64) (*models.Template, error) {
	var row models.Template
	if err := tx.Table(k.table).Take(&row, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("This %s is not here.", k.name)
		}
		return nil, err
	}
	return &row, nil
}

// Change is what is to be different about a template or a snippet, or what a new one is to be.
// What is nothing stays as it is.
type Change struct {
	Name    *string
	Comment *string
	Format  *models.Format
	Body    *string

	// Version is of what was changed. If that is not what is here any more, somebody has saved
	// something else since, and nothing is written over it. An empty one is not looked at.
	Version string

	settles bool // whether to see to what the machines boot next
}

func (c Change) put(row *models.Template) {
	put(&row.Name, c.Name)
	put(&row.Comment, c.Comment)
	put(&row.Format, c.Format)
	put(&row.Body, c.Body)
}

func put[T any](field, value *T) {
	if value != nil {
		*field = *value
	}
}

// Version is what a file said, in short. It goes by all that somebody can change, and not by
// when that was: two can do so within the same moment.
func Version(row models.Template) string {
	return fingerprint(strings.Join([]string{row.Name, row.Comment, string(row.Format), row.Body}, "\x00"))
}

// about says of files what they are to everything else here, which is not the same for the two
// kinds.
type about[T any] func(tx *gorm.DB, rows []models.Template) ([]T, error)

func get[T any](tx *gorm.DB, k kind, id uint64, tell about[T]) (*T, error) {
	row, err := k.find(tx, id)
	if err != nil {
		return nil, err
	}
	all, err := tell(tx, []models.Template{*row})
	if err != nil {
		return nil, err
	}
	return &all[0], nil
}

func add[T any](ctx context.Context, s *Service, k kind, want Change, tell about[T]) (*T, error) {
	var made *T
	var name string
	err := s.alone(ctx, func(tx *gorm.DB) error {
		row := models.Template{}
		want.put(&row)
		if err := k.check(tx, &row, ""); err != nil {
			return err
		}
		if err := tx.Table(k.table).Create(&row).Error; err != nil {
			return err
		}
		name = row.Name
		var err error
		made, err = get(tx, k, row.ID, tell)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a "+k.name+" was added", k.name, name)
	return made, nil
}

func change[T any](ctx context.Context, s *Service, k kind, id uint64, to Change, tell about[T]) (*T, error) {
	var changed *T
	var name string
	alone := s.alone
	if to.settles {
		alone = s.settling
	}
	err := alone(ctx, func(tx *gorm.DB) error {
		row, err := k.find(tx, id)
		if err != nil {
			return err
		}
		if to.Version != "" && to.Version != Version(*row) {
			return apierr.Conflict("This %s has been saved since you opened it.", k.name)
		}
		was := row.Name
		to.put(row)
		if err := k.check(tx, row, was); err != nil {
			return err
		}
		if err := s.recognise(tx, k, row); err != nil {
			return err
		}
		if err := tx.Table(k.table).Select("*").Updates(row).Error; err != nil {
			return err
		}
		name = row.Name
		changed, err = get(tx, k, id, tell)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a "+k.name+" was changed", k.name, name)
	return changed, nil
}

// remove takes one away, unless unneeded has something against it.
func (s *Service) remove(ctx context.Context, k kind, id uint64, unneeded func(tx *gorm.DB) error) error {
	var name string
	err := s.alone(ctx, func(tx *gorm.DB) error {
		row, err := k.find(tx, id)
		if err != nil {
			return err
		}
		if err := unneeded(tx); err != nil {
			return err
		}
		name = row.Name
		return tx.Table(k.table).Delete(row).Error
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "a "+k.name+" was deleted", k.name, name)
	return nil
}

// alone runs fn while nobody else writes any file here. It is one lock for both kinds: whether
// a snippet can go depends on what the templates say, and what is known of the starter files
// is kept together.
func (s *Service) alone(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, ofTemplates.table); err != nil {
			return err
		}
		return fn(tx)
	})
}

// settling is alone for what can have machines install that only started something until now.
// Nobody has asked them to: see installs.Settle.
func (s *Service) settling(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, models.Machine{}.TableName(), ofTemplates.table); err != nil {
			return err
		}
		waiting, err := installs.Waiting(tx)
		if err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		return installs.Settle(tx, waiting)
	})
}

// check puts a file as it is kept, and says all that is wrong with it. was is what it was
// called until now, if it is no new one.
func (k kind) check(tx *gorm.DB, row *models.Template, was string) error {
	wrong := apierr.Fields{}
	row.Name = names.Clean(wrong, "name", row.Name)
	row.Comment = names.Comment(wrong, "comment", row.Comment)
	if !slices.Contains(k.formats, row.Format) {
		wrong.Add("format", "There is no such format. It can be one of %s.", listed(k.formats))
	}
	switch {
	case len(row.Body) > models.BodySize:
		wrong.Add("body", "A file may be %d MB at most.", models.BodySize>>20)
	case strings.Contains(row.Body, "\x00"):
		wrong.Add("body", "This is not text. It has a byte in it that no text has.")
	}

	var others []string
	if err := tx.Table(k.table).Where("id <> ?", row.ID).Pluck("name", &others).Error; err != nil {
		return err
	}
	for _, other := range others {
		if why := k.taken(other, row.Name); why != "" {
			wrong.Add("name", "%s", why)
		}
	}
	if k.table == ofSnippets.table {
		if err := checkIncludes(tx, wrong, row, was); err != nil {
			return err
		}
	}
	return wrong.Err()
}

// taken says why one of a kind cannot have a name when another has this one. An include finds a
// snippet also by its slug, and must not be able to mean either of two.
func (k kind) taken(other, name string) string {
	why := names.Taken(k.name, other, name)
	if why == "" && k.table == ofSnippets.table && finds(other, name) {
		return fmt.Sprintf("There is a %s called %s already, and files could mean either.", k.name, other)
	}
	return why
}

// clash is whether two of a kind cannot have these names.
func (k kind) clash(a, b string) bool { return k.taken(a, b) != "" }

func listed(formats []models.Format) string {
	all := make([]string, len(formats))
	for i, format := range formats {
		all[i] = string(format)
	}
	return strings.Join(all, ", ")
}
