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

package groups_test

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

// without is an answer without what is another one each time.
func without(answer body, names ...string) body {
	for _, name := range names {
		delete(answer, name)
	}
	return answer
}

func TestAnOperatorSetsWhatMachinesHaveInCommon(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator := server.As(models.RoleOperator)
	preseed, webs := seed.Template(t, server.DB, "debian-preseed"), seed.Template(t, server.DB, "web-preseed")
	debian := seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) { e.Icon, e.TemplateID = "debian", &preseed.ID })

	made := apptest.Read[body](operator.Survive("POST", "/api/v1/groups", body{
		"name": "Web servers", "description": "The public front ends", "boot_entry_id": debian.ID, "template_id": webs.ID,
		"cmdline": "console=ttyS0,115200", "variables": body{"packages": "htop nginx"},
	}).Is(201))
	id := made["id"]
	at := fmt.Sprint("/api/v1/groups/", id)
	want := body{
		"name": "Web servers", "description": "The public front ends", "paused": false, "machines": list{},
		"boot_entry": body{"id": float64(debian.ID), "name": "Debian 13", "icon": "debian"},
		"template":   body{"id": float64(webs.ID), "name": "web-preseed", "format": "preseed"},
		"cmdline":    "console=ttyS0,115200", "variables": body{"packages": "htop nginx"}, "hidden_variables": list{},
	}
	check.Equal(t, "what it says of a new one", without(made, "id", "created_at", "updated_at"), want)
	got := apptest.Read[body](operator.Survive("GET", at, nil).Is(200))
	check.Equal(t, "what it says of it later", without(got, "id", "created_at", "updated_at"), want)

	web01 := seed.Machine(t, server.DB, "web01", func(m *models.Machine) { m.GroupID = new(uint64(id.(float64))) })
	bench := seed.Machine(t, server.DB, "bench01", func(m *models.Machine) {
		m.GroupID, m.BootEntryID = web01.GroupID, &seed.Entry(t, server.DB, "Memtest86+ 7").ID
	})
	got = apptest.Read[body](operator.Survive("PATCH", at, body{"name": "Front ends"}).Is(200))
	check.Equal(t, "what it says of a change", []any{got["name"], got["cmdline"], len(got["machines"].(list))}, []any{"Front ends", want["cmdline"], 2})
	operator.Patch(at, body{"entry": debian.ID}).Is(400) // There is no such thing to change.

	asked := apptest.Read[body](operator.Survive("POST", at+"/install", nil).Is(200))
	check.Equal(t, "who installs", asked, body{"asked": 1.0, "not_asked": list{
		body{"id": float64(bench.ID), "name": "bench01", "why": "Memtest86+ 7 only starts, and installs nothing."},
	}})
	asked = apptest.Read[body](operator.Survive("POST", at+"/start", nil).Is(200))
	check.Equal(t, "who only starts", asked, body{"asked": 1.0, "not_asked": list{
		body{"id": float64(web01.ID), "name": "web01", "why": "Debian 13 would install, over all that is on its disk."},
	}})
	listed := apptest.Read[response.List[body]](operator.Survive("GET", "/api/v1/groups", nil).Is(200))
	check.Equal(t, "how many there are", len(listed.Items), 1)
	machines := listed.Items[0]["machines"].(list)
	check.Equal(t, "what they do next", []any{machines[0].(body)["state"], machines[1].(body)["state"]}, []any{"ready", "ready"})
	check.Equal(t, "what a list says", without(listed.Items[0], "id", "machines"), body{
		"name": "Front ends", "description": "The public front ends", "paused": false, "boot_entry": want["boot_entry"], "template": want["template"],
	})
	operator.Survive("POST", at+"/own-disk", nil).Is(204)
	got = apptest.Read[body](operator.Get(at).Is(200))
	check.Equal(t, "what they do then", got["machines"].(list)[1].(body)["state"], any("own_disk"))

	refused := apptest.Read[response.ErrorBody](operator.Survive("DELETE", at, nil).Is(409))
	check.Equal(t, "why it stays", refused, response.ErrorBody{
		Error: "bench01 and web01 are still in it. Move them to another group, or take them out.", Code: "in_use",
		Details: body{"machines": list{"bench01", "web01"}}, RequestID: refused.RequestID,
	})
	check.OK(t, server.DB.Where("group_id = ?", id).Delete(&models.Machine{}).Error)
	got = apptest.Read[body](operator.Patch(at, body{"boot_entry_id": nil, "paused": true}).Is(200))
	check.Equal(t, "with nothing to boot, and off", []any{got["boot_entry"], got["paused"]}, []any{nil, true})
	operator.Post(at+"/install", nil).Is(409)
	operator.Post(at+"/start", nil).Is(409)
	operator.Survive("DELETE", at, nil).Is(204)

	for _, answer := range []*apptest.Answer{
		operator.Get(at), operator.Delete(at), operator.Patch(at, body{}), operator.Post(at+"/install", nil), operator.Post(at+"/start", nil),
		operator.Post(at+"/own-disk", nil),
	} {
		answer.Is(404)
	}
	check.Equal(t, "what is left", string(operator.Get("/api/v1/groups").Is(200).Body), `{"items":[]}`)
}

func TestWhoeverMayOnlyLookIsToldNoSecrets(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	all := body{"packages": "htop", "root_password": "correct horse battery"}
	made := apptest.Read[body](server.As(models.RoleOperator).Post("/api/v1/groups", body{"name": "Web servers", "variables": all}).Is(201))
	at := fmt.Sprint("/api/v1/groups/", made["id"])

	for _, client := range []*apptest.Client{server.As(models.RoleViewer), server.Script(models.RoleViewer)} {
		answer := client.Get(at).Is(200)
		got := apptest.Read[body](answer)
		check.Equal(t, "what they read", got["variables"], any(body{"packages": "htop"}))
		check.Equal(t, "what they know of besides", got["hidden_variables"], any(list{"root_password"}))
		check.Lacks(t, string(answer.Body)+string(client.Get("/api/v1/groups").Is(200).Body), "correct horse battery")
	}
	operator := server.Script(models.RoleOperator)
	for _, answer := range []*apptest.Answer{operator.Get(at), operator.Patch(at, body{"description": "The front ends"}), server.As(models.RoleAdmin).Get(at)} {
		got := apptest.Read[body](answer.Is(200))
		check.Equal(t, "all of them, and none is hidden", []any{got["variables"], got["hidden_variables"]}, []any{all, list{}})
	}
}

func TestWhatIsNotAGroupIsRefused(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	for _, answer := range []*apptest.Answer{
		operator.Get("/api/v1/groups/x"), operator.Delete("/api/v1/groups/0"), operator.Patch("/api/v1/groups/x", body{}),
		operator.Post("/api/v1/groups", "nonsense"), operator.Patch("/api/v1/groups/1", "nonsense"),
		operator.Post("/api/v1/groups/x/install", nil), operator.Post("/api/v1/groups/x/start", nil), operator.Post("/api/v1/groups/x/own-disk", nil),
	} {
		answer.Is(400)
	}
	wrong := apptest.Read[response.ErrorBody](operator.Post("/api/v1/groups", body{"name": " ", "boot_entry_id": 404}).Is(422)).Fields
	check.Equal(t, "what is wrong, at its field", wrong, map[string]string{"name": "It needs a name.", "boot_entry_id": "This boot entry is not here."})
}
