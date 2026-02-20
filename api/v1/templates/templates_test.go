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

package templates_test

import (
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func TestTheAnswerFilesThereAre(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	viewer := server.As(models.RoleViewer)
	check.Equal(t, "at first", string(viewer.Get("/api/v1/templates").Is(200).Body), `{"items":[]}`)

	row := seed.Template(t, server.DB, "ubuntu-autoinstall", func(f *models.Template) {
		f.Format, f.Comment = models.FormatCloudInit, "Ubuntu, by Subiquity"
	})
	got := apptest.Read[response.List[map[string]any]](viewer.Survive("GET", "/api/v1/templates", nil).Is(200))
	check.Equal(t, "then", got.Items, []map[string]any{{
		"id": float64(row.ID), "name": "ubuntu-autoinstall", "comment": "Ubuntu, by Subiquity", "format": "cloud-init",
		"updated_at": row.UpdatedAt.Format(time.RFC3339Nano),
	}})
}
