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

package events_test

import (
	"fmt"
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

func TestEverybodyCanReadWhatHappened(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	viewer := server.As(models.RoleViewer)
	check.Equal(t, "at first", string(viewer.Get("/api/v1/events").Is(200).Body), `{"items":[],"next":null}`)

	web := seed.Group(t, server.DB, "Web servers")
	web01 := seed.Machine(t, server.DB, "web01", func(m *models.Machine) { m.GroupID = &web.ID })
	at := time.Date(2000, 12, 23, 14, 32, 0, 0, time.UTC)
	for _, event := range []models.Event{
		{Kind: models.EventToInstall, MachineID: &web01.ID, System: "Debian 13", Person: "alice"},
		{Kind: models.EventStranger, MAC: "9c:6b:00:1e:42:a7", Address: seed.IP("10.20.0.21")},
		{Kind: models.EventFinished, MachineID: &web01.ID, System: "Debian 13", Detail: "/dev/sda", Seconds: 420},
	} {
		event.At = at
		check.OK(t, server.DB.Create(&event).Error)
	}

	all := apptest.Read[body](viewer.Survive("GET", "/api/v1/events", nil).Is(200))
	items := all["items"].(list)
	check.Equal(t, "how many, with nothing before them", []any{len(items), all["next"]}, []any{3, nil})
	finished, stranger := items[0].(body), items[1].(body)
	is := finished["machine"].(body)
	check.Equal(t, "whose it is", []any{is["name"], is["state"]}, []any{"web01", "nothing"})
	delete(finished, "machine")
	check.Equal(t, "what is said of it", finished, body{
		"id": finished["id"], "at": "2000-12-23T14:32:00Z", "kind": "finished", "mac": "", "address": "",
		"person": "", "system": "Debian 13", "detail": "/dev/sda", "seconds": 420.0,
	})
	check.Equal(t, "one that nobody has added", []any{stranger["machine"], stranger["mac"], stranger["address"]},
		[]any{nil, "9c:6b:00:1e:42:a7", "10.20.0.21"})

	read := func(query string) (kinds []any, next any) {
		t.Helper()
		got := apptest.Read[body](viewer.Get("/api/v1/events?" + query).Is(200))
		for _, item := range got["items"].(list) {
			kinds = append(kinds, item.(body)["kind"])
		}
		return kinds, got["next"]
	}
	some, next := read("limit=2")
	check.Equal(t, "the last two", some, []any{"finished", "stranger"})
	check.Equal(t, "where it goes on", next, stranger["id"])
	some, next = read(fmt.Sprint("limit=2&before=", next))
	check.Equal(t, "the rest", append(some, next), []any{"to_install", nil})
	some, _ = read(fmt.Sprint("machine_id=", web01.ID))
	check.Equal(t, "of a machine", some, []any{"finished", "to_install"})
	some, _ = read(fmt.Sprint("group_id=", web.ID, "&kind=to_install&kind=stranger"))
	check.Equal(t, "of a group, and some kinds", some, []any{"to_install"})
}

func TestWhatCannotBeLookedForIsRefused(t *testing.T) {
	t.Parallel()
	viewer := apptest.Start(t).As(models.RoleViewer)
	for query, words := range map[string]string{
		"machine_id=web01":             `"web01" can’t be the machine_id, which is a number above 0.`,
		"group_id=0":                   `"0" can’t be the group_id`,
		"before=9223372036854775808":   `can’t be the before`,
		"kind=finished&kind=installed": `Nothing that happens is of the kind "installed". It can be one of added, to_install,`,
	} {
		answer := apptest.Read[response.ErrorBody](viewer.Get("/api/v1/events?" + query).Is(400))
		check.Contains(t, answer.Error, words)
	}
}

func TestInstallsAreCountedByDay(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	viewer := server.As(models.RoleViewer)
	read := func(query string) body {
		t.Helper()
		return apptest.Read[body](viewer.Get("/api/v1/installs/days" + query).Is(200))
	}
	before := read("")
	check.Equal(t, "how many days, and what is usual before there was one", []any{len(before["days"].(list)), before["usual_minutes"]}, []any{30, nil})

	web01, debian := seed.Machine(t, server.DB, "web01"), seed.Entry(t, server.DB, "Debian 13")
	now := db.Now()
	for _, took := range []time.Duration{20 * time.Second, 7*time.Minute + 40*time.Second, 9 * time.Minute} {
		seed.Install(t, server.DB, web01, debian, func(i *models.Install) {
			i.StartedAt, i.EndedAt, i.Outcome = now.Add(-took), &now, models.OutcomeFinished
		})
	}
	seed.Install(t, server.DB, web01, debian, func(i *models.Install) { i.EndedAt, i.Outcome = &now, models.OutcomeStopped })
	viewer.Survive("GET", "/api/v1/installs/days", nil)
	for _, zone := range []string{"Asia/Kolkata", "Pacific/Honolulu"} {
		after := read("?time_zone=" + zone)
		in := check.Must[*time.Location](t)(time.LoadLocation(zone))
		today := body{"date": now.In(in).Format(time.DateOnly), "finished": 3.0, "stopped": 1.0}
		check.Equal(t, "today in "+zone, after["days"].(list)[29], any(today))
		check.Equal(t, "what is usual", after["usual_minutes"], any(8.0))
	}

	answer := apptest.Read[response.ErrorBody](viewer.Get("/api/v1/installs/days?time_zone=EST5EDT4").Is(400))
	check.Contains(t, answer.Error, `"EST5EDT4" is no time zone.`)
}
