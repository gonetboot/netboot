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

package machines_test

import (
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	body = map[string]any
	list = []any
)

const path = "/api/v1/machines"

// without is an answer without what is another one each time.
func without(answer body, names ...string) body {
	for _, name := range names {
		delete(answer, name)
	}
	return answer
}

// lab is a server with a network, and a group whose machines install Debian.
type lab struct {
	*apptest.Server
	operator *apptest.Client
	servers  *models.Network
	debian   *models.BootEntry
	web      *models.Group
}

func start(t *testing.T) *lab {
	t.Helper()
	t.Parallel()
	server := apptest.Start(t)
	preseed := seed.Template(t, server.DB, "debian-preseed")
	l := &lab{Server: server, operator: server.As(models.RoleOperator)}
	l.servers = seed.Network(t, server.DB, "Servers", "198.51.100.0/24", func(n *models.Network) {
		n.Gateway, n.Domain, n.MTU = seed.IP("198.51.100.1"), "example.net", 1500
	})
	l.debian = seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) {
		e.Icon, e.TemplateID, e.Variables = "debian", &preseed.ID, map[string]string{"disk": "/dev/sda", "root_password": "correct horse battery"}
	})
	l.web = seed.Group(t, server.DB, "Web servers", func(g *models.Group) { g.BootEntryID, g.Cmdline = &l.debian.ID, "console=ttyS0,115200" })
	return l
}

func (l *lab) at(id any) string { return fmt.Sprint(path, "/", id) }

func TestAMachineCanHaveAnAnswerFileOfItsOwn(t *testing.T) {
	l := start(t)
	file := func(name string, format models.Format) uint64 {
		return seed.Template(t, l.DB, name, func(f *models.Template) { f.Format, f.Body = format, "# "+name+"\n" }).ID
	}
	webs, own, kickstart := file("web-preseed", models.FormatPreseed), file("web01-preseed", models.FormatPreseed), file("rhel-kickstart", models.FormatKickstart)
	l.operator.Patch(fmt.Sprint("/api/v1/groups/", l.web.ID), body{"template_id": webs}).Is(200)
	made := apptest.Read[body](l.operator.Post(path, body{"name": "web01", "group_id": l.web.ID, "template_id": own}).Is(201))
	at := l.at(uint64(made["id"].(float64)))

	type said struct {
		State    string
		Reason   string
		Template *struct{ Name, From, Wrong string }
		Own      *struct{ Name string } `json:"own_template"`
	}
	type sent struct{ Answers *struct{ Text, Error string } }
	is := func(to body) (string, string, string) {
		t.Helper()
		l.operator.Patch(at, to).Is(200)
		m, preview := apptest.Read[said](l.operator.Get(at).Is(200)), apptest.Read[sent](l.operator.Get(at+"/preview").Is(200))
		its, gets, text := "", "", ""
		if m.Own != nil {
			its = m.Own.Name
		}
		if m.Template != nil {
			gets = m.Template.Name + " by its " + m.Template.From + ", " + m.State + m.Reason + m.Template.Wrong
		}
		if preview.Answers != nil {
			text = preview.Answers.Text + preview.Answers.Error
		}
		return its, gets, text
	}
	const wrong = "rhel-kickstart is a Kickstart file, and Debian 13 reads a preseed file."
	for _, c := range []struct {
		what            string
		to              body
		its, gets, text string
	}{
		{"its own", body{}, "web01-preseed", "web01-preseed by its machine, ready", "# web01-preseed\n"},
		{"one that its installer cannot read", body{"template_id": kickstart}, "rhel-kickstart", "rhel-kickstart by its machine, cannot_boot" + wrong + wrong, wrong},
		{"none", body{"template_id": nil}, "", "web-preseed by its group, ready", "# web-preseed\n"},
		{"something that makes nothing of it", body{"template_id": own, "boot_entry_id": seed.Entry(t, l.DB, "Memtest86+ 7").ID}, "web01-preseed", "", ""},
	} {
		its, gets, text := is(c.to)
		check.Equal(t, c.what, []string{its, gets, text}, []string{c.its, c.gets, c.text})
	}
	check.Equal(t, "one that is not here", apptest.Read[response.ErrorBody](l.operator.Patch(at, body{"template_id": 99}).Is(422)).Fields,
		map[string]string{"template_id": "This answer file is not here."})
}

