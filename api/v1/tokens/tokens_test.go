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

package tokens_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

type body = map[string]any

type token struct {
	ID        uint64  `json:"id"`
	Name      string  `json:"name"`
	Prefix    string  `json:"prefix"`
	Role      string  `json:"role"`
	RevokedAt *string `json:"revoked_at"`
	Token     string  `json:"token"`
}

func TestATokenFromMakingItToRevokingIt(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	alice := server.As(models.RoleAdmin)
	check.Equal(t, "none at first", string(alice.Get("/api/v1/tokens").Is(200).Body), `{"items":[]}`)

	wrong := apptest.Read[response.ErrorBody](alice.Post("/api/v1/tokens", body{"role": "king"}).Is(422))
	check.Contains(t, wrong.Fields["name"], "what will use it")
	check.Contains(t, wrong.Fields["role"], "viewer, operator or admin")
	number := apptest.Read[response.ErrorBody](alice.Post("/api/v1/tokens", body{"name": "x", "role": 30}).Is(422))
	check.Equal(t, "a role is a word", number.Fields["role"], "This has to be text.")

	made := apptest.Read[token](alice.Survive("POST", "/api/v1/tokens", body{"name": "Rack labels", "role": "viewer"}).Is(201))
	check.True(t, "it begins as it is shown", strings.HasPrefix(made.Token, made.Prefix))
	script := server.Client().With("Authorization", "Bearer "+made.Token)
	script.Get("/api/v1/auth/me").Is(200)
	script.Survive("GET", "/api/v1/auth/me", nil).Is(200)

	listed := alice.Survive("GET", "/api/v1/tokens", nil).Is(200)
	check.Lacks(t, string(listed.Body), made.Token)
	alice.Delete("/api/v1/tokens/x").Is(400)
	server.As(models.RoleAdmin).Delete(at(made)).Is(404) // Somebody else's.
	alice.Survive("DELETE", at(made), nil).Is(204)
	script.Get("/api/v1/auth/me").Is(401)

	rows := apptest.Read[response.List[token]](alice.Get("/api/v1/tokens").Is(200)).Items
	check.Equal(t, "how many are on the list", len(rows), 1)
	check.True(t, "and it says when", rows[0].RevokedAt != nil)
}

func at(t token) string { return fmt.Sprint("/api/v1/tokens/", t.ID) }
