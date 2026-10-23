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

// Package formats helps whoever writes an answer file: what a file of a format can say, what
// one says already, where something more goes in it, and what an installer would trip over.
//
// All of it is about a text that somebody is still writing, and says nothing of what is kept
// here but the names of the snippets.
package formats

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/services/render"
	"github.com/gonetboot/netboot/services/templates"
)

// most is how many includes of snippets that are not there are told of.
const most = 100

// Service helps.
type Service struct {
	catalogue *directives.Catalogue
	renderer  *render.Renderer
	files     *templates.Service
}

// New makes one.
func New(catalogue *directives.Catalogue, renderer *render.Renderer, files *templates.Service) *Service {
	return &Service{catalogue: catalogue, renderer: renderer, files: files}
}

// Format is what a file in one can say. There is one that nothing is known of, and snippets
// are in one that is none: neither has any directives.
func (s *Service) Format(id models.Format) (*directives.Format, error) {
	if id == models.FormatOther || id == models.FormatAny {
		return &directives.Format{ID: id}, nil
	}
	return s.catalogue.Format(id)
}

// Start is what a new file begins as, which is nothing if nothing is known of its format. That
// there is no such format is said with all else that is wrong with the file.
func (s *Service) Start(id models.Format, choices map[string]string) (string, error) {
	if id == models.FormatOther || !slices.Contains(models.Formats, id) {
		return "", nil
	}
	f, err := s.catalogue.Format(id)
	if err != nil {
		return "", err
	}
	return f.Start(choices)
}

// Edited is a change to a text, and what the text says once it is made.
type Edited struct {
	directives.Edit
	Reading directives.Reading
}

// Place says how a text has to change to say what a directive does. One that is on a line of it
// already is changed there, and otherwise it is put in: see directives.Format.
func (s *Service) Place(ctx context.Context, id models.Format, text, directive string, line int, values map[string]string) (Edited, error) {
	return s.edit(ctx, id, text, func(f *directives.Format) (directives.Edit, error) {
		if line == 0 {
			return f.Place(text, directive, values)
		}
		return f.Change(text, directive, line, values)
	})
}

// TakeOut says how a text has to change to say nothing of what a directive says on a line of it.
func (s *Service) TakeOut(ctx context.Context, id models.Format, text, directive string, line int) (Edited, error) {
	return s.edit(ctx, id, text, func(f *directives.Format) (directives.Edit, error) { return f.TakeOut(text, directive, line) })
}

func (s *Service) edit(ctx context.Context, id models.Format, text string, how func(*directives.Format) (directives.Edit, error)) (Edited, error) {
	f, err := s.Format(id)
	if err != nil {
		return Edited{}, err
	}
	edit, err := how(f)
	if err != nil {
		return Edited{}, err
	}
	found, err := s.Read(ctx, id, edit.Apply(text))
	return Edited{edit, found}, err
}

// Read says what a text has of each directive, and all that is wrong with it: as a file of its
// format, as a template, and with the snippets that it includes.
func (s *Service) Read(ctx context.Context, id models.Format, text string) (directives.Reading, error) {
	f, err := s.Format(id)
	if err != nil {
		return directives.Reading{}, err
	}
	var found directives.Reading
	if f.Sections != nil {
		if found, err = f.Read(text); err != nil {
			return found, err
		}
	}
	if mistake, any := errors.AsType[*render.Mistake](s.renderer.Check(text)); any {
		if found.Unreadable {
			found.Problems = nil // A tag that is not right breaks what is around it too.
		}
		found.Problems = append(found.Problems, problem(mistake))
	}
	missing, err := s.missing(ctx, text)
	if err != nil {
		return found, err
	}
	found.Problems = append(found.Problems, missing...)
	slices.SortStableFunc(found.Problems, func(a, b directives.Problem) int { return a.Line - b.Line })
	return found, nil
}

// problem is a mistake in a template as the others are told: in a few words, and then the rest.
func problem(mistake *render.Mistake) directives.Problem {
	title, more, any := strings.Cut(mistake.Why, ". ")
	if !any {
		title = strings.TrimSuffix(title, ".")
	}
	return directives.Problem{Title: title, More: more, Line: mistake.Line, Stops: true}
}

// missing is the snippets that a text includes and that are not there.
func (s *Service) missing(ctx context.Context, text string) ([]directives.Problem, error) {
	includes := render.Includes(text)
	if includes == nil {
		return nil, nil
	}
	here, err := s.files.Shelf(ctx)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(text, "\n")
	var found []directives.Problem
	for _, include := range includes {
		if _, any := here.Find(include.Name); any || include.Optional {
			continue
		}
		flaw := directives.Problem{Title: fmt.Sprintf("There is no snippet called “%s”", include.Name), Line: include.Line, Stops: true}
		if nearest := directives.Nearest(include.Name, here.Names); nearest != "" {
			flaw.More = "The nearest is " + nearest + "."
			with := strings.Replace(lines[include.Line-1], include.Name, nearest, 1)
			flaw.Fix = &directives.Edit{Line: include.Line, Remove: 1, Lines: []string{with}, Found: include.Line}
		}
		if found = append(found, flaw); len(found) == most {
			break
		}
	}
	return found, nil
}
