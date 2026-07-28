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

package auth_test

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

const password = "correct horse battery"

type body = map[string]any

type me struct {
	Username           string `json:"username"`
	Role               string `json:"role"`
	Source             string `json:"source"`
	InPerson           bool   `json:"in_person"`
	MustChangePassword bool   `json:"must_change_password"`
}

func TestTheFirstMinuteOfAServer(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	browser := server.Client()
	check.Equal(t, "it is to be set up", string(browser.Survive("GET", "/api/v1/auth", nil).Is(200).Body), `{"setup":{"needed":true,"open":true},"ways":[],"refused":null,"me":null}`)

	wrong := apptest.Read[response.ErrorBody](browser.Post("/api/v1/auth/setup", body{"username": "alice", "password": "short"}).Is(422))
	check.Contains(t, wrong.Fields["password"], "It has 5 characters")
	made := browser.Survive("POST", "/api/v1/auth/setup", body{"username": "alice", "password": password}).Is(201)
	check.Equal(t, "who they are", apptest.Read[me](made), me{Username: "alice", Role: "admin", Source: "local", InPerson: true})

	alice := made.Browser()
	check.Equal(t, "and they are in", apptest.Read[me](alice.Get("/api/v1/auth/me").Is(200)).Username, "alice")
	check.Equal(t, "it is set up", string(browser.Get("/api/v1/auth").Is(200).Body), `{"setup":{"needed":false,"open":false},"ways":[],"refused":null,"me":null}`)
	check.Equal(t, "and knows her", apptest.Read[struct{ Me me }](alice.Survive("GET", "/api/v1/auth", nil).Is(200)).Me.Username, "alice")
	browser.Post("/api/v1/auth/setup", body{"username": "mallory", "password": password}).Is(404)

	gone := alice.Survive("POST", "/api/v1/auth/sign-out", nil).Is(204)
	check.Equal(t, "the browser forgets it", gone.Cookie().MaxAge, -1)
	for address, status := range map[string]int{"/api/v1/auth/me": 401, "/api/v1/auth": 200} {
		expired := alice.Get(address).Is(status)
		check.Equal(t, "and one it still had is taken back", expired.Cookie().MaxAge, -1)
	}
}

func TestSigningIn(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t, func(c *config.Config) {
		c.Settings = map[string]string{"TRUSTED_PROXIES": "10.0.0.1"}
	})
	admin := server.As(models.RoleAdmin)
	admin.Post("/api/v1/users", body{"username": "frank", "role": "operator", "password": password}).Is(201)

	browser := server.Client().With("User-Agent", "Firefox on a Mac")
	signed := browser.Survive("POST", "/api/v1/auth/sign-in", body{"username": "Frank", "password": password}).Is(200)
	check.Equal(t, "who he is", apptest.Read[me](signed), me{Username: "frank", Role: "operator", Source: "local", InPerson: true, MustChangePassword: true})
	cookie := signed.Cookie()
	check.True(t, "the page cannot read it", cookie.HttpOnly)
	check.Equal(t, "other sites are not sent it", cookie.SameSite, http.SameSiteStrictMode)
	check.True(t, "it comes back over plain HTTP", !cookie.Secure)
	check.Equal(t, "the browser forgets it when it closes", cookie.MaxAge, 0)
	check.Lacks(t, string(signed.Body), cookie.Value)

	stays := browser.Post("/api/v1/auth/sign-in", body{"username": "frank", "password": password, "remember": true}).Is(200)
	check.Equal(t, "or keeps it for 30 days", stays.Cookie().MaxAge, 30*24*60*60)

	behind := browser.From("10.0.0.1:5000").With("X-Forwarded-For", "192.0.2.99").With("X-Forwarded-Proto", "https")
	check.True(t, "it is only sent over HTTPS where they came by that",
		behind.Post("/api/v1/auth/sign-in", body{"username": "frank", "password": password}).Is(200).Cookie().Secure)
	alone := browser.With("X-Forwarded-Proto", "https")
	check.True(t, "which only a proxy that is trusted can say",
		!alone.Post("/api/v1/auth/sign-in", body{"username": "frank", "password": password}).Is(200).Cookie().Secure)

	frank := signed.Browser()
	blocked := apptest.Read[response.ErrorBody](frank.Get("/api/v1/sessions").Is(403))
	check.Equal(t, "what he has to do first", string(blocked.Code), "password_change_required")
	wrong := apptest.Read[response.ErrorBody](frank.Post("/api/v1/auth/password", body{"current": "x", "password": password}).Is(422))
	check.Contains(t, wrong.Fields["current"], "not your password")
	frank.Survive("POST", "/api/v1/auth/password", body{"current": password, "password": "maple harbor lantern"}).Is(204)
	frank.Get("/api/v1/sessions").Is(200)
}

