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
	check.Equal(t, "which it is", got["id"], any("kickstart"))
	check.Equal(t, "what a new file is made from", got["choices"], any(list{
		body{"name": "filesystem", "label": "Root filesystem", "help": "", "type": "choice", "default": "xfs", "options": list{
			body{"value": "xfs", "name": "xfs"}, body{"value": "ext4", "name": "ext4"}, body{"value": "btrfs", "name": "btrfs"},
			body{"value": "per-machine", "name": "Each machine says"},
		}},
		body{"name": "swap", "label": "Swap", "help": "", "type": "choice", "default": "none", "options": list{
			body{"value": "none", "name": "None"}, body{"value": "1024", "name": "1 GB"}, body{"value": "2048", "name": "2 GB"},
			body{"value": "4096", "name": "4 GB"}, body{"value": "8192", "name": "8 GB"},
		}},
		body{
			"name": "separate_boot", "label": "A /boot of its own, 1 GB", "help": "What Red Hat’s family and Debian’s recovery guides expect.",
			"type": "boolean", "default": "true", "options": list{},
		},
	}))
	first := got["sections"].(list)[0].(body)
	check.Equal(t, "its first part", []any{first["id"], first["label"]}, []any{"mode", "Install mode and source"})
	check.Equal(t, "what comes first in that", first["directives"].(list)[0], any(body{
		"id": "text", "label": "Install without a graphical installer", "required": true, "repeatable": false, "instead_of": "", "fields": list{},
		"description": "A machine being installed over the network has nobody watching it, and the graphical installer needs a video mode it may not get.",
	}))

	for _, id := range []string{"other", "any"} {
		check.Equal(t, "of one that nothing is known of", string(viewer.Get("/api/v1/formats/"+id).Is(200).Body), `{"id":"`+id+`","choices":[],"sections":[]}`)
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

	got := read("kickstart", "text\n\n{% include 'find-disks' %}\n%packages\n")
	check.Equal(t, "where it says what", got["lines"].(body)["text"], any(list{1.0}))
	problems := map[any]any{}
	for _, one := range got["problems"].(list) {
		problems[one.(body)["title"]] = one
	}
	check.Equal(t, "a snippet that is not there", problems["There is no snippet called “find-disks”"], any(body{
		"title": "There is no snippet called “find-disks”", "more": "The nearest is find-disk.", "line": 3.0, "also": 0.0, "stops": true, "mend": "",
	}))
	check.True(t, "and what the installer needs", len(problems) > 2)

	check.Equal(t, "what is wrong with nothing", read("other", ""), body{"lines": body{}, "problems": list{}})
	viewer.Post("/api/v1/formats/yaml/read", body{}).Is(404)
	viewer.Post("/api/v1/formats/any/read", body{"text": ""}).Is(400)
}

func TestWhereADirectiveGoesInAText(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	const at = "/api/v1/formats/kickstart/place"
	got := operator.Post(at, body{"body": "text\nlang en_US.UTF-8\n", "directive": "reboot", "values": body{"action": "halt"}}).Is(200)
	check.Equal(t, "what changes", string(got.Body), `{"line":2,"remove":0,"lines":["halt"],"found":2}`)
	got = operator.Post(at, body{"body": "text\n", "directive": "text"}).Is(200)
	check.Equal(t, "when it is there", string(got.Body), `{"line":1,"remove":0,"lines":[],"found":1}`)

	fields := apptest.Read[response.ErrorBody](operator.Post(at, body{"directive": "reboot", "values": body{"action": "sleep"}}).Is(422)).Fields
	check.Equal(t, "what is wrong", fields, map[string]string{"action": "This is one of reboot, poweroff, halt."})
	operator.Post(at, body{"directive": "nonsense"}).Is(404)
	operator.Post(at, body{"id": "text"}).Is(400)
}