func TestAnOperatorAddsAMachineAndHasItInstall(t *testing.T) {
	l := start(t)
	made := apptest.Read[body](l.operator.Survive("POST", path, body{
		"name": "web01", "comment": "Rack A", "stage": "staging", "group_id": l.web.ID, "cmdline": "quiet",
		"variables": body{"packages": "htop"},
		"interfaces": list{
			body{"name": "eno1", "mac": "52-54-00-4A-10-0B", "next_free_on": l.servers.ID, "fixed": true, "primary": true, "vlan": 20},
			body{"name": "eno2", "mac": "52:54:00:4a:10:0c", "mtu": 9000},
		},
	}).Is(201))
	id := uint64(made["id"].(float64))
	at := l.at(id)
	check.Equal(t, "what came of it", without(made, "id"), body{"name": "web01", "mac": "52:54:00:4a:10:0b", "address": "198.51.100.2"})

	is := body{
		"name": "web01", "group_id": float64(l.web.ID), "boot_entry_id": float64(l.debian.ID), "icon": "debian", "system": "Debian 13", "installs": true,
		"usual_minutes": nil, "state": "ready", "at": nil, "percent": 0.0, "minutes_left": nil, "lacks": list{}, "reason": "",
		"template":     body{"id": float64(*l.debian.TemplateID), "name": "debian-preseed", "format": "preseed", "from": "boot_entry", "wrong": ""},
		"last_install": "", "installed_at": nil,
		"mac": "52:54:00:4a:10:0b", "address": "198.51.100.2",
	}
	card := body{
		"name": "eno1", "mac": "52:54:00:4a:10:0b", "address": "198.51.100.2", "fixed": true, "gateway": "", "mtu": 0.0, "dns_name": "", "vlan": 20.0,
		"ipv6_address": "", "ipv6_prefix": 0.0, "ipv6_gateway": "", "primary": true,
		"network": body{"id": float64(l.servers.ID), "name": "Servers", "subnet": "198.51.100.0/24"},
	}
	other := body{
		"name": "eno2", "mac": "52:54:00:4a:10:0c", "address": "", "fixed": false, "gateway": "", "mtu": 9000.0, "dns_name": "", "vlan": 0.0,
		"ipv6_address": "", "ipv6_prefix": 0.0, "ipv6_gateway": "", "primary": false, "network": nil,
	}
	want := body{
		"comment": "Rack A", "stage": "staging", "hostname": "", "fqdn": "web01.example.net", "own_choice": false, "own_template": nil, "next_boot": "system",
		"group": body{
			"id": float64(l.web.ID), "name": "Web servers", "paused": false, "cmdline": "console=ttyS0,115200", "others": 0.0, "others_installed": 0.0,
		},
		"boot_entry": body{"id": float64(l.debian.ID), "name": "Debian 13", "method": "linux", "lacks": list{}},
		"cmdline":    "quiet", "variables": body{"packages": "htop"}, "hidden_variables": list{},
		"told": list{
			body{"name": "disk", "value": "/dev/sda", "hidden": false, "from": "boot_entry"},
			body{"name": "packages", "value": "htop", "hidden": false, "from": "machine"},
			body{"name": "root_password", "value": "", "hidden": true, "from": "boot_entry"},
		},
		"interfaces": list{card, other}, "install": nil, "bootloader_at": nil, "last_boot_at": nil,
	}
	maps.Copy(want, is)
	got := apptest.Read[body](l.operator.Survive("GET", at, nil).Is(200))
	check.Equal(t, "all there is to say of it", without(got, "id", "created_at", "updated_at"), want)

	all := apptest.Read[struct{ Items, Groups []body }](l.operator.Survive("GET", path, nil).Is(200))
	check.Equal(t, "what the list says of it", without(all.Items[0], "id"), is)
	check.Equal(t, "and of its group", all.Groups, []body{{
		"id": float64(l.web.ID), "name": "Web servers", "paused": false, "boot_entry": body{"id": float64(l.debian.ID), "name": "Debian 13", "icon": "debian"},
		"template": nil,
	}})

	sent := apptest.Read[struct{ Script, Answers struct{ Text, Error string } }](l.operator.Get(at + "/preview").Is(200))
	check.Contains(t, sent.Script.Text, "console=ttyS0,115200 quiet")
	check.Contains(t, sent.Answers.Text, "d-i mirror/country")

	// One that goes on, and that somebody says has finished.
	began := db.Now().Add(-10 * time.Minute)
	seed.Install(t, l.DB, &models.Machine{ID: id}, l.debian, func(i *models.Install) { i.StartedAt, i.AnsweredAt = began, new(began.Add(time.Minute)) })
	l.operator.Survive("POST", at+"/did-finish", nil).Is(204)
	l.operator.Post(at+"/did-finish", nil).Is(409)
	got = apptest.Read[body](l.operator.Get(at).Is(200))
	check.Equal(t, "how it is doing", []any{got["state"], got["next_boot"]}, []any{"installed", "own_disk"})
	check.Equal(t, "its last install", got["install"], any(body{
		"system": "Debian 13", "outcome": "finished", "reason": "", "started_at": began.Format("2006-01-02T15:04:05.999Z"),
		"answered_at": began.Add(time.Minute).Format("2006-01-02T15:04:05.999Z"), "bootloader_at": nil, "ended_at": nil, "restarted_at": nil,
	}))

	// What the others in its group did says how long the next one takes.
	web02 := seed.Machine(t, l.DB, "web02", func(m *models.Machine) { m.GroupID = &l.web.ID })
	seed.Install(t, l.DB, web02, l.debian, func(i *models.Install) {
		i.StartedAt, i.EndedAt, i.Outcome = began, new(began.Add(7*time.Minute)), models.OutcomeFinished
	})
	got = apptest.Read[body](l.operator.Get(at).Is(200))
	group := got["group"].(body)
	check.Equal(t, "how they are doing", []any{group["others"], group["others_installed"], got["usual_minutes"]}, []any{1.0, 1.0, 7.0})

	changed := apptest.Read[body](l.operator.Survive("PATCH", at, body{
		"group_id": nil, "comment": "", "interfaces": list{body{"name": "eno1", "mac": "52:54:00:4a:10:0b"}},
	}).Is(200))
	check.Equal(t, "what is another now", []any{changed["group"], changed["comment"], changed["address"], len(changed["interfaces"].(list)), changed["boot_entry"]},
		[]any{nil, "", "", 1, nil})
	check.Equal(t, "what stayed", []any{changed["name"], changed["stage"], changed["cmdline"]}, []any{"web01", "staging", "quiet"})

	l.operator.Survive("DELETE", at, nil).Is(204)
	for _, answer := range []*apptest.Answer{
		l.operator.Get(at), l.operator.Delete(at), l.operator.Patch(at, body{}), l.operator.Get(at + "/preview"), l.operator.Post(at+"/did-finish", nil),
	} {
		answer.Is(404)
	}
}

