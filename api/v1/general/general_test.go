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

package general_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

const at = "/api/v1/settings/general"

type body = map[string]any

type general struct {
	Settings, Fixed map[string]string
	Proxy           *struct{ Address, For string }
	Metrics         struct {
		Token  bool
		Fixed  string
		MadeAt *time.Time `json:"made_at"`
	}
	Server struct {
		Version, Address, Engine, Database string
		Files, Images                      string
		StartedAt                          time.Time `json:"started_at"`
	}
	Disk *struct{ All, Free, Media int64 }
}

func TestAnAdminSetsHowTheServerIsReached(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t, func(c *config.Config) { c.Database = config.Database{Brand: "SQLite", Name: "netboot.db"} })
	admin := server.As(models.RoleAdmin)
	got := apptest.Read[general](admin.Survive("GET", at, nil).Is(200))
	check.Equal(t, "what it runs on", []string{got.Server.Version, got.Server.Address, got.Server.Engine, got.Server.Database},
		[]string{apptest.Version, "127.0.0.1:0", "SQLite", "netboot.db"})
	check.True(t, "since when", time.Since(got.Server.StartedAt) < time.Minute)
	check.Equal(t, "the zone of that", got.Server.StartedAt.Location(), time.UTC)
	check.True(t, "no proxy is in front of it", got.Proxy == nil)

	got = apptest.Read[general](admin.Survive("PATCH", at, body{"public_url": "http://10.20.0.5:8080/"}).Is(200))
	check.Equal(t, "what the page says then", got.Settings, map[string]string{"public_url": "http://10.20.0.5:8080", "trusted_proxies": "", "log_level": "info"})
	wrong := apptest.Read[response.ErrorBody](admin.Patch(at, body{"log_level": "loud"}).Is(422))
	check.Contains(t, wrong.Fields["log_level"], "debug, info, warn")
	admin.Patch(at, body{"port": "80"}).Is(400)
	admin.Patch(at, "nonsense").Is(400)
}

func TestItSaysWhereTheFilesAreAndHowFullThatDiskIs(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	server := apptest.Start(t, func(c *config.Config) { c.DataDir, c.ImageDir = data, "/mnt/images" })
	check.OK(t, os.Mkdir(filepath.Join(data, "media", "debian-13-x86_64"), 0o750))
	check.OK(t, server.DB.Create(&models.Media{Slug: "debian-13-x86_64", Files: 2, Bytes: 84_000_000, State: models.MediaReady, StartedAt: time.Now()}).Error)
	got := apptest.Read[general](server.As(models.RoleAdmin).Get(at).Is(200))
	check.Equal(t, "where they are", []string{got.Server.Files, got.Server.Images}, []string{data, "/mnt/images"})
	check.Equal(t, "what the systems take", got.Disk.Media, int64(84_000_000))
	check.True(t, "there is a disk around them", got.Disk.All > got.Disk.Free && got.Disk.Free > 0)
}

func TestAProxyThatNobodyTrustsIsNamed(t *testing.T) {
	t.Parallel()
	admin := apptest.Start(t).As(models.RoleAdmin).From("10.20.0.2:40000").With("X-Forwarded-For", "203.0.113.9, 10.20.0.90")
	got := apptest.Read[general](admin.Get(at).Is(200))
	check.Equal(t, "who it is, and for whom", []string{got.Proxy.Address, got.Proxy.For}, []string{"10.20.0.2", "10.20.0.90"})
	got = apptest.Read[general](admin.Patch(at, body{"trusted_proxies": "10.20.0.2"}).Is(200))
	got = apptest.Read[general](admin.Get(at).Is(200))
	check.True(t, "one that is trusted is nothing to say", got.Proxy == nil)
	got = apptest.Read[general](admin.With("X-Forwarded-For", "nobody").From("10.20.0.3:40000").Get(at).Is(200))
	check.True(t, "nor is one that makes no sense", got.Proxy == nil)
}

func TestTheMetricsTokenIsMadeAndDropped(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	admin := server.As(models.RoleAdmin)
	server.Client().Get("/metrics").Is(200)
	made := apptest.Read[struct{ Token string }](admin.Survive("POST", "/api/v1/settings/metrics-token", nil).Is(201))
	server.Client().Get("/metrics").Is(401)
	server.Client().With("Authorization", "Bearer "+made.Token).Get("/metrics").Is(200)
	got := apptest.Read[general](admin.Get(at).Is(200))
	check.True(t, "the page says so", got.Metrics.Token && got.Metrics.MadeAt != nil)
	admin.Survive("DELETE", "/api/v1/settings/metrics-token", nil).Is(204)
	server.Client().Get("/metrics").Is(200)
}
