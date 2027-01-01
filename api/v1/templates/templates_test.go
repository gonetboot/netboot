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

package templates_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	body = map[string]any
	list = []any
)

func TestAnOperatorWritesAnAnswerFile(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator, viewer := server.As(models.RoleOperator), server.As(models.RoleViewer)
	check.Equal(t, "at first", string(viewer.Get("/api/v1/templates").Is(200).Body), `{"items":[]}`)

	text := strings.Repeat("d-i\n", 20)
	made := apptest.Read[body](operator.Survive("POST", "/api/v1/templates", body{
		"name": "debian", "comment": "Debian, on one disk", "format": "preseed", "body": text,
	}).Is(201))
	about := body{
		"id": made["id"], "name": "debian", "comment": "Debian, on one disk", "format": "preseed", "system": "", "starter": "", "as_it_came": false,
		"boot_entries": list{}, "groups": list{}, "machines": list{}, "updated_at": made["updated_at"],
	}
	whole := func(more body) body {
		all := body{"body": text, "version": made["version"], "written_for": list{}}
		maps.Copy(all, about)
		maps.Copy(all, more)
		return all
	}
	check.Equal(t, "what it says of a new one", made, whole(nil))

	entry := seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) {
		e.TemplateID, e.Icon = new(uint64(made["id"].(float64))), "debian"
	})
	web := seed.Group(t, server.DB, "Web servers", func(g *models.Group) { g.TemplateID = entry.TemplateID })
	web01 := seed.Machine(t, server.DB, "web01", func(m *models.Machine) { m.BootEntryID = &entry.ID })
	db01 := seed.Machine(t, server.DB, "db01", func(m *models.Machine) { m.TemplateID = entry.TemplateID }) // which boots nothing
	at := fmt.Sprint("/api/v1/templates/", made["id"])
	about["system"], about["boot_entries"] = "debian", list{body{"id": float64(entry.ID), "name": "Debian 13", "icon": "debian"}}
	about["groups"], about["machines"] = list{body{"id": float64(web.ID), "name": "Web servers"}}, list{body{"id": float64(db01.ID), "name": "db01"}}
	gets := body{"written_for": list{body{"id": float64(web01.ID), "name": "web01"}}}
	check.Equal(t, "once it is used", apptest.Read[body](viewer.Survive("GET", at, nil).Is(200)), whole(gets))

	items := apptest.Read[response.List[body]](viewer.Survive("GET", "/api/v1/templates", nil).Is(200)).Items
	about["beginning"] = strings.TrimSpace(strings.Repeat("d-i\n", 14))
	check.Equal(t, "what a list says", items, []body{about})

	refused := apptest.Read[response.ErrorBody](operator.Survive("DELETE", at, nil).Is(409))
	check.Equal(t, "why it stays", refused, response.ErrorBody{
		Error: "It is still chosen for the boot entry Debian 13, the group Web servers and the machine db01. Choose another one there first.",
		Code:  "in_use", Details: body{"boot_entries": list{"Debian 13"}, "groups": list{"Web servers"}, "machines": list{"db01"}},
		RequestID: refused.RequestID,
	})
	check.OK(t, server.DB.Delete(web).Error)
	check.OK(t, server.DB.Delete(db01).Error)

	changed := apptest.Read[body](operator.Survive("PATCH", at, body{"body": "short\n", "version": made["version"]}).Is(200))
	check.Equal(t, "what changed", []any{changed["body"], changed["name"], changed["written_for"]}, []any{"short\n", "debian", gets["written_for"]})
	late := apptest.Read[response.ErrorBody](operator.Patch(at, body{"body": "late\n", "version": made["version"]}).Is(409))
	check.Equal(t, "whoever is late", []string{string(late.Code), late.Error}, []string{"conflict", "This template has been saved since you opened it."})
	operator.Patch(at, body{"text": "?"}).Is(400) // There is no such thing to change.

	check.OK(t, server.DB.Model(&models.Machine{}).Where("id = ?", web01.ID).Update("boot_entry_id", nil).Error)
	check.OK(t, server.DB.Delete(entry).Error)
	operator.Survive("DELETE", at, nil).Is(204)
	for _, answer := range []*apptest.Answer{
		operator.Get(at), operator.Delete(at), operator.Patch(at, body{}), operator.Post(at+"/preview", body{}),
	} {
		answer.Is(404)
	}
	for _, answer := range []*apptest.Answer{
		operator.Get(at + "x"), operator.Delete(at + "x"), operator.Patch(at+"x", body{}), operator.Post(at+"x/preview", body{}),
		operator.Post(at+"/preview", body{"text": "?"}),
	} {
		answer.Is(400)
	}
}

