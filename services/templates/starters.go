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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
)

// record is what the record of them is kept under, among the settings.
const record = "library.given"

// given is what this server has had of the files that Netboot comes with, each by its name,
// with the fingerprint of what it said when it was written here. So one that still says that
// is one that nobody has changed, and one that has gone was deleted on purpose.
type given struct {
	Templates map[string]string `json:"templates"`
	Snippets  map[string]string `json:"snippets"`
}

// of is that of one kind, and the files of that kind.
func (g given) of(k kind) map[string]string {
	if k.table == ofSnippets.table {
		return g.Snippets
	}
	return g.Templates
}

func (s *Service) filesOf(k kind) []library.File {
	if k.table == ofSnippets.table {
		return s.files.Snippets
	}
	return s.files.Starters
}

// asItCame is whether a file is a starter file that nobody has changed.
func asItCame(had map[string]string, row *models.Template) bool {
	return row.Starter != "" && had[row.Starter] == fingerprint(row.Body)
}

// Bring puts in the files that this server has never had, which on a new one is all of them,
// and has those that nobody has changed say what they say in this version.
func (s *Service) Bring(ctx context.Context) error {
	var added, renewed []string
	err := s.alone(ctx, func(tx *gorm.DB) error {
		added, renewed = nil, nil
		had, err := readGiven(tx)
		if err != nil {
			return err
		}
		for _, k := range []kind{ofSnippets, ofTemplates} {
			if err := s.bring(tx, k, had.of(k), &added, &renewed); err != nil {
				return err
			}
		}
		return writeGiven(tx, had)
	})
	if err != nil {
		return fmt.Errorf("put in the starter files: %w", err)
	}
	if len(added) > 0 {
		s.log.InfoContext(ctx, "starter files added", "files", strings.Join(added, ", "))
	}
	if len(renewed) > 0 {
		s.log.InfoContext(ctx, "starter files brought up to date", "files", strings.Join(renewed, ", "))
	}
	return nil
}

// bring does it for one kind.
func (s *Service) bring(tx *gorm.DB, k kind, had map[string]string, added, renewed *[]string) error {
	here, err := k.started(tx)
	if err != nil {
		return err
	}
	for _, file := range s.filesOf(k) {
		its, other := k.of(here, file)
		_, before := had[file.Name]
		switch {
		case its != nil:
			if !asItCame(had, its) || its.Body == file.Text {
				continue
			}
			if err := tx.Table(k.table).Model(its).Update("body", file.Text).Error; err != nil {
				return err
			}
			had[file.Name] = fingerprint(file.Text)
			*renewed = append(*renewed, file.Name)

		case !before:
			had[file.Name] = fingerprint(file.Text)
			if other != nil {
				s.log.WarnContext(tx.Statement.Context, "a starter file was left out, because there is something else by its name here", "file", file.Name)
				continue
			}
			if err := k.create(tx, file); err != nil {
				return err
			}
			*added = append(*added, file.Name)
		}
	}
	return nil
}

// started is the names of all there are of a kind, with what is in those that were a starter
// file.
func (k kind) started(tx *gorm.DB) ([]models.Template, error) {
	var rows []models.Template
	err := tx.Table(k.table).Select("id", "name", "starter", "CASE WHEN starter <> '' THEN body ELSE '' END AS body").Find(&rows).Error
	return rows, err
}

// of is which of those a starter file is, whatever it is called since, or else what is in its
// place: something of somebody's own that has its name.
func (k kind) of(here []models.Template, file library.File) (its, other *models.Template) {
	for i, row := range here {
		switch {
		case row.Starter == file.Name:
			return &here[i], nil
		case k.clash(row.Name, file.Name):
			other = &here[i]
		}
	}
	return nil, other
}

func (k kind) create(tx *gorm.DB, file library.File) error {
	return tx.Table(k.table).Create(&models.Template{
		Name: file.Name, Comment: file.Comment, Format: file.Format, Body: file.Text, Starter: file.Name,
	}).Error
}

// Starter is the template that a starter file is here, whatever it is called since, or one of
// somebody's own by its name. It is nil where there is neither, because a file that somebody
// deleted is not to come back by itself.
func (s *Service) Starter(ctx context.Context, name string) (*models.Template, error) {
	var all []models.Template
	if err := s.db.WithContext(ctx).Omit("body").Where("starter = ? OR name = ?", name, name).Find(&all).Error; err != nil || len(all) == 0 {
		return nil, err
	}
	at := slices.IndexFunc(all, func(t models.Template) bool { return t.Starter == name })
	return &all[max(at, 0)], nil
}

func fingerprint(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func readGiven(tx *gorm.DB) (given, error) {
	had := given{Templates: map[string]string{}, Snippets: map[string]string{}}
	var rows []models.Setting
	if err := tx.Where("name = ?", record).Find(&rows).Error; err != nil {
		return had, err
	}
	for _, row := range rows {
		if err := json.Unmarshal([]byte(row.Value), &had); err != nil {
			return had, fmt.Errorf("read which ones there were: %w", err)
		}
	}
	return had, nil
}

func writeGiven(tx *gorm.DB, had given) error {
	text, err := json.Marshal(had)
	if err != nil {
		return err
	}
	row := models.Setting{Name: record, Value: string(text), UpdatedAt: db.Now()}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
