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

package app_test

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestThePagesComeOverHTTPSAndMachinesGoOnWithout(t *testing.T) {
	t.Parallel()
	server := apptest.StartWith(t, map[string]string{"tftp_enabled": "false"}, func(c *config.Config) { c.Ports.HTTPS = "127.0.0.1:0" })
	check.OK(t, os.WriteFile(filepath.Join(server.Data, "media", "linux"), []byte("a kernel"), 0o600))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.App.Run(ctx) }()
	t.Cleanup(func() { stop(); check.OK(t, <-done) })

	type state struct {
		Status string
		Port   int
	}
	admin := server.Client().Do("POST", "/api/v1/auth/setup", signsIn).Browser()
	is := apptest.Read[state](admin.Patch("/api/v1/settings/https", map[string]string{"https_enabled": "true"}).Is(http.StatusOK))
	for began := time.Now(); is.Status != "listening"; time.Sleep(time.Millisecond) { // The server may only be starting.
		check.True(t, "it runs", time.Since(began) < 10*time.Second)
		is = apptest.Read[state](admin.Get("/api/v1/settings/https").Is(http.StatusOK))
	}

	browser := &http.Client{Transport: &http.Transport{
		ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // Nobody vouches for a certificate that was only made now.
	}}
	at := "https://127.0.0.1:" + strconv.Itoa(is.Port)
	type answer struct {
		status      int
		proto, body string
		cookies     []*http.Cookie
	}
	ask := func(method, path, body string, cookies ...*http.Cookie) answer {
		t.Helper()
		request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), method, at+path, strings.NewReader(body)))
		request.Header.Set("Origin", at)
		for _, one := range cookies {
			request.AddCookie(one)
		}
		is, err := browser.Do(request)
		check.OK(t, err)
		defer func() { _ = is.Body.Close() }()
		return answer{status: is.StatusCode, proto: is.Proto, body: string(check.Must[[]byte](t)(io.ReadAll(is.Body))), cookies: is.Cookies()}
	}
	page := ask("GET", "/machines", "")
	check.Contains(t, page.body, "<title>Netboot</title>")
	check.Equal(t, "how it comes", page.proto, "HTTP/2.0")
	check.Equal(t, "what a machine could fetch there too", ask("GET", "/media/linux", "").body, "a kernel")

	// Over HTTPS the session has a name that nothing from plain HTTP can take the place of.
	signed := ask("POST", "/api/v1/auth/sign-in", signsIn)
	check.Equal(t, "how it was signed in", signed.status, http.StatusOK)
	session := signed.cookies[0]
	check.Equal(t, "what the browser keeps", []any{session.Name, session.Secure, session.Path, session.Domain}, []any{"__Host-netboot_session", true, "/", ""})
	redirect := func(cookies ...*http.Cookie) int {
		return ask("PATCH", "/api/v1/settings/https", `{"https_redirect": "true"}`, cookies...).status
	}
	check.Equal(t, "nobody is let in without one", redirect(), http.StatusUnauthorized)
	check.Equal(t, "somebody is with theirs", redirect(session), http.StatusOK)

	plain := server.Client().With("Host", "netboot.example.net:8080")
	for path, to := range map[string]string{
		"/": "/", "/machines?state=failed": "/machines?state=failed", "/media": "/media", "/index.html": "/index.html", "//elsewhere.example.net/x": "//elsewhere.example.net/x",
	} {
		sent := plain.Get(path).Is(http.StatusTemporaryRedirect)
		check.Equal(t, "where a browser is sent from "+path, sent.Header.Get("Location"), "https://example.com:"+strconv.Itoa(is.Port)+to)
		check.Equal(t, "whether it keeps that", sent.Header.Get("Cache-Control"), "no-store")
	}
	for _, path := range []string{"/health", "/media/linux", "/boot.ipxe?mac=52:54:00:4a:10:0b", "/api/v1/auth"} {
		plain.Get(path).Is(http.StatusOK)
	}
	plain.Get("/assets/gone.js").Is(http.StatusNotFound)
	plain.Get("/api/v1/nothing").Is(http.StatusNotFound)

	// Whoever signs out there is signed out here as well.
	var gone []string
	for _, one := range ask("POST", "/api/v1/auth/sign-out", "", session).cookies {
		if one.MaxAge < 0 {
			gone = append(gone, one.Name)
		}
	}
	check.Equal(t, "what the browser forgets", gone, []string{"__Host-netboot_session", "netboot_session"})
}
