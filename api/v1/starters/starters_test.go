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

package starters_test

import (
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type body = map[string]any

type starter struct {
	Name, Comment, Format, System, State string

	ID *uint64
}

type starters struct{ Templates, Snippets []starter }

func TestAnOperatorPutsAStarterFileBack(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator, viewer := server.As(models.RoleOperator), server.As(models.RoleViewer)

	// This server has just been put together, and has brought in nothing yet.
	all := apptest.Read[starters](viewer.Survive("GET", "/api/v1/starters", nil).Is(200))
	check.Equal(t, "how many there are", []int{len(all.Templates), len(all.Snippets)}, []int{7, 10})
	check.Equal(t, "one of them", all.Templates[2], starter{
		Name: "rhel-kickstart", Comment: all.Templates[2].Comment, Format: "kickstart", System: "rhel", State: "gone",
	})
	check.True(t, "it says what it is", all.Templates[2].Comment != "")

	own := seed.Template(t, server.DB, "Debian-Preseed")
	all = apptest.Read[starters](operator.Survive("POST", "/api/v1/starters", body{"names": []string{"rhel-kickstart"}}).Is(200))
	check.Equal(t, "what it is then", all.Templates[2].State, "here")
	check.True(t, "it has a page", all.Templates[2].ID != nil && *all.Templates[2].ID != own.ID)
	check.Equal(t, "what somebody's own keeps out", []any{all.Templates[0].State, *all.Templates[0].ID}, []any{"kept_out", own.ID})
	here := 0
	for _, one := range all.Snippets {
		if one.State == "here" {
			here++
		}
	}
	check.True(t, "some snippets came with it, and not all", here > 2 && here < 9)

	refused := apptest.Read[response.ErrorBody](operator.Post("/api/v1/starters", body{"names": []string{"debian-preseed"}}).Is(409))
	check.Contains(t, refused.Error, "There is a template of your own called Debian-Preseed.")
	operator.Post("/api/v1/starters", body{"names": []string{"nonsense"}}).Is(404)
	operator.Post("/api/v1/starters", body{}).Is(422)
	operator.Post("/api/v1/starters", body{"name": "rhel-kickstart"}).Is(400)
}

func TestWhatAStarterFileSaysCanBeRead(t *testing.T) {
	t.Parallel()
	viewer := apptest.Start(t).As(models.RoleViewer)
	text := apptest.Read[body](viewer.Get("/api/v1/starters/rhel-kickstart").Is(200))["body"].(string)
	check.Contains(t, text, "%packages")
	check.Contains(t, apptest.Read[body](viewer.Get("/api/v1/starters/find-disk").Is(200))["body"].(string), "DISK")
	viewer.Get("/api/v1/starters/nonsense").Is(404)
}
