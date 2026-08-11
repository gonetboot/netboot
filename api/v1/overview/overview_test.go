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

package overview_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	body = map[string]any
	list = []any
)

func TestWhatThereIsAtAGlance(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	viewer := server.As(models.RoleViewer)
	nobody := body{"count": 0.0, "machines": list{}}
	check.Equal(t, "at first", apptest.Read[body](viewer.Get("/api/v1/overview").Is(200)), body{
		"machines": 0.0, "installing": nobody, "needing": nobody, "groups": list{}, "alone": nobody, "last_installed": nil,
		"strangers": body{"count": 0.0, "items": list{}}, "begun": false, "can_boot": false,
	})

	debian := seed.Entry(t, server.DB, "Debian 13", func(e *models.BootEntry) { e.Icon = "debian" })
	web := seed.Group(t, server.DB, "Web servers", func(g *models.Group) { g.BootEntryID, g.Paused = &debian.ID, true })
	seed.Group(t, server.DB, "Lab")
	began, ended := db.Now().Add(-9*time.Minute), db.Now()
	for _, outcome := range []models.Outcome{models.OutcomeFinished, models.OutcomeStopped, models.OutcomeNone} {
		machine := seed.Machine(t, server.DB, "web"+string(outcome), func(m *models.Machine) { m.GroupID, m.LastBootAt = &web.ID, &ended })
		seed.Install(t, server.DB, machine, debian, func(i *models.Install) {
			if i.StartedAt, i.Outcome = began, outcome; outcome != models.OutcomeNone {
				i.EndedAt = &ended
			}
		})
	}
	seed.Machine(t, server.DB, "kiosk-lobby")
	asked := time.Date(2000, 12, 23, 14, 30, 0, 0, time.UTC)
	for i := range 4 {
		at := asked.Add(time.Duration(i) * time.Minute)
		stranger := models.Stranger{MAC: models.MAC(fmt.Sprint("9c:6b:00:1e:42:a", i)), Address: seed.IP("10.20.0.151"), Times: i + 1, FirstAt: asked, LastAt: at}
		check.OK(t, server.DB.Create(&stranger).Error)
	}

	got := apptest.Read[body](viewer.Survive("GET", "/api/v1/overview", nil).Is(200))
	some := func(of any) list {
		all := list{of.(body)["count"]}
		for _, machine := range of.(body)["machines"].(list) {
			all = append(all, machine.(body)["name"])
		}
		return all
	}
	check.Equal(t, "how many there are", got["machines"], any(4.0))
	check.Equal(t, "what installs", some(got["installing"]), list{1.0, "web"})
	check.Equal(t, "what needs somebody", some(got["needing"]), list{1.0, "webstopped"})
	check.Equal(t, "what is in no group", some(got["alone"]), list{1.0, "kiosk-lobby"})
	check.Equal(t, "what was done last", got["last_installed"].(body)["name"], any("webfinished"))
	check.Equal(t, "how far it is", []any{got["begun"], got["can_boot"]}, []any{true, false})

	groups := got["groups"].(list)
	first := groups[0].(body)
	check.Equal(t, "who is in a group", some(first), list{3.0, "web", "webfinished", "webstopped"})
	delete(first, "machines")
	check.Equal(t, "what is said of it", first, body{
		"id": float64(web.ID), "name": "Web servers", "paused": true, "count": 3.0, "installed": 1.0,
		"boot_entry": body{"id": float64(debian.ID), "name": "Debian 13", "icon": "debian"},
	})
	check.Equal(t, "of one that says nothing", []any{groups[1].(body)["boot_entry"], some(groups[1])}, []any{nil, list{0.0}})

	strangers := got["strangers"].(body)
	check.Equal(t, "how many asked, and how many are told", []any{strangers["count"], len(strangers["items"].(list))}, []any{4.0, 3})
	check.Equal(t, "the last of them", strangers["items"].(list)[0], any(body{
		"mac": "9c:6b:00:1e:42:a3", "address": "10.20.0.151", "times": 4.0, "first_at": "2000-12-23T14:30:00Z", "last_at": "2000-12-23T14:33:00Z",
	}))
}

