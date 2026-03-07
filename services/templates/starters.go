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

// Bring puts in the files that this server has never had, which on a new one is all of them,
// and has those that nobody has changed say what they say in this version.
func (s *Service) Bring(ctx context.Context) error {
	var added, renewed []string
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		added, renewed = nil, nil
		if err := db.Alone(tx, "templates"); err != nil {
			return err
		}
		had, err := readGiven(tx)
		if err != nil {
			return err
		}
		if err := s.bring(tx, "snippets", s.files.Snippets, had.Snippets, &added, &renewed); err != nil {
			return err
		}
		if err := s.bring(tx, "templates", s.files.Starters, had.Templates, &added, &renewed); err != nil {
			return err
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

// bring does it for one of the two tables, which have the same columns.
func (s *Service) bring(tx *gorm.DB, table string, files []library.File, had map[string]string, added, renewed *[]string) error {
	var here []models.Template
	if err := tx.Table(table).Find(&here).Error; err != nil {
		return err
	}
	for _, file := range files {
		at := slices.IndexFunc(here, func(t models.Template) bool { return t.Starter == file.Name })
		last, before := had[file.Name]
		switch text := fingerprint(file.Text); {
		case at >= 0:
			if last == text || fingerprint(here[at].Body) != last {
				continue
			}
			if err := tx.Table(table).Model(&here[at]).Update("body", file.Text).Error; err != nil {
				return err
			}
			had[file.Name] = text
			*renewed = append(*renewed, file.Name)

		case !before:
			had[file.Name] = text
			if slices.ContainsFunc(here, func(t models.Template) bool { return strings.EqualFold(t.Name, file.Name) }) {
				s.log.WarnContext(tx.Statement.Context, "a starter file was left out, because there is something else by its name here", "file", file.Name)
				continue
			}
			row := models.Template{Name: file.Name, Comment: file.Comment, Format: file.Format, Body: file.Text, Starter: file.Name}
			if err := tx.Table(table).Create(&row).Error; err != nil {
				return err
			}
			*added = append(*added, file.Name)
		}
	}
	return nil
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
