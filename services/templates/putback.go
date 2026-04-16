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
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
)

// State is what there is here of a starter file.
type State string

// The states.
const (
	Here    State = "here"     // as it came
	Changed State = "changed"  // by somebody, so that no new version touches it
	Gone    State = "gone"     // deleted
	KeptOut State = "kept_out" // something of somebody's own has its name
)

// StarterFile is one of the files that Netboot comes with, and what there is of it here.
type StarterFile struct {
	library.File
	State State
	// ID is of what it is here, or of what has its name.
	ID uint64
}

// StarterFiles is all of them, in the order they are offered in, and the snippets they share.
func (s *Service) StarterFiles(ctx context.Context) (files, snippets []StarterFile, err error) {
	tx := s.db.WithContext(ctx)
	had, err := readGiven(tx)
	if err != nil {
		return nil, nil, err
	}
	if files, err = s.states(tx, ofTemplates, had); err != nil {
		return nil, nil, err
	}
	entries, err := usedBy(tx)
	if err != nil {
		return nil, nil, err
	}
	for i, one := range files {
		if one.State == Here || one.State == Changed {
			files[i].System = s.system(one.Name, entries[one.ID]) // It looks as it does among the templates.
		}
	}
	snippets, err = s.states(tx, ofSnippets, had)
	return files, snippets, err
}

func (s *Service) states(tx *gorm.DB, k kind, had given) ([]StarterFile, error) {
	here, err := k.started(tx)
	if err != nil {
		return nil, err
	}
	all := make([]StarterFile, 0, len(s.filesOf(k)))
	for _, file := range s.filesOf(k) {
		one := StarterFile{File: file, State: Gone}
		switch its, other := k.of(here, file); {
		case its != nil && asItCame(had.of(k), its):
			one.State, one.ID = Here, its.ID
		case its != nil:
			one.State, one.ID = Changed, its.ID
		case other != nil:
			one.State, one.ID = KeptOut, other.ID
		}
		all = append(all, one)
	}
	return all, nil
}

// StarterText is what a starter file says in this version.
func (s *Service) StarterText(name string) (string, error) {
	_, file, err := s.starter(name)
	return file.Text, err
}

// starter is one of the files, and whether that is a template or a snippet.
func (s *Service) starter(name string) (kind, library.File, error) {
	for _, k := range []kind{ofTemplates, ofSnippets} {
		for _, file := range s.filesOf(k) {
			if file.Name == name {
				return k, file, nil
			}
		}
	}
	return kind{}, library.File{}, apierr.NotFound("There is no starter file called %s.", name)
}

// PutBack puts in the starter files again that somebody has deleted, with the snippets they
// need. One that is still here stays as it is.
func (s *Service) PutBack(ctx context.Context, wanted []string) error {
	if len(wanted) == 0 {
		wrong := apierr.Fields{}
		wrong.Add("names", "Say which of them to put back.")
		return wrong.Err()
	}
	all := slices.Clone(wanted)
	for i := 0; i < len(all); i++ { // It grows while it is gone through.
		_, file, err := s.starter(all[i])
		if err != nil {
			return err
		}
		for _, name := range needs(file) {
			if !slices.Contains(all, name) {
				all = append(all, name)
			}
		}
	}

	var added []string
	err := s.alone(ctx, func(tx *gorm.DB) error {
		added = nil
		had, err := readGiven(tx)
		if err != nil {
			return err
		}
		for i, name := range all {
			k, file, _ := s.starter(name)
			here, err := k.started(tx)
			if err != nil {
				return err
			}
			its, other := k.of(here, file)
			switch {
			case its != nil || other != nil && i >= len(wanted):
				continue // An include finds what is there.
			case other != nil:
				return apierr.Conflict("There is a %s of your own called %s. Give that another name first.", k.name, other.Name)
			}
			if err := k.create(tx, file); err != nil {
				return err
			}
			had.of(k)[name] = fingerprint(file.Text)
			added = append(added, name)
		}
		return writeGiven(tx, had)
	})
	if err == nil && added != nil {
		s.log.InfoContext(ctx, "starter files put back", "files", strings.Join(added, ", "))
	}
	return err
}

// needs is the snippets that a starter file cannot be used without.
func needs(file library.File) []string {
	all := included(file.Text)
	if file.Format == models.FormatUnattend {
		all = append(all, library.WindowsInstall) // which Windows PE runs before anything reads this
	}
	return all
}

// recognise notes when a file says again what its starter file does, so that it is brought up
// to date from then on like one that was never changed.
func (s *Service) recognise(tx *gorm.DB, k kind, row *models.Template) error {
	for _, file := range s.filesOf(k) {
		if file.Name != row.Starter || file.Text != row.Body {
			continue
		}
		had, err := readGiven(tx)
		if err != nil {
			return err
		}
		had.of(k)[row.Starter] = fingerprint(row.Body)
		return writeGiven(tx, had)
	}
	return nil
}
