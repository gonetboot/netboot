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
	"maps"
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

func TestWhatAFileOfAFormatCanSay(t *testing.T) {
	t.Parallel()
	viewer := apptest.Start(t).As(models.RoleViewer)
	got := apptest.Read[body](viewer.Get("/api/v1/formats/kickstart").Is(200))
	field := func(kind, name, label, preset string, more body) body {
		all := body{
			"name": name, "label": label, "help": "", "empty": "", "unit": "", "type": kind, "default": preset, "optional": false,
			"options": list{}, "when": nil, "own": nil, "shared": false,
		}
		maps.Copy(all, more)
		return all
	}
	options := func(names ...string) list {
		all := list{}
		for i := 0; i < len(names); i += 2 {
			all = append(all, body{"value": names[i], "name": names[i+1], "says": ""})
		}
		return all
	}
	check.Equal(t, "which it is", got["id"], any("kickstart"))
	check.Equal(t, "what a new file is made from", got["choices"], any(list{
		field("choice", "filesystem", "Root filesystem", "xfs", body{"options": options("xfs", "xfs", "ext4", "ext4", "btrfs", "btrfs", "per-machine", "Each machine says")}),
		field("choice", "swap", "Swap", "none", body{"options": options("none", "None", "1024", "1 GB", "2048", "2 GB", "4096", "4 GB", "8192", "8 GB")}),
		field("boolean", "separate_boot", "A /boot of its own, 1 GB", "true", body{"help": "What Red Hat’s family and Debian’s recovery guides expect."}),
	}))

	all := map[any]body{}
	for _, section := range got["sections"].(list) {
		for _, d := range section.(body)["directives"].(list) {
			all[d.(body)["id"]] = d.(body)
		}
	}
	first := got["sections"].(list)[0].(body)
	check.Equal(t, "its first part", []any{first["id"], first["label"]}, []any{"mode", "How it installs"})
	check.Equal(t, "one without anything to ask", all["text"], body{
		"id": "text", "label": "No graphical installer", "question": "", "hint": "", "required": true, "repeatable": false, "instead_of": "", "offered": true, "fields": list{},
		"description": "Nobody watches a machine that is installed over the network, and the graphical installer needs a screen that it may not get.",
	})
	check.Equal(t, "one that is an alternative", []any{all["network-dhcp"]["instead_of"], all["network-static"]["question"]}, []any{"network-static", "Address"})
	check.Equal(t, "what each machine can have its own of", all["timezone"]["fields"].(list)[0], any(field("text", "zone", "Time zone", `{{ timezone | default("UTC") }}`, body{
		"own": body{"variable": "timezone", "before": `{{ timezone | default("`, "otherwise": "UTC", "after": `") }}`, "alone": false},
	})))
	check.Equal(t, "with nothing for those that have none", all["url"]["fields"].(list)[0].(body)["own"], any(body{
		"variable": "repo_url", "before": "{{ repo_url }}", "otherwise": "", "after": "", "alone": true,
	}))
	check.Equal(t, "what is only asked with some answer", all["reboot"]["fields"].(list)[1].(body)["when"], any(body{"action": "reboot"}))
	check.Equal(t, "the snippets that have their place", got["placed"], any(list{"find-disk", "wipe-disk"}))

	for _, id := range []string{"other", "any"} {
		check.Equal(t, "of one that nothing is known of", string(viewer.Get("/api/v1/formats/"+id).Is(200).Body), `{"id":"`+id+`","choices":[],"sections":[],"placed":[]}`)
	}
	viewer.Get("/api/v1/formats/yaml").Is(404)
}

