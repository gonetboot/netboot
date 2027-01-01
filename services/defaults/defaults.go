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

// Package defaults is what every machine is told where nothing nearer to it says otherwise:
// who can log in, the time zone, and whatever else is the same at a whole site.
package defaults

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/variables"
)

// name is what they are kept under, among the settings. They are read from there each time,
// because another server on the same database may have changed them.
const name = "install.variables"

// Service keeps them.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
}

// New makes one.
func New(gdb *gorm.DB, log *slog.Logger) *Service { return &Service{db: gdb, log: log} }

// Get is all of them.
func (s *Service) Get(ctx context.Context) (map[string]string, error) {
	return Read(s.db.WithContext(ctx))
}

// Change sets some of them, takes away those that are to be nothing, and gives all of them back
// as they are kept. The others stay as they are, whoever has changed them meanwhile. What is
// wrong with one is said under its name.
func (s *Service) Change(ctx context.Context, changes map[string]*string) (map[string]string, error) {
	var kept map[string]string
	changed := slices.Sorted(maps.Keys(changes))
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, "settings"); err != nil {
			return err
		}
		var err error
		if kept, err = Read(tx); err != nil {
			return err
		}
		wrong := apierr.Fields{}
		for _, one := range changed {
			if value := changes[one]; value != nil {
				kept[one] = variables.One(wrong, one, one, *value)
			} else {
				delete(kept, one)
			}
		}
		variables.Fit(wrong, "variables", kept)
		if err := wrong.Err(); err != nil {
			return err
		}
		text, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		row := models.Setting{Name: name, Value: string(text), UpdatedAt: db.Now()}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "install defaults changed", "variables", strings.Join(changed, ", "))
	return kept, nil
}

// Read is all of them, for what reads something else at the same time.
func Read(tx *gorm.DB) (map[string]string, error) {
	var rows []models.Setting
	if err := tx.Where("name = ?", name).Find(&rows).Error; err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, row := range rows {
		if err := json.Unmarshal([]byte(row.Value), &values); err != nil {
			return nil, fmt.Errorf("read the install defaults: %w", err)
		}
	}
	return values, nil
}
