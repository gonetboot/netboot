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
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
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
		"shim": "/media/shim.efi", "cmdline": "auto=true", "template_id": preseed.ID, "variables": body{"filesystem": "ext4"},
	}).Is(201))
	at := fmt.Sprint("/api/v1/boot-entries/", made["id"])
	want := body{
		"name": "Debian 13", "slug": "debian-13", "description": "The usual one", "icon": "debian", "arch": "x86_64", "method": "linux",
		"lacks": list{"kernel"}, "installs": true, "usual_minutes": nil,
		"template": body{"id": float64(preseed.ID), "name": "debian-preseed", "format": "preseed"}, "reads": "preseed",
		"kernel": "", "initrds": list{"/media/initrd.gz"}, "shim": "/media/shim.efi", "cmdline": "auto=true",
		"files": body{}, "wimboot_args": "", "image": "", "script": "",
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
		"lacks": list{}, "installs": false, "template": nil, "reads": nil, "usual_minutes": nil,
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

func TestAnEntryOfWindowsSaysWhatItCanInstall(t *testing.T) {
	t.Parallel()
	var media string
	server := apptest.Start(t, func(cfg *config.Config) { media = filepath.Join(cfg.DataDir, "media") })
	for name, content := range map[string]string{
		"server/sources/boot.wim": "PE", "server/sources/install.wim": disc.WIM(disc.WindowsServer),
		"broken/sources/boot.wim": "PE", "broken/sources/install.wim": "no image",
	} {
		check.OK(t, os.MkdirAll(filepath.Dir(filepath.Join(media, name)), 0o750))
		check.OK(t, os.WriteFile(filepath.Join(media, name), []byte(content), 0o600))
	}
	of := func(wim string) string {
		entry := seed.Entry(t, server.DB, "Windows of "+wim, func(e *models.BootEntry) {
			e.Method, e.Files = models.MethodWindows, map[string]string{"boot.wim": wim}
		})
		return fmt.Sprintf("/api/v1/boot-entries/%d/editions", entry.ID)
	}

	viewer := server.As(models.RoleViewer)
	got := apptest.Read[response.List[body]](viewer.Survive("GET", of("/media/server/sources/boot.wim"), nil).Is(200)).Items
	check.Equal(t, "how many there are", len(got), 4)
	check.Equal(t, "one with a desktop", got[1], body{
		"number": 2.0, "key": "ServerStandard", "title": "Windows Server 2025 Standard (Desktop Experience)",
	})
	for _, elsewhere := range []string{"", "http://10.20.0.5/sources/boot.wim"} {
		check.Equal(t, "of "+elsewhere, string(viewer.Get(of(elsewhere)).Is(200).Body), `{"items":[]}`)
	}
	viewer.Get(of("/media/broken/sources/boot.wim")).Is(500)
	viewer.Get("/api/v1/boot-entries/999/editions").Is(404)
	viewer.Get("/api/v1/boot-entries/none/editions").Is(400)
}

func TestAnEntrySaysHowLongItUsuallyTakes(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	viewer, web01 := server.As(models.RoleViewer), seed.Machine(t, server.DB, "web01")
	for name, each := range map[string]struct {
		took    time.Duration
		minutes any
	}{"Debian 13": {7*time.Minute + 20*time.Second, 7.0}, "Alpine": {20 * time.Second, 1.0}, "Never tried": {0, nil}} {
		entry := seed.Entry(t, server.DB, name)
		if each.took > 0 {
			seed.Install(t, server.DB, web01, entry, func(i *models.Install) {
				i.Outcome, i.EndedAt = models.OutcomeFinished, new(i.StartedAt.Add(each.took))
			})
		}
		got := apptest.Read[body](viewer.Get(fmt.Sprint("/api/v1/boot-entries/", entry.ID)).Is(200))
		check.Equal(t, name, got["usual_minutes"], each.minutes)
	}
	for _, item := range apptest.Read[response.List[body]](viewer.Get("/api/v1/boot-entries").Is(200)).Items {
		check.Equal(t, "in the list, of "+item["name"].(string), item["usual_minutes"] == nil, item["name"] == "Never tried")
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

func TestAnEntryIsReadAsAMachineWouldBeSentIt(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator := server.As(models.RoleOperator)
	preseed := seed.Template(t, server.DB, "debian-preseed", func(f *models.Template) { f.Body = "d-i netcfg/get_hostname string {{ hostname }}\n" })
	entry := seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) { e.TemplateID, e.Cmdline = &preseed.ID, "auto=true" })
	web01 := seed.Machine(t, server.DB, "web01", func(m *models.Machine) { m.Cmdline = "console=ttyS0" })
	at := fmt.Sprintf("/api/v1/boot-entries/%d/preview", entry.ID)

	const of = "#!ipxe\n# %s via %s\nkernel http://example.com/media/debian-13/vmlinuz BOOTIF=01-${netX/mac:hexhyp} %s\n" +
		"boot || chain http://example.com/install/%s/refused?secure=${efi/SecureBoot}&error=${errno}\n"
	check.Equal(t, "for one that is made up", apptest.Read[body](operator.Survive("POST", at, body{}).Is(200)), body{
		"script":  body{"text": fmt.Sprintf(of, "example", "Debian 13", "auto=true", "example"), "error": ""},
		"answers": body{"text": "d-i netcfg/get_hostname string example\n", "error": ""},
	})
	check.Equal(t, "for one that is here, before it is saved", apptest.Read[body](operator.Survive("POST", at, body{
		"machine_id": web01.ID, "changes": body{"name": "Trixie", "cmdline": "quiet", "template_id": nil},
	}).Is(200)), body{"script": body{"text": fmt.Sprintf(of, "web01", "Trixie", "quiet console=ttyS0", web01.Token), "error": ""}, "answers": nil})
	check.Equal(t, "what is saved", apptest.Read[body](operator.Get(fmt.Sprint("/api/v1/boot-entries/", entry.ID)).Is(200))["name"], any("Debian 13"))

	wrong := apptest.Read[response.ErrorBody](operator.Post(at, body{"changes": body{"kernel": "vmlinuz"}}).Is(422))
	check.Contains(t, wrong.Fields["kernel"], "This is neither a path on this server")
	operator.Post(at, body{"machine_id": 4040404}).Is(404)
	operator.Post("/api/v1/boot-entries/4040404/preview", body{}).Is(404)

	// What a machine would be told instead is no error of whoever asks.
	check.OK(t, server.DB.Model(preseed).UpdateColumn("body", "{{ hostname | upcase }}").Error)
	const why = "The answer file debian-preseed can’t be filled in. There is no filter called “upcase”."
	check.Equal(t, "with a mistake in it", apptest.Read[body](operator.Post(at, body{}).Is(200)), body{
		"script": body{"text": "", "error": why}, "answers": body{"text": "", "error": why},
	})
}

func TestWhatIsNotAnEntryIsRefused(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	for _, answer := range []*apptest.Answer{
		operator.Get("/api/v1/boot-entries/x"), operator.Delete("/api/v1/boot-entries/0"), operator.Patch("/api/v1/boot-entries/x", body{}),
		operator.Post("/api/v1/boot-entries", "nonsense"), operator.Patch("/api/v1/boot-entries/1", "nonsense"),
		operator.Post("/api/v1/boot-entries/x/preview", body{}), operator.Post("/api/v1/boot-entries/1/preview", "nonsense"),
	} {
		answer.Is(400)
	}
}