func TestANewAnswerFileBeginsAsOthersOfItsFormatDo(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator := server.As(models.RoleOperator)
	add := func(what body) *apptest.Answer { return operator.Post("/api/v1/templates", what) }
	text := func(what body) string { return apptest.Read[body](add(what).Is(201))["body"].(string) }

	made := text(body{"name": "1", "format": "kickstart", "choices": body{"filesystem": "ext4", "swap": "2048", "separate_boot": "false"}})
	check.Contains(t, made, "part swap --fstype=swap --size=2048")
	check.Lacks(t, made, "part /boot")
	check.Contains(t, text(body{"name": "2", "format": "kickstart"}), "part /boot --fstype=xfs --size=1024")
	check.Contains(t, text(body{"name": "3", "format": "ignition"}), `"ignition"`)
	check.Equal(t, "one that nothing is known of", text(body{"name": "4", "format": "other"}), "")
	check.Equal(t, "one that is to be empty", text(body{"name": "5", "format": "kickstart", "body": ""}), "")

	wrong := func(what body) map[string]string {
		return apptest.Read[response.ErrorBody](add(what).Is(422)).Fields
	}
	check.Equal(t, "what is wrong with a choice", wrong(body{"name": "6", "format": "preseed", "choices": body{"swap": "9"}}), map[string]string{
		"swap": "This is one of none, 1024, 2048, 4096, 8192.",
	})
	check.Equal(t, "without anything", len(wrong(body{})), 2)
	check.Contains(t, wrong(body{"name": "7", "format": "yaml"})["format"], "There is no such format.")
}

