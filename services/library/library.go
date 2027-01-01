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

// Package library is the files Netboot comes with: an installation file for each system to
// start from, and the snippets they share. They are compiled in, so that a server that has
// only just been set up can install a machine.
package library

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/models"
)

//go:embed library.yaml files
var shipped embed.FS

// Library is all of them, each list in the order it is offered in.
type Library struct {
	Starters []File
	Snippets []File
}

// WindowsInstall is the snippet that Windows PE runs to install any Windows. It is asked for by
// this name, so there is no file that includes it.
const WindowsInstall = "windows-install"

// File is one of them.
type File struct {
	Name    string
	Format  models.Format
	System  string // whose installer reads a starter, by the name that its picture has
	Comment string
	Text    string
}

// Load reads them.
func Load() (*Library, error) { return read(shipped) }

type entry struct {
	Name, File, System, Comment string
	Format                      models.Format
}

func read(from fs.FS) (*Library, error) {
	source, err := fs.ReadFile(from, "library.yaml")
	if err != nil {
		return nil, err
	}
	var index struct{ Templates, Snippets []entry }
	in := yaml.NewDecoder(bytes.NewReader(source))
	in.KnownFields(true)
	if err := in.Decode(&index); err != nil {
		return nil, fmt.Errorf("library.yaml: %w", err)
	}
	starters, err := files(from, index.Templates)
	if err != nil {
		return nil, err
	}
	snippets, err := files(from, index.Snippets)
	return &Library{Starters: starters, Snippets: snippets}, err
}

func files(from fs.FS, entries []entry) ([]File, error) {
	all := make([]File, 0, len(entries))
	for _, e := range entries {
		text, err := fs.ReadFile(from, "files/"+e.File)
		if err != nil {
			return nil, fmt.Errorf("the file of %s: %w", e.Name, err)
		}
		comment := strings.ReplaceAll(strings.TrimSpace(e.Comment), "'", "’")
		all = append(all, File{Name: e.Name, Format: e.Format, System: e.System, Comment: comment, Text: string(text)})
	}
	return all, nil
}