func TestATextIsReadWhileItIsWritten(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	viewer := server.As(models.RoleViewer)
	seed.Snippet(t, server.DB, "find-disk")
	read := func(format, text string) body {
		return apptest.Read[body](viewer.Survive("POST", "/api/v1/formats/"+format+"/read", body{"body": text}).Is(200))
	}
	lines := func(from, to float64) body { return body{"from": from, "to": to} }

	got := read("kickstart", "# One\n# Two\n\ntext\n{% if a %}\n# Three\nselinux --permissive\n{% endif %}\nfrobnicate\nlang C --addsupport=de\n%end\n%post\n{% include 'find-disks' %}\n%end\n")
	check.Equal(t, "what it says", got["settings"], any(list{
		body{"id": "text", "lines": list{lines(4, 4)}, "values": body{}, "within": nil},
		body{"id": "selinux", "lines": list{lines(7, 7)}, "values": body{"mode": "permissive"}, "within": body{"word": "if", "says": "a", "line": 5.0}},
		body{"id": "lang", "lines": list{lines(10, 10)}, "values": nil, "within": nil},
		body{"id": "post", "lines": list{lines(12, 14)}, "values": body{"snippets": "{% include 'find-disks' %}"}, "within": nil},
	}))
	check.Equal(t, "its parts", got["parts"], any(list{
		body{"from": 1.0, "to": 3.0, "title": "About this file", "heading": 0.0, "section": "", "offers": list{}},
		body{"from": 4.0, "to": 4.0, "title": "How it installs", "heading": 0.0, "section": "mode", "offers": list{"mode"}},
		body{"from": 5.0, "to": 9.0, "title": "Security and services", "heading": 0.0, "section": "security", "offers": list{"security"}},
		body{"from": 10.0, "to": 11.0, "title": "Language and keyboard", "heading": 0.0, "section": "localisation", "offers": list{"localisation"}},
		body{"from": 12.0, "to": 14.0, "title": "After the install", "heading": 0.0, "section": "scripts", "offers": list{"scripts"}},
	}))
	check.Equal(t, "what is for people", got["notes"], any(list{lines(1, 2), lines(6, 6)}))
	check.Equal(t, "what nobody knows", got["by_hand"], any(list{lines(9, 9), lines(11, 11)}))
	check.Equal(t, "whether it can be read", got["unreadable"], any(false))

	problems := map[any]any{}
	for _, one := range got["problems"].(list) {
		problems[one.(body)["title"]] = one
	}
	check.Equal(t, "a snippet that is not there", problems["There is no snippet called “find-disks”"], any(body{
		"title": "There is no snippet called “find-disks”", "more": "The nearest is find-disk.", "line": 13.0, "also": 0.0, "stops": true, "mend": "",
		"fix": body{"line": 13.0, "remove": 1.0, "lines": list{"{% include 'find-disk' %}"}, "found": 13.0},
	}))
	check.Equal(t, "what the installer needs", problems["“Keyboard” is missing"], any(body{
		"title": "“Keyboard” is missing", "more": "The installer stops without it, or stops to ask.", "line": 0.0, "also": 0.0, "stops": false, "mend": "keyboard", "fix": nil,
	}))

	nothing := body{"settings": list{}, "parts": list{}, "notes": list{}, "by_hand": list{}, "problems": list{}, "unreadable": false, "lines": body{}}
	check.Equal(t, "what there is of nothing", read("other", ""), nothing)
	check.Equal(t, "what nobody can read", read("cloud-init", "a: [\n")["unreadable"], any(true))
	viewer.Post("/api/v1/formats/yaml/read", body{}).Is(404)
	viewer.Post("/api/v1/formats/any/read", body{"text": ""}).Is(400)
}

func TestWhereADirectiveGoesInAText(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	const at = "/api/v1/formats/kickstart/"
	change := func(to string, asked body) (edit body, settings []any) {
		t.Helper()
		edit = apptest.Read[body](operator.Post(at+to, asked).Is(200))
		for _, s := range edit["reading"].(body)["settings"].(list) {
			settings = append(settings, s.(body)["id"], s.(body)["lines"].(list)[0].(body)["from"])
		}
		delete(edit, "reading")
		return edit, settings
	}

	edit, settings := change("place", body{"body": "text\nlang en_US.UTF-8\n", "directive": "reboot", "values": body{"action": "halt"}})
	check.Equal(t, "what changes", edit, body{"line": 2.0, "remove": 0.0, "lines": list{"halt"}, "found": 2.0})
	check.Equal(t, "what it says then", settings, []any{"text", 1.0, "reboot", 2.0, "lang", 3.0})
	edit, _ = change("place", body{"body": "text\n", "directive": "text"})
	check.Equal(t, "when it is there", edit, body{"line": 1.0, "remove": 0.0, "lines": list{}, "found": 1.0})

	const two = "{% if a %}\nselinux --permissive\n{% else %}\nselinux --enforcing\n{% endif %}\n"
	edit, settings = change("place", body{"body": two, "directive": "selinux", "line": 4, "values": body{"mode": "disabled"}})
	check.Equal(t, "what changes of the second", edit, body{"line": 4.0, "remove": 1.0, "lines": list{"selinux --disabled"}, "found": 4.0})
	check.Equal(t, "both are there", settings, []any{"selinux", 2.0, "selinux", 4.0})
	edit, settings = change("take-out", body{"body": two, "directive": "selinux", "line": 2})
	check.Equal(t, "what goes of the first", edit, body{"line": 2.0, "remove": 1.0, "lines": list{}, "found": 2.0})
	check.Equal(t, "the other is there", settings, []any{"selinux", 3.0})

	fields := apptest.Read[response.ErrorBody](operator.Post(at+"place", body{"directive": "reboot", "values": body{"action": "sleep"}}).Is(422)).Fields
	check.Equal(t, "what is wrong", fields, map[string]string{"action": "This is one of reboot, poweroff, halt."})
	operator.Post(at+"place", body{"directive": "nonsense"}).Is(404)
	operator.Post(at+"place", body{"id": "text"}).Is(400)
	operator.Post(at+"take-out", body{"body": two, "directive": "selinux", "line": 1}).Is(404)
	operator.Post(at+"take-out", body{"id": "text"}).Is(400)
}
