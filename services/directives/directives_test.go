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

package directives_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/testsupport/check"
)

func load(t testing.TB) (*directives.Catalogue, *library.Library) {
	t.Helper()
	files := check.Must[*library.Library](t)(library.Load())
	return check.Must[*directives.Catalogue](t)(directives.Load(files)), files
}

// format is one of them, for a test that runs beside the others.
func format(t *testing.T, id models.Format) *directives.Format {
	t.Helper()
	t.Parallel()
	all, _ := load(t)
	return check.Must[*directives.Format](t)(all.Format(id))
}

// starter is the file of the library to start from.
func starter(t *testing.T, id models.Format) string {
	t.Helper()
	_, files := load(t)
	for _, f := range files.Starters {
		if f.Format == id {
			return f.Text
		}
	}
	return ""
}

func directivesOf(f *directives.Format) []*directives.Directive {
	var all []*directives.Directive
	for _, s := range f.Sections {
		all = append(all, s.Directives...)
	}
	return all
}

func read(t *testing.T, f *directives.Format, text string) directives.Reading {
	t.Helper()
	return check.Must[directives.Reading](t)(f.Read(text))
}

// wrong is what is wrong with a text apart from what it does not have, a line for each.
func wrong(t *testing.T, f *directives.Format, text string) []string {
	t.Helper()
	var all []string
	for _, p := range read(t, f, text).Problems {
		if p.Line > 0 || p.Mend == "" {
			all = append(all, fmt.Sprintf("%d: %s. %s", p.Line, p.Title, p.More))
		}
	}
	return all
}

func TestEveryFormatSaysWhatAFileOfItCanSay(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	var ids []models.Format
	for _, f := range all.Formats {
		ids = append(ids, f.ID)
		check.True(t, string(f.ID)+" has parts", len(f.Sections) > 2)
		seen := map[string]bool{}
		for _, s := range f.Sections {
			check.True(t, string(f.ID)+" has something in "+s.Label, s.Label != "" && len(s.Directives) > 0)
		}
		for _, d := range directivesOf(f) {
			name := string(f.ID) + " " + d.ID
			check.True(t, name+" is one of its kind", d.ID != "" && !seen[d.ID])
			seen[d.ID] = true
			check.True(t, name+" says what it is for", d.Label != "" && strings.HasSuffix(d.Description, "."))
			check.True(t, name+" is instead of one before it", d.InsteadOf == "" || seen[d.InsteadOf])
			fields(t, name, d.Fields)
		}
		fields(t, string(f.ID), f.Choices)
	}
	check.Equal(t, "the formats, which are all but other", append(ids, models.FormatOther), models.Formats)

	_, err := all.Format(models.FormatOther)
	check.Code(t, err, apierr.CodeNotFound)
}

func fields(t *testing.T, of string, all []directives.Field) {
	t.Helper()
	for _, field := range all {
		name := of + " " + field.Name
		check.True(t, name+" is asked for in words", field.Label != "" && !strings.Contains(field.Label+field.Help, "'"))
		switch field.Type {
		case "text":
			check.True(t, name+" is not a choice", len(field.Options) == 0)
		case "boolean":
			check.True(t, name+" is yes or no", field.Default == "true" || field.Default == "false")
		case "choice":
			check.True(t, name+" is one of its options", slices.Contains(field.Options, field.Default))
		default:
			t.Errorf("%s is a %q", name, field.Type)
		}
	}
}

// inOrder checks that a file has everything in the order of its format's list. The page
// shows the line of each beside the list, and what is added goes where the list says.
func inOrder(t *testing.T, f *directives.Format, name, text string) {
	t.Helper()
	lines := read(t, f, text).Lines
	last, on := "", 0
	for _, d := range directivesOf(f) {
		if len(lines[d.ID]) > 0 {
			check.True(t, fmt.Sprintf("%s has %s after %s", name, d.ID, last), lines[d.ID][0] >= on)
			last, on = d.ID, lines[d.ID][0]
		}
	}
}

func TestEveryFileOfOursIsInOrderAndHasNothingWrong(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, f := range all.Formats {
		if text := starter(t, f.ID); text != "" {
			check.Equal(t, string(f.ID), read(t, f, text).Problems, []directives.Problem(nil))
			inOrder(t, f, string(f.ID), text)
		}
	}
}
