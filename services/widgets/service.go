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

// Package widgets owns the widgets table: every query against it, and every
// rule about what a valid widget is.
//
// Services return apierr values for anything a client caused. Handlers never
// translate errors into status codes — that happens once, in response.Fail —
// so the same condition cannot be a 404 in one endpoint and a 400 in another.
package widgets

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// Service owns the widgets table.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
}

// New returns a service over gdb.
func New(gdb *gorm.DB, log *slog.Logger) *Service {
	return &Service{db: gdb, log: log.With("component", "widgets")}
}

// Input is a widget as the API accepts it.
//
// A separate type from the model, so the columns a client can set are a
// decision made here rather than whatever the struct happens to expose.
type Input struct {
	Name        string
	Description string
}

// ListOptions narrows a list of widgets.
type ListOptions struct {
	// Search matches name and description, case-insensitively.
	Search string
	Limit  int
	Offset int
}

// Create adds a widget.
func (s *Service) Create(ctx context.Context, in Input) (*models.Widget, error) {
	w := &models.Widget{}
	if err := apply(w, in); err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Create(w).Error; err != nil {
		return nil, translateWrite(err, w.Name)
	}
	s.log.Info("widget created", "id", w.ID, "name", w.Name)
	return w, nil
}

// Get returns one widget.
func (s *Service) Get(ctx context.Context, id uint64) (*models.Widget, error) {
	var w models.Widget
	if err := s.db.WithContext(ctx).First(&w, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("no widget with id %d", id)
		}
		return nil, fmt.Errorf("look up widget %d: %w", id, err)
	}
	return &w, nil
}

// List returns a page of widgets and the total matching.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]models.Widget, int64, error) {
	q := s.db.WithContext(ctx).Model(&models.Widget{})

	if term := strings.TrimSpace(opts.Search); term != "" {
		// Built on a fresh session and passed to Where as one argument, so the
		// OR is grouped and cannot escape any other filter on the query.
		pattern := "%" + term + "%"
		fresh := s.db.Session(&gorm.Session{NewDB: true})
		q = q.Where(db.OrILike(db.ILike(fresh, "name", pattern), "description", pattern))
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count widgets: %w", err)
	}

	var out []models.Widget
	if err := q.Order("name ASC").Limit(opts.Limit).Offset(opts.Offset).Find(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list widgets: %w", err)
	}
	return out, total, nil
}

// Update replaces a widget's contents.
func (s *Service) Update(ctx context.Context, id uint64, in Input) (*models.Widget, error) {
	w, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := apply(w, in); err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Save(w).Error; err != nil {
		return nil, translateWrite(err, w.Name)
	}
	s.log.Info("widget updated", "id", w.ID, "name", w.Name)
	return w, nil
}

// Delete removes a widget.
func (s *Service) Delete(ctx context.Context, id uint64) error {
	w, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Delete(w).Error; err != nil {
		if db.IsForeignKeyViolation(err) {
			return apierr.InUse("widget %q is still in use; remove what refers to it first", w.Name).Wrap(err)
		}
		return fmt.Errorf("delete widget %d: %w", id, err)
	}
	s.log.Info("widget deleted", "id", w.ID, "name", w.Name)
	return nil
}

func apply(w *models.Widget, in Input) error {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return apierr.Validation("a name is required")
	}
	if len(name) > 255 {
		return apierr.Validation("a name may be at most 255 characters")
	}
	w.Name = name
	w.Description = strings.TrimSpace(in.Description)
	return nil
}

// translateWrite turns a database error from a create or update into something
// the API can report. A unique name is the one constraint a client can trip.
func translateWrite(err error, name string) error {
	if db.IsDuplicateKey(err) {
		return apierr.Conflict("a widget named %q already exists", name).Wrap(err)
	}
	return fmt.Errorf("save widget %q: %w", name, err)
}