func TestAnOperatorLooksAfterSeveralAtOnce(t *testing.T) {
	l := start(t)
	line := func(name, mac string) body {
		return body{"name": name, "group_id": l.web.ID, "interfaces": list{body{"mac": mac, "next_free_on": l.servers.ID}}}
	}
	rack := list{line("web01", "52:54:00:4a:10:01"), line("web02", "52:54:00:4a:10:02"), line("web03", "52:54:00:4a:10:03")}
	added := apptest.Read[response.List[body]](l.operator.Survive("POST", path+"/several", body{"machines": rack}).Is(201))
	ids := make(list, len(added.Items))
	for i, one := range added.Items {
		ids[i] = one["id"]
		check.Equal(t, "what came of one", without(one, "id"), body{
			"name": fmt.Sprint("web0", i+1), "mac": fmt.Sprint("52:54:00:4a:10:0", i+1), "address": fmt.Sprint("198.51.100.", i+2),
		})
	}
	wrong := apptest.Read[response.ErrorBody](l.operator.Post(path+"/several", body{"machines": list{rack[0], line("web04", "")}}).Is(422))
	check.Equal(t, "what is wrong, at its place", wrong.Fields, map[string]string{
		"machines.0.name": "web01 is already a machine, in Web servers.", "machines.0.interfaces.0.mac": "web01 has this one.",
	})

	are := func() map[any]any {
		all := apptest.Read[response.List[body]](l.operator.Get(path).Is(200))
		states := map[any]any{}
		for _, one := range all.Items {
			states[one["name"]] = one["state"]
		}
		return states
	}
	memtest := seed.Entry(t, l.DB, "Memtest86+ 7")
	first := ids[:1]
	l.operator.Survive("POST", path+"/own-disk", body{"ids": ids}).Is(204)
	l.operator.Survive("POST", path+"/boot-entry", body{"ids": first, "boot_entry_id": memtest.ID}).Is(204)
	check.Equal(t, "how they are doing", are(), map[any]any{"web01": "own_disk", "web02": "own_disk", "web03": "own_disk"})

	asked := apptest.Read[body](l.operator.Survive("POST", path+"/install", body{"ids": ids}).Is(200))
	check.Equal(t, "who installs", asked, body{"asked": 2.0, "not_asked": list{
		body{"id": first[0], "name": "web01", "why": "Memtest86+ 7 only starts, and installs nothing."},
	}})
	asked = apptest.Read[body](l.operator.Survive("POST", path+"/start", body{"ids": first}).Is(200))
	check.Equal(t, "who starts", asked, body{"asked": 1.0, "not_asked": list{}})
	seen := body{fmt.Sprint(first[0]): l.debian.ID}
	asked = apptest.Read[body](l.operator.Survive("POST", path+"/start", body{"ids": first, "boot_entries": seen}).Is(200))
	check.Equal(t, "who starts, when it was seen to boot something else", asked, body{"asked": 0.0, "not_asked": list{
		body{"id": first[0], "name": "web01", "why": "It is set to Memtest86+ 7 by now."},
	}})
	check.Equal(t, "how they are doing then", are(), map[any]any{"web01": "ready", "web02": "ready", "web03": "ready"})

	l.operator.Survive("POST", path+"/group", body{"ids": ids}).Is(204)
	check.Equal(t, "in no group", are(), map[any]any{"web01": "ready", "web02": "nothing", "web03": "nothing"})
	l.operator.Survive("POST", path+"/delete", body{"ids": ids[1:]}).Is(204)
	check.Equal(t, "who is left", len(are()), 1)
	l.operator.Post(path+"/delete", body{"ids": ids}).Is(404)

	many := make([]int, 10_001)
	for i := range many {
		many[i] = i + 1
	}
	for _, what := range []string{"install", "start", "own-disk", "boot-entry", "group", "delete"} {
		none := apptest.Read[response.ErrorBody](l.operator.Post(path+"/"+what, body{"ids": list{}}).Is(422))
		check.Equal(t, "without any", none.Fields, map[string]string{"ids": "Pick a machine first."})
		more := apptest.Read[response.ErrorBody](l.operator.Post(path+"/"+what, body{"ids": many}).Is(422))
		check.Equal(t, "with too many", more.Fields, map[string]string{"ids": "This can be done to 10000 machines at a time."})
		l.operator.Post(path+"/"+what, "nonsense").Is(400)
		l.operator.Post(path+"/"+what, body{"ids": first, "machine": 1}).Is(400)
		if what != "delete" {
			l.operator.Post(path+"/"+what, body{"ids": list{4711}}).Is(404)
		}
	}
	check.Equal(t, "it is still there", len(are()), 1)
}

