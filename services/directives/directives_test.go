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
	"regexp"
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

// answers are all that can be chosen for some fields, one of each in turn.
func answers(fields []directives.Field) []map[string]string {
	all := []map[string]string{nil}
	for _, field := range fields {
		options := field.Options
		if field.Type == "boolean" {
			options = []string{"true", "false"}
		}
		for _, option := range options {
			all = append(all, map[string]string{field.Name: option})
		}
	}
	return all
}

// lineOf is the number of the first line that begins with what is given.
func lineOf(t *testing.T, text, start string) int {
	t.Helper()
	at := slices.IndexFunc(strings.Split(text, "\n"), func(line string) bool { return strings.HasPrefix(line, start) })
	if at < 0 {
		t.Fatalf("no line begins with %q", start)
	}
	return at + 1
}

func with(t *testing.T, f *directives.Format, text, id string, values map[string]string) string {
	t.Helper()
	return check.Must[directives.Edit](t)(f.Place(text, id, values)).Apply(text)
}

func read(t *testing.T, f *directives.Format, text string) directives.Reading {
	t.Helper()
	return check.Must[directives.Reading](t)(f.Read(text))
}

// linesIn is the lines on which a text says what a directive does, by the ID of that.
func linesIn(found directives.Reading) map[string][]int {
	all := map[string][]int{}
	for _, s := range found.Settings {
		all[s.ID] = append(all[s.ID], s.Lines[0].From)
	}
	return all
}

// known is whether a line is one of those that a text's setting is known by.
func known(found directives.Reading, id string, line int) bool {
	return slices.ContainsFunc(found.Settings, func(s directives.Setting) bool {
		return s.ID == id && line >= s.Lines[0].From && line <= s.Lines[0].To
	})
}

func lines(t *testing.T, f *directives.Format, text string) map[string][]int {
	t.Helper()
	return linesIn(read(t, f, text))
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
		case "text", "words", "arguments", "snippets":
			check.True(t, name+" is not a choice", len(field.Options) == 0)
		case "boolean":
			check.True(t, name+" is yes or no", field.Default == "true" || field.Default == "false")
		case "choice":
			check.True(t, name+" is one of its options", slices.Contains(field.Options, field.Default))
			for option, called := range field.Names {
				check.True(t, name+" can be "+option+", which has a name", slices.Contains(field.Options, option) && called != "")
			}
		default:
			t.Errorf("%s is a %q", name, field.Type)
		}
	}
}

// texts are what somebody may have when putting a directive in.
func texts(t *testing.T, f *directives.Format) map[string]string {
	t.Helper()
	all := map[string]string{"nothing": "", "a new file": check.Must[string](t)(f.Start(nil))}
	if f.Starter == "" { // Otherwise a new file is the starter.
		all["the starter"] = starter(t, f.ID)
	}
	return all
}

func TestEveryDirectiveGoesIntoEveryFile(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, f := range all.Formats {
		t.Run(string(f.ID), func(t *testing.T) {
			t.Parallel()
			for in, text := range texts(t, f) {
				for _, d := range directivesOf(f) {
					for _, values := range answers(d.Fields) {
						name := fmt.Sprintf("%s with %v in %s", d.ID, values, in)
						goesIn(t, f, d, name, text, values)
					}
				}
			}
		})
	}
}

func goesIn(t *testing.T, f *directives.Format, d *directives.Directive, name, text string, values map[string]string) {
	t.Helper()
	edit, err := f.Place(text, d.ID, values)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	once := edit.Apply(text)
	found := lines(t, f, once)[d.ID]
	before := lines(t, f, text)[d.ID]
	check.True(t, name+" is on the line that it says", known(read(t, f, once), d.ID, edit.Found))
	check.Equal(t, name+" is all that is new", wrong(t, f, once), []string(nil))
	for _, left := range []string{"<<", ">>", "<%", "%>"} {
		check.True(t, name+" has none of our own tags left in it", !strings.Contains(strings.Join(edit.Lines, "\n"), left))
	}

	again := check.Must[directives.Edit](t)(f.Place(once, d.ID, values))
	if d.Repeatable {
		check.Equal(t, name+" is one more each time", []int{len(found), len(lines(t, f, again.Apply(once))[d.ID])},
			[]int{len(before) + 1, len(before) + 2})
		return
	}
	check.Equal(t, name+" is there once", again, directives.Edit{Line: edit.Found, Found: edit.Found, Lines: []string{}})
}

func TestEveryDirectiveGoesInBesideAllTheOthers(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, f := range all.Formats {
		for in, text := range texts(t, f) {
			var there []string
			for _, d := range directivesOf(f) {
				text = with(t, f, text, d.ID, nil)
				if d.InsteadOf != "" {
					there = slices.DeleteFunc(there, func(id string) bool { return id == d.InsteadOf })
				}
				there = append(there, d.ID)
			}
			name := string(f.ID) + " with everything in " + in
			check.Equal(t, name, wrong(t, f, text), []string(nil))
			has := lines(t, f, text)
			for _, id := range there {
				check.True(t, name+" has "+id, len(has[id]) > 0)
			}
			if f.ID != models.FormatUnattend { // Which is in the order of the passes first.
				inOrder(t, f, name, text)
			}
		}
	}
}

