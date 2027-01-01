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

package formats_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/services/formats"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/render"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func start(t *testing.T) (*formats.Service, *gorm.DB, *library.Library) {
	t.Helper()
	t.Parallel()
	files := check.Must[*library.Library](t)(library.Load())
	gdb := testsupport.OpenDB(t)
	shelf := templates.New(gdb, testsupport.Logger(), files)
	return formats.New(check.Must[*directives.Catalogue](t)(directives.Load(files)), render.New(shelf.Snippet), shelf), gdb, files
}

func TestNothingIsWrongWithAnyFileToStartFrom(t *testing.T) {
	service, gdb, files := start(t)
	for _, snippet := range files.Snippets {
		seed.Snippet(t, gdb, snippet.Name)
	}
	reads := func(what string, format models.Format, text string) {
		t.Helper()
		found := check.Must[directives.Reading](t)(service.Read(t.Context(), format, text))
		check.Equal(t, "what is wrong with "+what, found.Problems, []directives.Problem(nil))
	}
	for _, file := range files.Starters {
		reads(file.Name, file.Format, file.Text)
	}
	for _, file := range files.Snippets {
		reads(file.Name, models.FormatAny, file.Text)
	}
	for _, format := range models.Formats {
		text := check.Must[string](t)(service.Start(format, nil))
		check.Equal(t, "whether there is a file of "+string(format), text != "", format != models.FormatOther)
		reads("a new file of "+string(format), format, text)
	}
	check.Equal(t, "one of a format that there is not", check.Must[string](t)(service.Start("yaml", nil)), "")
}

// problems are one line for each.
func problems(t *testing.T, service *formats.Service, format models.Format, text string) []string {
	t.Helper()
	var all []string
	for _, p := range check.Must[directives.Reading](t)(service.Read(t.Context(), format, text)).Problems {
		all = append(all, strings.TrimSpace(fmt.Sprintf("%d: %s. %s", p.Line, p.Title, p.More)))
		check.True(t, "it stops an install", p.Stops)
	}
	return all
}

func TestAllThatIsWrongWithAFileIsSaidAtOnce(t *testing.T) {
	service, gdb, _ := start(t)
	seed.Snippet(t, gdb, "Find disk")
	seed.Snippet(t, gdb, "wipe-disk")

	check.Equal(t, "snippets that are not there", problems(t, service, "other", `{% include "find-disk" %}
{% include "find-disks" %}{% include "Wipe disk" %}
{% include "nothing" ignore missing %}
{% include "something else" %}`), []string{
		"2: There is no snippet called “find-disks”. The nearest is Find disk.", "4: There is no snippet called “something else”.",
	})
	check.Equal(t, "with a mistake after them", problems(t, service, "any", "{% include 'gone' %}\n{{ hostname | nope }}\n{% include 'gone' %}"), []string{
		"1: There is no snippet called “gone”.", "2: There is no filter called “nope”.", "3: There is no snippet called “gone”.",
	})

	// A tag that is not right breaks what is around it as well. That is no mistake of its own.
	check.Equal(t, "a tag without an end", problems(t, service, "cloud-init", "#cloud-config\nautoinstall:\n  version: {{ 1 }\n  [\n"), []string{
		"3: This {{ never ends. It needs a }}.",
	})
	check.Equal(t, "a file that is none", len(problems(t, service, "cloud-init", "#cloud-config\nautoinstall:\n  version: [\n")), 1)

	many := problems(t, service, "other", strings.Repeat("{% include 'gone' %}\n", 200))
	check.Equal(t, "how many of them are told", len(many), 100)
}

func TestAFormatThatThereIsNot(t *testing.T) {
	service, _, _ := start(t)
	_, err := service.Read(t.Context(), "yaml", "")
	check.Code(t, err, apierr.CodeNotFound)
	_, err = service.Place(t.Context(), "yaml", "", "text", 0, nil)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = service.Place(t.Context(), "other", "", "text", 0, nil)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = service.TakeOut(t.Context(), "other", "text", "text", 1)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = service.Read(t.Context(), "kickstart", strings.Repeat("a", models.BodySize+1))
	check.Code(t, err, apierr.CodeTooLarge)
}

func TestWhatIsWrongIsNotGuessedWithoutTheSnippets(t *testing.T) {
	service, gdb, _ := start(t)
	faults := testsupport.FaultsIn(t, gdb)
	faults.Each(t, func() error {
		_, err := service.Read(t.Context(), "other", "{% include 'gone' %}")
		return err
	})
}

// Somebody types while a file is read, and pastes whatever they have. What takes four times as
// long for a text that is twice as long would take hours for the longest. None of these takes a
// second, but more than a minute on a busy computer that looks for data races as well.
func TestAFileFullOfNonsenseIsReadInTime(t *testing.T) {
	service, gdb, _ := start(t)
	seed.Snippet(t, gdb, "find-disk")
	try := func(format models.Format, text string) {
		began := time.Now()
		found, err := service.Read(t.Context(), format, text)
		if err != nil {
			t.Errorf("a %s of %.20q: %v", format, text, err)
		}
		// Whether there is a place in it for anything does not matter here.
		if f := check.Must[*directives.Format](t)(service.Format(format)); len(f.Sections) > 0 {
			_, _ = service.Place(t.Context(), format, text, f.Sections[0].Directives[0].ID, 0, nil)
		}
		if len(found.Settings) > 0 {
			s := found.Settings[len(found.Settings)-1]
			_, _ = service.Place(t.Context(), format, text, s.ID, s.Lines[0].From, map[string]string{})
			_, _ = service.TakeOut(t.Context(), format, text, s.ID, s.Lines[0].From)
		}
		if took := time.Since(began); took > 5*time.Minute {
			t.Errorf("a %s of %.20q took %s", format, text, took)
		}
	}
	for _, some := range []string{
		"\"\\", "'", "{{", "{{ '", "{% if a %}", "{% if a %}{% endif %}\n", "{% include 'find-disks' %}", "{\"a\": {{ b }},\n", "%pre\n",
		"d-i a/b string \\\n", "- ", "a: {", "a: |\n", "<a>", "<a b=\"", "<!--", "[{\"a\":", " \t\r\n",
	} {
		for _, format := range models.Formats {
			try(format, strings.Repeat(some, 48<<10/len(some)))
		}
	}
	try(models.FormatIgnition, strings.Repeat("\"\\", models.BodySize/2))
	try(models.FormatKickstart, strings.Repeat("%pre\n{% if a %}\n", models.BodySize/16))
}

// What the pages write for a value that each machine has its own of is something that can be filled
// in, for a machine that has one and for one that has none.
func TestAMachineGetsItsOwnOrWhatTheOthersGet(t *testing.T) {
	service, _, _ := start(t)
	renderer := render.New(nil)
	for _, id := range models.Formats {
		for _, s := range check.Must[*directives.Format](t)(service.Format(id)).Sections {
			for _, d := range s.Directives {
				for _, field := range d.Fields {
					by := field.ByMachine()
					if by == nil {
						continue
					}
					name := fmt.Sprintf("%s of %s in a %s", field.Name, d.ID, id)
					text := by.Before + "others" + by.After
					if by.Alone {
						text = by.Before
					}
					own := check.Must[string](t)(renderer.Render(t.Context(), text, map[string]any{by.Variable: "own"}))
					check.Equal(t, name+" for one with its own", own, "own")
					others := check.Must[string](t)(renderer.Render(t.Context(), text, nil))
					check.Equal(t, name+" for the others", others == "others", !by.Alone)
				}
			}
		}
	}
}
