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

package snippets_test

import (
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	body = map[string]any
	list = []any
)

func TestAnOperatorWritesASnippet(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator, viewer := server.As(models.RoleOperator), server.As(models.RoleViewer)
	check.Equal(t, "at first", string(viewer.Get("/api/v1/snippets").Is(200).Body), `{"items":[]}`)

	made := apptest.Read[body](operator.Survive("POST", "/api/v1/snippets", body{
		"name": "find-disk", "comment": "Finds the disk", "format": "any", "body": "lsblk\n",
	}).Is(201))
	about := body{
		"id": made["id"], "name": "find-disk", "comment": "Finds the disk", "format": "any", "starter": "", "as_it_came": false,
		"for_windows": false, "included_by": list{}, "updated_at": made["updated_at"], "body": "lsblk\n", "version": made["version"],
	}
	check.Equal(t, "what it says of a new one", made, about)

	file := seed.Template(t, server.DB, "debian", func(f *models.Template) { f.Body = "{% include 'find-disk' %}" })
	seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) { e.TemplateID, e.Icon = &file.ID, "debian" })
	at := fmt.Sprint("/api/v1/snippets/", made["id"])
	about["included_by"] = list{body{"kind": "template", "id": float64(file.ID), "name": "debian", "format": "preseed", "system": "debian"}}
	check.Equal(t, "once it is included", apptest.Read[body](viewer.Survive("GET", at, nil).Is(200)), about)

	refused := apptest.Read[response.ErrorBody](operator.Survive("DELETE", at, nil).Is(409))
	check.Equal(t, "why it stays", refused, response.ErrorBody{
		Error: "debian still needs it.", Code: "in_use", Details: body{"included_by": list{"debian"}}, RequestID: refused.RequestID,
	})
	fields := apptest.Read[response.ErrorBody](operator.Patch(at, body{"name": "disks"}).Is(422)).Fields
	check.Contains(t, fields["name"], "It is included as find-disk by debian")

	changed := apptest.Read[body](operator.Survive("PATCH", at, body{"body": "lsblk -d\n", "version": made["version"]}).Is(200))
	check.Equal(t, "what changed", []any{changed["body"], changed["name"]}, []any{"lsblk -d\n", "find-disk"})
	late := apptest.Read[response.ErrorBody](operator.Patch(at, body{"body": "late\n", "version": made["version"]}).Is(409))
	check.Equal(t, "whoever is late", late.Error, "This snippet has been saved since you opened it.")

	items := apptest.Read[response.List[body]](viewer.Survive("GET", "/api/v1/snippets", nil).Is(200)).Items
	about["updated_at"] = changed["updated_at"]
	delete(about, "body")
	delete(about, "version")
	check.Equal(t, "what a list says", items, []body{about})

	check.OK(t, server.DB.Model(file).Update("body", "").Error)
	operator.Survive("DELETE", at, nil).Is(204)
	for _, answer := range []*apptest.Answer{operator.Get(at), operator.Delete(at), operator.Patch(at, body{})} {
		answer.Is(404)
	}
	for _, answer := range []*apptest.Answer{operator.Get(at + "x"), operator.Delete(at + "x"), operator.Patch(at+"x", body{})} {
		answer.Is(400)
	}
	check.Equal(t, "without anything", len(apptest.Read[response.ErrorBody](operator.Post("/api/v1/snippets", body{}).Is(422)).Fields), 2)
	operator.Post("/api/v1/snippets", body{"text": "?"}).Is(400)
	operator.Patch(at, body{"text": "?"}).Is(400)
}