func TestTooManyTriesAreToldHowLongToWait(t *testing.T) {
	t.Parallel()
	client := apptest.Start(t).Client()
	guess := body{"username": "nobody", "password": "a guess at it"}
	for range 10 {
		client.Post("/api/v1/auth/sign-in", guess).Is(401)
	}
	refused := client.Post("/api/v1/auth/sign-in", guess).Is(429)
	seconds := check.Must[int](t)(strconv.Atoi(refused.Header.Get("Retry-After")))
	check.True(t, "in seconds, and one try comes back every 30", seconds > 0 && seconds <= 30)
}

func TestAPageOfAnotherSiteCanDoNothing(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	alice := server.As(models.RoleViewer)
	signIn := body{"username": "nobody", "password": password}

	for _, from := range [][2]string{{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"}, {"Origin", "https://example.net"}} {
		alice.With(from[0], from[1]).Delete("/api/v1/sessions").Is(403)
		server.Client().With(from[0], from[1]).Post("/api/v1/auth/sign-in", signIn).Is(403)
		// Looking changes nothing, and a script has no cookie that a page could use.
		alice.With(from[0], from[1]).Get("/api/v1/auth/me").Is(200)
		server.Script(models.RoleViewer).With(from[0], from[1]).Post("/api/v1/auth/sign-out", nil).Is(204)
	}
	alice.With("Origin", "http://example.com").Delete("/api/v1/sessions").Is(204) // Where the tests’ server is.
	alice.With("Sec-Fetch-Site", "same-origin").Delete("/api/v1/sessions").Is(204)
}

// Some proxies ask this server by another name than the browser asked them. Its pages are not
// those of another site for that.
func TestAPageIsKnownAsOursBehindAProxy(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t, func(c *config.Config) {
		c.Settings = map[string]string{"TRUSTED_PROXIES": "10.0.0.1"}
	})
	direct := server.Client().With("X-Forwarded-Host", "boot.example.net")
	proxied := direct.From("10.0.0.1:5000").With("X-Forwarded-For", "192.0.2.99")
	twice := proxied.With("X-Forwarded-Proto", "https, http")
	for _, c := range []struct {
		client *apptest.Client
		page   string
		status int
	}{
		{proxied, "http://boot.example.net", 401}, // It is asked, and knows nobody by that name.
		{proxied, "http://example.com", 403},
		{twice, "https://Boot.example.net", 401},
		{twice, "http://boot.example.net", 403},
		{direct, "http://boot.example.net", 403}, // Nobody has said that this is a proxy.
		{direct, "http://example.com", 401},
	} {
		c.client.With("Origin", c.page).Post("/api/v1/auth/sign-in", body{"username": "nobody", "password": password}).Is(c.status)
	}
	made := twice.With("Origin", "https://boot.example.net").Post("/api/v1/auth/setup", body{"username": "alice", "password": password}).Is(201)
	check.True(t, "what the browser keeps is only sent over HTTPS", made.Cookie().Secure)
}

func TestAScriptIsKnownByItsToken(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	script := server.Script(models.RoleViewer)
	who := apptest.Read[me](script.Get("/api/v1/auth/me").Is(200))
	check.Equal(t, "what it may do, of what its owner may", who.Role, "viewer")
	check.True(t, "and that it is one", !who.InPerson)
	script.Post("/api/v1/auth/sign-out", nil).Is(204)
	script.Get("/api/v1/auth/me").Is(200)

	// A token that is wrong is not made up for by a browser that is signed in.
	server.As(models.RoleAdmin).With("Authorization", "Bearer nba_wrong").Get("/api/v1/auth/me").Is(401)
}
