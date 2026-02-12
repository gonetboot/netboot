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
type Service struct{ db *gorm.DB }

// New makes one.
func New(gdb *gorm.DB) *Service { return &Service{db: gdb} }

// Get is all of them.
func (s *Service) Get(ctx context.Context) (map[string]string, error) {
	return Read(s.db.WithContext(ctx))
}

// Set puts others in their place, and gives them back as they are kept.
func (s *Service) Set(ctx context.Context, values map[string]string) (map[string]string, error) {
	wrong := apierr.Fields{}
	values = variables.Clean(wrong, "variables", values)
	if err := wrong.Err(); err != nil {
		return nil, err
	}
	text, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	row := models.Setting{Name: name, Value: string(text), UpdatedAt: db.Now()}
	return values, s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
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
