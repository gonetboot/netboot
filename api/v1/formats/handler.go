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

// Package formats helps whoever writes an answer file: what a file can say, where that goes,
// and what is wrong with it. It is asked about the text in an editor, whatever is kept here.
package formats

import (
	"cmp"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/services/formats"
)

// Handler answers for them.
type Handler struct{ formats *formats.Service }

// NewHandler makes one.
func NewHandler(service *formats.Service) *Handler { return &Handler{formats: service} }

// format is what a file in one can say.
type format struct {
	ID       models.Format `json:"id"`
	Choices  []field       `json:"choices"` // what a new file is made from
	Sections []section     `json:"sections"`
	Placed   []string      `json:"placed"` // the snippets that a directive puts in as a part of itself
}

type section struct {
	ID         string      `json:"id"`
	Label      string      `json:"label"`
	Directives []directive `json:"directives"`
}

type directive struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Question    string  `json:"question"` // what it and its alternative are two answers to
	Hint        string  `json:"hint"`
	Description string  `json:"description"`
	Required    bool    `json:"required"`
	Repeatable  bool    `json:"repeatable"`
	InsteadOf   string  `json:"instead_of"`
	Offered     bool    `json:"offered"` // or else it is only known where a file has it
	Fields      []field `json:"fields"`
}

type field struct {
	Name     string            `json:"name"`
	Label    string            `json:"label"`
	Help     string            `json:"help"`
	Empty    string            `json:"empty"` // what it means to leave it empty
	Unit     string            `json:"unit"`
	Type     string            `json:"type"`
	Default  string            `json:"default"`
	Optional bool              `json:"optional"`
	Options  []option          `json:"options"`
	When     map[string]string `json:"when"` // the answers to others with which it is asked
	Own      *own              `json:"own"`  // or null, where a machine cannot have its own
	Shared   bool              `json:"shared"`
}

type option struct {
	Value string `json:"value"`
	Name  string `json:"name"`
	Says  string `json:"says"`
}

// own is what a value is with which each machine has its own: what is before and after that which
// the others have. Alone is one that says nothing for the others.
type own struct {
	Variable  string `json:"variable"`
	Before    string `json:"before"`
	Otherwise string `json:"otherwise"`
	After     string `json:"after"`
	Alone     bool   `json:"alone"`
}

func toFormat(f *directives.Format) format {
	body := format{ID: f.ID, Choices: toFields(f.Choices), Sections: make([]section, len(f.Sections)), Placed: append([]string{}, f.Placed...)}
	for i, s := range f.Sections {
		all := make([]directive, len(s.Directives))
		for k, d := range s.Directives {
			all[k] = directive{
				ID: d.ID, Label: d.Label, Question: d.Question, Hint: d.Hint, Description: d.Description,
				Required: d.Required && d.Unless == nil, Repeatable: d.Repeatable, InsteadOf: d.InsteadOf, Offered: d.Insert != "", Fields: toFields(d.Fields),
			}
		}
		body.Sections[i] = section{ID: s.ID, Label: s.Label, Directives: all}
	}
	return body
}

func toFields(fields []directives.Field) []field {
	all := make([]field, len(fields))
	for i, f := range fields {
		options := make([]option, len(f.Options))
		for k, value := range f.Options {
			options[k] = option{Value: value, Name: cmp.Or(f.Names[value], value), Says: f.Says[value]}
		}
		all[i] = field{
			Name: f.Name, Label: f.Label, Help: f.Help, Empty: f.Empty, Unit: f.Unit, Type: f.Type, Default: f.Default,
			Optional: f.CanBeEmpty(), Options: options, When: f.When, Shared: f.Shared,
		}
		if by := f.ByMachine(); by != nil {
			mine := own(*by)
			all[i].Own = &mine
		}
	}
	return all
}