// inOrder checks that a file has everything in the order of its format's list. The page
// shows the line of each beside the list, and what is added goes where the list says.
func inOrder(t *testing.T, f *directives.Format, name, text string) {
	t.Helper()
	has := lines(t, f, text)
	last, on := "", 0
	for _, d := range directivesOf(f) {
		if len(has[d.ID]) > 0 {
			check.True(t, fmt.Sprintf("%s has %s after %s", name, d.ID, last), has[d.ID][0] >= on)
			last, on = d.ID, has[d.ID][0]
		}
	}
}

func TestEveryFileOfOursIsInOrderAndHasNothingWrong(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, f := range all.Formats {
		ours := []string{starter(t, f.ID)}
		for _, choices := range answers(f.Choices) {
			ours = append(ours, check.Must[string](t)(f.Start(choices)))
		}
		for i, text := range ours {
			if text != "" {
				name := fmt.Sprintf("%s %d", f.ID, i)
				check.Equal(t, name, read(t, f, text).Problems, []directives.Problem(nil))
				inOrder(t, f, name, text)
			}
		}
	}
}

// A tag at the end of a line takes the line break with it. A list of packages once ran into the
// line after it that way, and the installer looked for one called xfsprogsd-i. Nothing depends
// on line breaks in JSON, and a filter makes one line of what is in it anyway.
func TestNoLineOfOursTakesTheNext(t *testing.T) {
	t.Parallel()
	all, files := load(t)
	const tag = `(\{%[^}]*%\}|\{#[^}]*#\})`
	ends := regexp.MustCompile(tag + `\s*$`)
	nothingElse := regexp.MustCompile(`^\s*(` + tag + `\s*)+$`)
	filter := regexp.MustCompile(`\{%-?\s*filter\b[^}]*%\}\s*$`)
	whole := func(name, text string) {
		lines := strings.Split(text, "\n")
		for i, line := range lines[:len(lines)-1] {
			if ends.MatchString(line) && !nothingElse.MatchString(line) && !filter.MatchString(line) {
				check.Equal(t, fmt.Sprintf("%s after line %d", name, i+1), strings.TrimSpace(lines[i+1]), "")
			}
		}
	}

	for _, file := range slices.Concat(files.Starters, files.Snippets) {
		whole(file.Name, file.Text)
	}
	for _, f := range all.Formats {
		if f.ID == models.FormatIgnition {
			continue
		}
		for _, choices := range answers(f.Choices) {
			whole(string(f.ID), check.Must[string](t)(f.Start(choices)))
		}
		for _, d := range directivesOf(f) {
			for _, values := range answers(d.Fields) {
				whole(string(f.ID)+" "+d.ID, with(t, f, "", d.ID, values))
			}
		}
	}
}

// Whoever types a few names separates them as they are used to. An installer wants it one way.
func TestNamesAreTypedInAnyWay(t *testing.T) {
	f := format(t, "kickstart")
	for _, typed := range []string{"http https", "http,https", " http, https ", "http ,, https"} {
		becomes(t, f, "", "firewall", "firewall --enabled --service=http,https\n", "services="+typed)
	}
	for _, typed := range []string{"htop vim", "htop, vim", "htop\n\nvim\n"} {
		check.Contains(t, with(t, f, "", "packages", map[string]string{"packages": typed}), "\nhtop\nvim\n")
	}
	all, _ := load(t)
	f = check.Must[*directives.Format](t)(all.Format("preseed"))
	check.Contains(t, with(t, f, "", "packages", map[string]string{"packages": "htop,vim  curl"}), "string htop vim curl{% if packages %} {{ packages }}{% endif %}")
}

func TestAnswersAreCheckedBeforeTheyGoIn(t *testing.T) {
	f := format(t, "kickstart")
	for _, bad := range []struct{ id, field, value, word string }{
		{"selinux", "mode", "enforcng", "one of enforcing"},
		{"user", "wheel", "yes", "true or false"},
		{"user", "username", "a\nrootpw x", "one line"},
		{"user", "shell", "/bin/sh", "Nothing"},
	} {
		_, err := f.Place("", bad.id, map[string]string{bad.field: bad.value})
		check.Field(t, err, bad.field, bad.word)
	}
	_, err := f.Place("", "colour", nil)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = f.Start(map[string]string{"swap": "a lot"})
	check.Field(t, err, "swap", "one of")

	// What was left empty has its default, and an expression is as good as any value.
	check.Contains(t, with(t, f, "", "lang", map[string]string{"lang": " "}), `lang {{ locale | default("en_US.UTF-8") }}`)
	check.Contains(t, with(t, f, "", "lang", map[string]string{"lang": "{{ locale }}"}), "lang {{ locale }}")
}
