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

package entries_test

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

func TestAnOperatorSaysWhatMachinesCanBoot(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator := server.As(models.RoleOperator)
	preseed := seed.Template(t, server.DB, "debian-preseed")

	made := apptest.Read[body](operator.Survive("POST", "/api/v1/boot-entries", body{
		"name": "Debian 13", "description": "The usual one", "icon": "debian", "arch": "x86_64", "method": "linux", "initrds": list{"/media/initrd.gz"},
		"cmdline": "auto=true", "template_id": preseed.ID, "variables": body{"filesystem": "ext4"},
	}).Is(201))
	at := fmt.Sprint("/api/v1/boot-entries/", made["id"])
	want := body{
		"name": "Debian 13", "slug": "debian-13", "description": "The usual one", "icon": "debian", "arch": "x86_64", "method": "linux",
		"lacks": list{"kernel"}, "installs": true, "template": body{"id": float64(preseed.ID), "name": "debian-preseed"},
		"kernel": "", "initrds": list{"/media/initrd.gz"}, "cmdline": "auto=true", "files": body{}, "wimboot_args": "", "image": "", "script": "",
		"variables": body{"filesystem": "ext4"}, "hidden_variables": list{}, "groups": list{}, "machines": list{},
	}
	check.Equal(t, "what it says of a new one", without(made, "id", "created_at", "updated_at"), want)
	got := apptest.Read[body](operator.Survive("GET", at, nil).Is(200))
	check.Equal(t, "what it says of it later", without(got, "id", "created_at", "updated_at"), want)

	got = apptest.Read[body](operator.Survive("PATCH", at, body{"kernel": "/media/vmlinuz", "template_id": nil}).Is(200))
	check.Equal(t, "once it is finished", []any{got["lacks"], got["kernel"], got["name"]}, []any{list{}, "/media/vmlinuz", "Debian 13"})
	check.Equal(t, "without an answer file", []any{got["installs"], got["template"]}, []any{false, nil})
	operator.Patch(at, body{"initrd": "/media/initrd.gz"}).Is(400) // There is no such thing to change.

	web := seed.Group(t, server.DB, "Web servers", func(g *models.Group) { g.BootEntryID = new(uint64(got["id"].(float64))) })
	seed.Machine(t, server.DB, "web01", func(m *models.Machine) { m.GroupID = &web.ID })
	refused := apptest.Read[response.ErrorBody](operator.Survive("DELETE", at, nil).Is(409))
	check.Equal(t, "why it stays", refused, response.ErrorBody{
		Error: "It is still set for the group Web servers. Choose something else there first.", Code: "in_use",
		Details: body{"groups": list{"Web servers"}, "machines": list{}}, RequestID: refused.RequestID,
	})

	inUse := apptest.Read[body](operator.Get(at).Is(200))
	check.Equal(t, "the groups that are set to it", inUse["groups"], any(list{body{"id": float64(web.ID), "name": "Web servers"}}))
	listed := apptest.Read[response.List[body]](operator.Survive("GET", "/api/v1/boot-entries", nil).Is(200))
	check.Equal(t, "how many there are", len(listed.Items), 1)
	one := listed.Items[0]
	check.Equal(t, "who boots it", one["machines"], inUse["machines"])
	check.Equal(t, "how that one is doing", one["machines"].(list)[0].(body)["state"], any("own_disk"))
	check.Equal(t, "what a list says", without(one, "id", "machines"), body{
		"name": "Debian 13", "slug": "debian-13", "description": "The usual one", "icon": "debian", "arch": "x86_64", "method": "linux",
		"lacks": list{}, "installs": false, "template": nil,
	})

	check.OK(t, server.DB.Model(web).Update("boot_entry_id", nil).Error)
	operator.Survive("DELETE", at, nil).Is(204)
	for _, answer := range []*apptest.Answer{operator.Get(at), operator.Delete(at), operator.Patch(at, body{})} {
		answer.Is(404)
	}
	check.Equal(t, "what is left", string(operator.Get("/api/v1/boot-entries").Is(200).Body), `{"items":[]}`)
}

func TestWhoeverMayOnlyLookIsToldNoSecrets(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	all := body{"timezone": "UTC", "windows_admin_password": "correct horse battery"}
	made := apptest.Read[body](server.As(models.RoleOperator).Post("/api/v1/boot-entries", body{
		"name": "Windows 11", "arch": "x86_64", "method": "wimboot", "variables": all,
	}).Is(201))
	at := fmt.Sprint("/api/v1/boot-entries/", made["id"])

	for _, client := range []*apptest.Client{server.As(models.RoleViewer), server.Script(models.RoleViewer)} {
		answer := client.Get(at).Is(200)
		got := apptest.Read[body](answer)
		check.Equal(t, "what they read", got["variables"], any(body{"timezone": "UTC"}))
		check.Equal(t, "what they know of besides", got["hidden_variables"], any(list{"windows_admin_password"}))
		check.Lacks(t, string(answer.Body)+string(client.Get("/api/v1/boot-entries").Is(200).Body), "correct horse battery")
	}
	operator := server.Script(models.RoleOperator)
	for _, answer := range []*apptest.Answer{operator.Get(at), operator.Patch(at, body{"description": "The usual one"}), server.As(models.RoleAdmin).Get(at)} {
		got := apptest.Read[body](answer.Is(200))
		check.Equal(t, "all of them, and none is hidden", []any{got["variables"], got["hidden_variables"]}, []any{all, list{}})
	}
}

func TestWhatIsWrongWithAnEntryIsSaidAtItsField(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	answer := operator.Post("/api/v1/boot-entries", body{"name": "", "arch": "x86_64", "method": "iso", "image": "memtest.iso"}).Is(422)
	wrong := apptest.Read[response.ErrorBody](answer).Fields
	check.Equal(t, "how much is wrong", len(wrong), 2)
	check.Contains(t, wrong["name"], "It needs a name.")
	check.Contains(t, wrong["image"], "This is neither a path on this server")

	wrong = apptest.Read[response.ErrorBody](operator.Post("/api/v1/boot-entries", body{"template_id": "debian"}).Is(422)).Fields
	check.Equal(t, "what is no number", wrong, map[string]string{"template_id": "This has to be a number."})
}

func TestWhatIsNotAnEntryIsRefused(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	for _, answer := range []*apptest.Answer{
		operator.Get("/api/v1/boot-entries/x"), operator.Delete("/api/v1/boot-entries/0"), operator.Patch("/api/v1/boot-entries/x", body{}),
		operator.Post("/api/v1/boot-entries", "nonsense"), operator.Patch("/api/v1/boot-entries/1", "nonsense"),
	} {
		answer.Is(400)
	}
}
