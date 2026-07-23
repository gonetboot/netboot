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

package users_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

type body = map[string]any

type user struct {
	ID          uint64     `json:"id"`
	Username    string     `json:"username"`
	FullName    string     `json:"full_name"`
	Role        string     `json:"role"`
	Disabled    bool       `json:"disabled"`
	LockedUntil *time.Time `json:"locked_until"`
	LockedFrom  string     `json:"locked_from"`
}

func TestAnAdminSaysWhoCanSignIn(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	admin := server.As(models.RoleAdmin)

	made := apptest.Read[user](admin.Survive("POST", "/api/v1/users", body{
		"username": "frank", "full_name": "Frank Moss", "email": "frank@example.net", "role": "viewer", "password": "maple harbor lantern",
	}).Is(201))
	at := fmt.Sprint("/api/v1/users/", made.ID)
	taken := apptest.Read[response.ErrorBody](admin.Post("/api/v1/users", body{
		"username": "frank", "role": "viewer", "password": "maple harbor lantern",
	}).Is(422))
	check.Contains(t, taken.Fields["username"], "Somebody else")

	page := apptest.Read[response.Page[user]](admin.Survive("GET", "/api/v1/users?limit=1&offset=1", nil).Is(200))
	check.Equal(t, "how many there are", page.Total, int64(2))
	check.Equal(t, "the second of them", page.Items[0].Username, "frank")

	changed := apptest.Read[user](admin.Survive("PATCH", at, body{"role": "operator", "full_name": "Frank M. Moss"}).Is(200))
	check.Equal(t, "what he may do now", []string{changed.Role, changed.FullName}, []string{"operator", "Frank M. Moss"})
	admin.Patch(at, body{"username": "francis"}).Is(400) // There is no such thing to change.
	check.True(t, "he is kept out", apptest.Read[user](admin.Survive("PATCH", at, body{"disabled": true}).Is(200)).Disabled)
	check.True(t, "and let in again", !apptest.Read[user](admin.Patch(at, body{"disabled": false}).Is(200)).Disabled)

	guess := body{"username": "frank", "password": "a guess at it"}
	for range 10 {
		server.Client().Post("/api/v1/auth/sign-in", guess).Is(401)
	}
	locked := apptest.Read[user](admin.Get(at).Is(200))
	check.True(t, "until when he is locked out", locked.LockedUntil != nil && time.Until(*locked.LockedUntil) > 14*time.Minute)
	check.Equal(t, "from where", locked.LockedFrom, "")
	admin.Survive("POST", at+"/password", body{"password": "a new one for frank"}).Is(204)
	check.True(t, "a new password opens it", apptest.Read[user](admin.Get(at).Is(200)).LockedUntil == nil)

	admin.Survive("DELETE", at, nil).Is(204)
	for _, answer := range []*apptest.Answer{
		admin.Get(at), admin.Delete(at), admin.Patch(at, body{"role": "viewer"}), admin.Post(at+"/password", body{"password": "a new one for frank"}),
	} {
		answer.Is(404)
	}
}

// An account can be locked for some of the places that it is used from, and for all others.
func TestItIsSaidFromWhereSomebodyIsLockedOut(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	admin, frank := server.As(models.RoleAdmin), server.Somebody(models.RoleViewer)
	at := fmt.Sprint("/api/v1/users/", frank.ID)
	in := func(minutes int) *time.Time { return new(db.Now().Add(time.Duration(minutes) * time.Minute)) }
	places := []models.Place{
		{UserID: frank.ID, Address: "10.20.0.7", LastUsedAt: db.Now(), LockedUntil: in(5)},
		{UserID: frank.ID, Address: "10.20.0.8", LastUsedAt: db.Now(), LockedUntil: in(10)},
		{UserID: frank.ID, Address: "10.20.0.9", LastUsedAt: db.Now(), LockedUntil: in(-20)},
	}
	check.OK(t, server.DB.Create(&places).Error)
	for _, c := range []struct {
		account *time.Time
		until   *time.Time
		from    string
	}{{nil, in(10), "10.20.0.8"}, {in(7), in(10), "10.20.0.8"}, {in(12), in(12), ""}} {
		check.OK(t, server.DB.Model(frank).Update("locked_until", c.account).Error)
		for _, is := range []user{
			apptest.Read[user](admin.Survive("GET", at, nil).Is(200)),
			apptest.Read[response.Page[user]](admin.Survive("GET", "/api/v1/users?limit=1&offset=1", nil).Is(200)).Items[0],
			apptest.Read[user](admin.Survive("PATCH", at, body{"full_name": "Frank Moss"}).Is(200)),
		} {
			check.True(t, "until when", is.LockedUntil != nil && is.LockedUntil.Sub(*c.until).Abs() < time.Minute)
			check.Equal(t, "from where", is.LockedFrom, c.from)
		}
	}
}

func TestWhatIsNotAnAccountIsRefused(t *testing.T) {
	t.Parallel()
	admin := apptest.Start(t).As(models.RoleAdmin)
	for _, answer := range []*apptest.Answer{
		admin.Get("/api/v1/users/x"), admin.Delete("/api/v1/users/0"), admin.Patch("/api/v1/users/x", body{}),
		admin.Post("/api/v1/users/x/password", body{}), admin.Post("/api/v1/users", "nonsense"),
		admin.Patch("/api/v1/users/1", "nonsense"), admin.Post("/api/v1/users/1/password", "nonsense"),
	} {
		answer.Is(400)
	}
}
