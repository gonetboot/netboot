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

package https_test

import (
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/certs"
	"github.com/gonetboot/netboot/testsupport/check"
)

const at = "/api/v1/settings/https"

type body = map[string]string

type https struct {
	Settings    map[string]string
	Certificate *struct {
		Names       []string
		Issuer      string
		From, Until time.Time
		SHA256      string
	}
	Status string
	Port   int
	Why    string
}

func TestAnAdminHasThePagesComeOverHTTPS(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	admin := server.As(models.RoleAdmin)
	got := apptest.Read[https](admin.Survive("GET", at, nil).Is(200))
	want := body{"https_enabled": "false", "https_addr": "", "https_redirect": "false"}
	check.Equal(t, "how it is at first", got, https{Settings: want, Status: "off"})

	got = apptest.Read[https](admin.Survive("PATCH", at, body{"https_enabled": "true", "https_addr": "8443"}).Is(200))
	want["https_enabled"], want["https_addr"] = "true", ":8443"
	check.Equal(t, "what the settings say", got.Settings, want)
	check.Equal(t, "whom the certificate is for that was made", got.Certificate.Names[0], "example.com") // which the test asks for
	check.Equal(t, "who else vouches for it", got.Certificate.Issuer, "")
	check.True(t, "until when it is good", time.Until(got.Certificate.Until) > 0 && got.Certificate.From.Before(time.Now()))

	authority, key := certs.New(t, "Example Issuing CA"), certs.Key(t)
	private := certs.Private(t, key)
	answer := admin.Patch(at, body{"https_certificate": authority.For(t, key, "netboot.example.net"), "https_private_key": private}).Is(200)
	got = apptest.Read[https](answer)
	check.Equal(t, "whom it is for once one was brought", got.Certificate.Names, []string{"netboot.example.net"})
	check.Equal(t, "who vouches for that", got.Certificate.Issuer, "Example Issuing CA")
	for _, text := range []string{string(answer.Body), string(admin.Get(at).Is(200).Body), server.Said()} {
		check.Lacks(t, text, "PRIVATE KEY")
		check.Lacks(t, text, private[40:80])
	}
}

func TestWhatIsWrongWithItIsToldAtItsField(t *testing.T) {
	t.Parallel()
	admin := apptest.Start(t).As(models.RoleAdmin)
	wrong := apptest.Read[response.ErrorBody](admin.Patch(at, body{"https_certificate": "what is this", "https_private_key": "and this"}).Is(422))
	check.Contains(t, wrong.Fields["https_certificate"], "There is no certificate in this.")
	check.Contains(t, wrong.Fields["https_private_key"], "There is no private key in this.")
	wrong = apptest.Read[response.ErrorBody](admin.Patch(at, body{"https_enabled": "true", "https_redirect": "true"}).Is(422))
	check.Contains(t, wrong.Fields["https_redirect"], "Open this page over HTTPS first")
	admin.Patch(at, body{"tftp_enabled": "true"}).Is(400)
	admin.Patch(at, "no JSON").Is(400)
}
