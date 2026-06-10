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

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/names"
)

// Snippet is a piece that files include, and what it is to them.
type Snippet struct {
	models.Snippet

	// AsItCame is whether it is a starter file that nobody has changed.
	AsItCame bool
	// ForWindows is whether it is what Windows PE runs, which no file includes.
	ForWindows bool
	// IncludedBy is what cannot be filled in without it.
	IncludedBy []*Includer
}

// Snippet is what is in one, by the name that a file includes it by.
func (s *Service) Snippet(ctx context.Context, name string) (string, error) {
	tx := s.db.WithContext(ctx)
	here, err := readShelf(tx)
	if err != nil {
		return "", err
	}
	id, found := here.Find(name)
	if !found {
		return "", apierr.NotFound("There is no snippet called “%s”.", name)
	}
	var row models.Snippet
	err = tx.Take(&row, id).Error
	return row.Body, err
}

// Snippets is all of them by name, without what is in them.
func (s *Service) Snippets(ctx context.Context) ([]Snippet, error) {
	tx := s.db.WithContext(ctx)
	rows, err := ofSnippets.list(tx)
	if err != nil {
		return nil, err
	}
	all, err := s.needed(tx, rows)
	for i := range all {
		all[i].Body = ""
	}
	return all, err
}

// GetSnippet is one of them, whole.
func (s *Service) GetSnippet(ctx context.Context, id uint64) (*Snippet, error) {
	return get(s.db.WithContext(ctx), ofSnippets, id, s.needed)
}

// needed is snippets with what they are to the files that include them.
func (s *Service) needed(tx *gorm.DB, rows []models.Template) ([]Snippet, error) {
	had, err := readGiven(tx)
	if err != nil {
		return nil, err
	}
	by, err := includers(tx)
	if err != nil {
		return nil, err
	}
	entries, err := usedBy(tx)
	if err != nil {
		return nil, err
	}
	all := make([]Snippet, len(rows))
	for i, row := range rows {
		for _, one := range by[row.ID] {
			if one.Kind == "template" {
				one.System = s.system(one.starter, entries[one.ID])
			}
		}
		all[i] = Snippet{
			Snippet: models.Snippet(row), AsItCame: asItCame(had.Snippets, &row),
			ForWindows: finds(row.Name, library.WindowsInstall), IncludedBy: by[row.ID],
		}
	}
	return all, nil
}

// AddSnippet makes one. Something may include it already, which had nothing to include until now.
func (s *Service) AddSnippet(ctx context.Context, want Change) (*Snippet, error) {
	return add(ctx, s, ofSnippets, want, s.needed)
}

// ChangeSnippet changes one.
func (s *Service) ChangeSnippet(ctx context.Context, id uint64, to Change) (*Snippet, error) {
	return change(ctx, s, ofSnippets, id, to, s.needed)
}

// DraftSnippet is what one would be with a change, checked as it is when that is saved.
func (s *Service) DraftSnippet(ctx context.Context, id uint64, to Change) (*Snippet, error) {
	snippet, err := s.GetSnippet(ctx, id)
	if err != nil {
		return nil, err
	}
	row, was := (*models.Template)(&snippet.Snippet), snippet.Name
	to.put(row)
	return snippet, ofSnippets.check(s.db.WithContext(ctx), row, was)
}

// DeleteSnippet removes one that nothing includes.
func (s *Service) DeleteSnippet(ctx context.Context, id uint64) error {
	return s.remove(ctx, ofSnippets, id, func(tx *gorm.DB) error {
		all, err := includers(tx)
		if err != nil || all[id] == nil {
			return err
		}
		var by []string
		for _, one := range all[id] {
			by = append(by, one.Name)
		}
		words := "%s still need it."
		if len(by) == 1 {
			words = "%s still needs it."
		}
		return apierr.InUse(words, names.Some(by)).With("included_by", by)
	})
}
