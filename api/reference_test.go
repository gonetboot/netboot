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

package api_test

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func reference(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile("../docs/api.md")
	check.OK(t, err)
	return string(text)
}

// A script can ask for what takes a role and not a person, and that is all in the reference.
func TestTheReferenceHasEveryAddressForScripts(t *testing.T) {
	t.Parallel()
	said := map[string]string{}
	for _, row := range regexp.MustCompile("(?m)^\\| `([A-Z]+) (/[^`]*)` \\| (\\w+) \\| \\S").FindAllStringSubmatch(reference(t), -1) {
		name := row[1] + " /api/v1" + row[2]
		check.Equal(t, name+" is in it before, for", said[name], "")
		said[name] = row[3]
	}
	for name, who := range addresses {
		if who.role != 0 && !who.inPerson {
			check.Equal(t, "who docs/api.md says may "+name, said[name], who.role.String())
			delete(said, name)
		}
	}
	check.Equal(t, "what else docs/api.md has, that no script can ask", said, map[string]string{})
}

// Whoever writes a script begins with the examples. They are sent in their order to a server
// that has what they say it has.
func TestEveryExampleInTheReferenceWorks(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	answers := seed.Template(t, server.DB, "debian-preseed")
	entry := seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &answers.ID })
	seed.Group(t, server.DB, "Web", func(g *models.Group) { g.BootEntryID = &entry.ID })
	seed.Network(t, server.DB, "Lab", "10.20.0.0/24")
	script := server.Script(models.RoleAdmin)

	// The examples say 1 for the first row of a table, and a node of a cluster begins at another number.
	first := strconv.FormatUint(entry.ID, 10)
	numbers := regexp.MustCompile(`("(?:ids|\w+_id|next_free_on)": \[?)1\b`)
	said := map[string]string{}
	for _, example := range regexp.MustCompile("(?s)```http\n([A-Z]+) (\\S+)\n\n(.*?)```").FindAllStringSubmatch(reference(t), -1) {
		answer := script.Do(example[1], example[2], numbers.ReplaceAllString(example[3], "${1}"+first))
		if answer.Status >= 300 {
			t.Errorf("%s %s answers %d: %s\n%s", example[1], example[2], answer.Status, answer.Body, example[3])
		}
		said[example[2]] = string(answer.Body)
	}
	check.True(t, "there are examples", len(said) > 5)
	check.Equal(t, "what the one that installs answers", said["/api/v1/machines/install"], `{"asked":1,"not_asked":[]}`)

	// The server waits for the image that one of them announces, and makes a folder for it. That has
	// to be over before the folder of this test goes.
	script.Delete("/api/v1/media/" + first).Is(204)
}

// What a client is told went wrong is what it goes by, so that is as it is said to be.
func TestTheReferenceSaysWhatGoesWrong(t *testing.T) {
	t.Parallel()
	rows := regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\| (\\d+) \\| \\S").FindAllStringSubmatch(reference(t), -1)
	check.True(t, "there are codes", len(rows) > 5)
	for _, row := range rows {
		wrong := apierr.Error{Code: apierr.Code(row[1])}
		check.Equal(t, "the status of "+row[1], row[2], strconv.Itoa(wrong.Status()))
	}

	type body struct {
		Error  string            `json:"error"`
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	}
	example := regexp.MustCompile("(?s)```json\n(.*?)```").FindStringSubmatch(reference(t))
	check.True(t, "there is an example", example != nil)
	var said body
	check.OK(t, json.Unmarshal([]byte(example[1]), &said))
	answer := apptest.Start(t).Script(models.RoleOperator).Post("/api/v1/machines", map[string]any{
		"name": "web01", "interfaces": []any{map[string]any{"mac": "52:54:00:70:00"}},
	})
	check.Equal(t, "what is wrong with a MAC", said, apptest.Read[body](answer.Is(422)))
}
