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

// Package templates is the answer files: what an installer would ask, answered beforehand.
package templates

import (
	"context"
	"log/slog"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/names"
)

// Service looks after them.
type Service struct {
	db    *gorm.DB
	log   *slog.Logger
	files *library.Library
}

// New makes one. The files are those that Netboot comes with.
func New(gdb *gorm.DB, log *slog.Logger, files *library.Library) *Service {
	return &Service{db: gdb, log: log, files: files}
}

// List is all of them by name, without what is in them.
func (s *Service) List(ctx context.Context) ([]models.Template, error) {
	var all []models.Template
	if err := s.db.WithContext(ctx).Omit("body").Find(&all).Error; err != nil {
		return nil, err
	}
	slices.SortFunc(all, func(a, b models.Template) int { return names.Compare(a.Name, b.Name) })
	return all, nil
}