func TestHowManyThereAreAndWhatRuns(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	server := apptest.Start(t, func(c *config.Config) { c.Addr, c.DataDir = "10.20.0.5:8080", folder })
	ivo := server.Somebody(models.RoleViewer)
	viewer := server.SignedIn(ivo)
	// One bootloader is here, one is empty, and one is only for Windows, which is not counted.
	for name, code := range map[string]string{"snponly.efi": "code", "undionly.kpxe": "", "wimboot": "code"} {
		file := filepath.Join(folder, "media", "ipxe", name)
		check.OK(t, os.MkdirAll(filepath.Dir(file), 0o750))
		check.OK(t, os.WriteFile(file, []byte(code), 0o600))
	}
	// One system is here, and the other was here until somebody took its files away.
	check.OK(t, os.Mkdir(filepath.Join(folder, "media", "debian-13-x86_64"), 0o750))
	for _, slug := range []string{"debian-13-x86_64", "rocky-9-x86_64"} {
		check.OK(t, server.DB.Create(&models.Media{Name: slug, Slug: slug, Files: 2, StartedAt: db.Now()}).Error)
	}
	seed.Machine(t, server.DB, "web01")
	seed.Network(t, server.DB, "Servers", "10.20.0.0/24", func(n *models.Network) { n.RangeFrom, n.RangeTo = seed.IP("10.20.0.150"), seed.IP("10.20.0.199") })
	off := body{"status": "off", "ports": list{}, "why": ""}
	got := apptest.Read[body](viewer.Survive("GET", "/api/v1/status", nil).Is(200))
	check.Equal(t, "with nothing started", got, body{
		"me":     body{"id": float64(ivo.ID), "role": "viewer"},
		"counts": body{"machines": 1.0, "groups": 0.0, "networks": 1.0, "boot_entries": 0.0, "media": 1.0, "templates": 0.0},
		"http":   body{"status": "listening", "ports": list{8080.0}, "why": ""}, "tftp": off,
		"dhcp":        body{"status": "off", "ports": list{}, "why": "", "mode": "off", "addresses": 0.0, "in_use": 0.0},
		"bootloaders": body{"all": 5.0, "missing": 4.0},
	})
}

// A page that is open goes by this to find out that it is somebody else's by now.
func TestTheStatusSaysWhoAsks(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	owen := server.Somebody(models.RoleOperator)
	browser := server.SignedIn(owen)
	asks := func(client *apptest.Client) any {
		return apptest.Read[body](client.Get("/api/v1/status").Is(200))["me"]
	}
	check.Equal(t, "whoever is signed in", asks(browser), any(body{"id": float64(owen.ID), "role": "operator"}))
	check.OK(t, server.DB.Model(owen).Update("role", models.RoleViewer).Error)
	check.Equal(t, "once they may do less", asks(browser), any(body{"id": float64(owen.ID), "role": "viewer"}))
	check.Equal(t, "with a token that may do less than its owner", asks(server.Script(models.RoleViewer)).(body)["role"], any("viewer"))
}

// They listen where only this computer can ask, on whatever ports are free.
func TestTheStatusSaysWhatRuns(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t, func(c *config.Config) {
		c.DataDir = t.TempDir()
		c.Settings = map[string]string{
			"TFTP_ADDR": "192.0.2.1:0", "DHCP_MODE": "server", "DHCP_ADDR": "127.0.0.1:0", "DHCP_SERVER_IP": "10.20.0.5",
		}
	})
	network := seed.Network(t, server.DB, "Servers", "10.20.0.0/24", func(n *models.Network) { n.RangeFrom, n.RangeTo = seed.IP("10.20.0.150"), seed.IP("10.20.0.199") })
	seed.Lease(t, server.DB, network, "10.20.0.151", "9c:6b:00:1e:42:a7")
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.App.Run(ctx) }()
	end := sync.OnceFunc(func() { stop(); check.OK(t, <-done) })
	defer end()

	viewer := server.As(models.RoleViewer)
	var tftp, dhcp body
	for began := time.Now(); tftp["status"] != "failed" || dhcp["status"] != "listening"; time.Sleep(time.Millisecond) {
		check.True(t, "it runs", time.Since(began) < 10*time.Second)
		got := apptest.Read[body](viewer.Get("/api/v1/status").Is(200))
		tftp, dhcp = got["tftp"].(body), got["dhcp"].(body)
	}
	check.True(t, "it says why TFTP does not", tftp["why"] != "" && len(tftp["ports"].(list)) == 0)
	check.Equal(t, "how many ports DHCP has", len(dhcp["ports"].(list)), 1)
	check.Equal(t, "what it gives out", []any{dhcp["mode"], dhcp["in_use"], dhcp["addresses"]}, []any{"server", 1.0, 50.0})

	end() // or what fails now could be something that the server asks for by itself
	viewer.Survive("GET", "/api/v1/status", nil)
}
