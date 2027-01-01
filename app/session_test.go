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
	"net/http"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/testsupport/check"
)

const signsIn = `{"username": "dana", "password": "correct horse battery"}`

// A provider can still send people back to plain HTTP once they have signed in. Whoever comes from
// there to a page over HTTPS is still signed in.
func TestASessionFromPlainHTTPCountsOverHTTPS(t *testing.T) {
	t.Parallel()
	server := apptest.StartWith(t, map[string]string{"trusted_proxies": "192.0.2.10"})
	cookie := server.Client().Do("POST", "/api/v1/auth/setup", signsIn).Cookie()
	check.Equal(t, "what it is called", []any{cookie.Name, cookie.Secure}, []any{"netboot_session", false})
	encrypted := server.Client().With("X-Forwarded-Proto", "https").With("X-Forwarded-For", "192.0.2.77")
	encrypted.With("Cookie", "netboot_session="+cookie.Value).Get("/api/v1/status").Is(http.StatusOK)
	encrypted.With("Cookie", "__Host-netboot_session="+cookie.Value).Get("/api/v1/status").Is(http.StatusOK)
	server.Client().With("Cookie", "__Host-netboot_session="+cookie.Value).Get("/api/v1/status").Is(http.StatusUnauthorized)
}