func TestWhoeverMayOnlyLookIsToldNoSecrets(t *testing.T) {
	l := start(t)
	secret := body{"packages": "htop", "wifi_psk": "battery staple"}
	made := apptest.Read[body](l.operator.Post(path, body{"name": "web01", "group_id": l.web.ID, "variables": secret}).Is(201))
	at := l.at(made["id"])
	for _, client := range []*apptest.Client{l.As(models.RoleViewer), l.Script(models.RoleViewer)} {
		answer := client.Get(at).Is(200)
		got := apptest.Read[body](answer)
		check.Equal(t, "what they read", []any{got["variables"], got["hidden_variables"]}, []any{body{"packages": "htop"}, list{"wifi_psk"}})
		for _, word := range []string{"battery staple", "correct horse battery"} {
			check.Lacks(t, string(answer.Body)+string(client.Get(path).Is(200).Body), word)
		}
		client.Get(at + "/preview").Is(403)
	}
	got := apptest.Read[body](l.Script(models.RoleOperator).Get(at).Is(200))
	check.Equal(t, "what whoever changes it reads", []any{got["variables"], got["hidden_variables"]}, []any{secret, list{}})
}

func TestWhatIsNotAMachineIsRefused(t *testing.T) {
	l := start(t)
	for _, answer := range []*apptest.Answer{
		l.operator.Get(path + "/x"), l.operator.Get(path + "/x/preview"), l.operator.Delete(path + "/0"), l.operator.Patch(path+"/x", body{}),
		l.operator.Post(path+"/x/did-finish", nil), l.operator.Post(path, "nonsense"), l.operator.Patch(path+"/1", "nonsense"),
		l.operator.Post(path+"/several", "nonsense"), l.operator.Post(path, body{"interfaces": list{body{"mac_address": ""}}}),
	} {
		answer.Is(400)
	}
	wrong := apptest.Read[response.ErrorBody](l.operator.Post(path, body{"name": " ", "interfaces": list{body{"mac": "52:54"}}}).Is(422)).Fields
	check.Equal(t, "what is wrong, at its field", wrong, map[string]string{
		"name": "It needs a name.", "interfaces.0.mac": "A MAC has six parts, and this has two.",
	})
}