// filled is a preview.
type filled struct {
	Text    string `json:"text"`
	Error   string `json:"error"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
	Filled  list   `json:"filled"`
}

func TestAnAnswerFileIsFilledInBeforeItIsSaved(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator := server.As(models.RoleOperator)
	row := seed.Template(t, server.DB, "debian", func(f *models.Template) { f.Body = "saved\n" })
	seed.Snippet(t, server.DB, "greeting", func(s *models.Snippet) { s.Body = "# {{ hostname }}\n{{ nope() }}\n" })
	entry := seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) {
		e.TemplateID, e.Variables = &row.ID, map[string]string{"filesystem": "btrfs"}
	})
	web01 := seed.Machine(t, server.DB, "web01", func(m *models.Machine) { m.BootEntryID = &entry.ID })
	at := fmt.Sprint("/api/v1/templates/", row.ID, "/preview")
	read := func(what body) filled { return apptest.Read[filled](operator.Post(at, what).Is(200)) }
	draft := func(text string) body { return body{"changes": body{"body": text}} }

	check.Equal(t, "what is saved", apptest.Read[filled](operator.Survive("POST", at, body{}).Is(200)), filled{Text: "saved\n", Filled: list{}})
	const text = "{{ hostname }} {{ filesystem }}\n"
	check.Equal(t, "for a machine that is made up", read(draft(text)).Text, "example btrfs\n")
	check.Equal(t, "for one that there is", read(body{"machine_id": web01.ID, "changes": body{"body": text}}).Text, "web01 btrfs\n")
	check.Equal(t, "nothing was saved", read(body{}).Text, "saved\n")

	check.Equal(t, "what is wrong with it", read(draft("a\nb\n{% if %}\n")).Line, 3)
	check.Equal(t, "what is wrong with a snippet", read(draft("a\n{% include 'greeting' %}\n")), filled{
		Error: "There is no function called “nope”.", Line: 2, Snippet: "greeting", Filled: list{},
	})
	check.Equal(t, "a snippet that is not there", read(draft("{% include 'greetings' %}")), filled{Error: "There is no snippet called “greetings”.", Line: 1, Filled: list{}})

	// A page marks what was filled in, and counts letters as a browser does: this face is two.
	seed.Snippet(t, server.DB, "end", func(s *models.Snippet) { s.Body = "done\n" })
	check.Equal(t, "what was filled in", read(body{"machine_id": web01.ID, "changes": body{"body": "# é 🙂 {{ hostname }}\n{% if 1 %}{{ \"a\" }}{% endif %};\n{% include 'end' %}\n"}}), filled{
		Text: "# é 🙂 web01\na;\ndone\n", Filled: list{
			body{"from": 7.0, "to": 12.0, "line": 1.0, "names": list{"hostname"}, "snippet": ""},
			body{"from": 13.0, "to": 14.0, "line": 2.0, "names": list{}, "snippet": ""},
			body{"from": 16.0, "to": 21.0, "line": 3.0, "names": list{}, "snippet": "end"},
		},
	})

	operator.Post(at, body{"machine_id": 4040404}).Is(404)
	fields := apptest.Read[response.ErrorBody](operator.Post(at, draft("\x00")).Is(422)).Fields
	check.Contains(t, fields["body"], "This is not text.")
}

func TestEveryStarterFileIsFilledInForAMachineThatIsMadeUp(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator := server.As(models.RoleOperator)
	var names list
	for _, file := range check.Must[*library.Library](t)(library.Load()).Starters {
		names = append(names, file.Name)
	}
	operator.Post("/api/v1/starters", body{"names": names}).Is(200)
	all := apptest.Read[response.List[body]](operator.Get("/api/v1/templates").Is(200)).Items
	check.Equal(t, "how many there are", len(all), len(names))
	for _, one := range all {
		got := apptest.Read[filled](operator.Post(fmt.Sprint("/api/v1/templates/", one["id"], "/preview"), body{}).Is(200))
		check.Equal(t, "what is wrong with "+one["name"].(string), got.Error, "")
		check.True(t, one["name"].(string)+" says something", len(got.Text) > 200)
		check.True(t, "what was filled in is known in "+one["name"].(string), len(got.Filled) > 5)
	}
}

func TestTheDayAFileWasSavedIsSaid(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	row := seed.Template(t, server.DB, "debian")
	got := apptest.Read[body](server.As(models.RoleViewer).Get(fmt.Sprint("/api/v1/templates/", row.ID)).Is(200))
	check.Equal(t, "when that was", got["updated_at"], any(row.UpdatedAt.Format(time.RFC3339Nano)))
}

func TestWhatEachMachineHasForAFileIsTold(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	row := seed.Template(t, server.DB, "debian")
	entry := seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &row.ID })
	seed.Machine(t, server.DB, "web01", func(m *models.Machine) {
		m.BootEntryID, m.Variables = &entry.ID, map[string]string{"timezone": "Europe/Berlin", "root_password_crypted": "$6$a$b"}
	})
	at := fmt.Sprint("/api/v1/templates/", row.ID, "/variables")
	viewer := server.As(models.RoleViewer)
	got := apptest.Read[body](viewer.Survive("GET", at, nil).Is(200))
	one := func(value string, hidden bool, from string) any {
		return list{body{"value": value, "hidden": hidden, "from": from, "of": "", "machines": list{"web01"}}}
	}
	check.Equal(t, "what somebody has set", got["timezone"], one("Europe/Berlin", false, "machine"))
	check.Equal(t, "what Netboot knows", got["hostname"], one("web01", false, "netboot"))
	check.Equal(t, "a secret", got["root_password_crypted"], one("", true, "machine"))
	operator := apptest.Read[body](server.As(models.RoleOperator).Get(at).Is(200))
	check.Equal(t, "a secret, for whoever may read it elsewhere", operator["root_password_crypted"], one("", true, "machine"))

	viewer.Get("/api/v1/templates/4040404/variables").Is(404)
	viewer.Get("/api/v1/templates/x/variables").Is(400)
}
