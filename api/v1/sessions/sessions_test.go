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

package sessions_test

import (
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

type session struct {
	ID      uint64 `json:"id"`
	Browser string `json:"browser"`
	Address string `json:"address"`
	Current bool   `json:"current"`
}

func TestSomebodySeesWhereTheyAreSignedIn(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	alice := server.Somebody(models.RoleViewer)
	here, there, elsewhere := server.SignedIn(alice), server.SignedIn(alice), server.SignedIn(alice)
	server.As(models.RoleViewer) // Somebody else, who is none of hers.

	list := func() []session {
		return apptest.Read[response.List[session]](here.Survive("GET", "/api/v1/sessions", nil).Is(200)).Items
	}
	all := list()
	check.Equal(t, "how many there are", len(all), 3)
	current := 0
	for _, s := range all {
		if s.Current {
			current++
		}
	}
	check.Equal(t, "how many of them are this one", current, 1)

	mine := apptest.Read[response.List[session]](there.Get("/api/v1/sessions").Is(200)).Items
	for _, s := range mine {
		if s.Current {
			here.Survive("DELETE", fmt.Sprint("/api/v1/sessions/", s.ID), nil).Is(204)
		}
	}
	there.Get("/api/v1/auth/me").Is(401)
	here.Delete("/api/v1/sessions/nonsense").Is(400)
	here.Delete("/api/v1/sessions/4040404").Is(404)

	here.Survive("DELETE", "/api/v1/sessions", nil).Is(204)
	elsewhere.Get("/api/v1/auth/me").Is(401)
	check.Equal(t, "how many are left", len(list()), 1)
}
