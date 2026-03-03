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

package oidc_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
)

func hostOf(t testing.TB, address string) string {
	t.Helper()
	return check.Must[*url.URL](t)(url.Parse(address)).Host
}

func TestATrialSaysWhereItEndedAndWhy(t *testing.T) {
	t.Parallel()
	const document = "/.well-known/openid-configuration"
	says := func(name string, value any) func(*oidcissuer.Config) {
		return func(c *oidcissuer.Config) { c.Says = func(all map[string]any) { all[name] = value } }
	}
	for what, one := range map[string]struct {
		change func(*oidcissuer.Config)
		want   signin.State // of the second step
		detail string       // in which HERE is the issuer
	}{
		"all is well":            {func(*oidcissuer.Config) {}, signin.Passed, "HERE/authorize"},
		"it is something else":   {func(c *oidcissuer.Config) { c.Instead = answers(document, 404, "") }, signin.Failed, "404 Not Found at HERE" + document},
		"it answers with a page": {func(c *oidcissuer.Config) { c.Instead = answers(document, 200, "<html>") }, signin.Failed, "what it says of itself is not to be read: invalid character '<' looking for beginning of value"},
		"it is another issuer":   {says("issuer", "https://id.example.com"), signin.Failed, `it says that it is "https://id.example.com", and not "HERE"`},
		"it names no keys":       {says("jwks_uri", ""), signin.Failed, `it names "", which is not an address`},
		"its UserInfo is no URL": {says("userinfo_endpoint", "/userinfo"), signin.Failed, `it names "/userinfo", which is not an address`},
		"it signs with a secret": {says("id_token_signing_alg_values_supported", []string{"HS256", "none"}), signin.Failed, "it signs with nothing but HS256, none, which takes a key that is not only its own"},
	} {
		config := company()
		one.change(&config)
		issuer, asks := serve(t, config)
		title := map[signin.State]string{signin.Passed: "It knows how people sign in", signin.Failed: "It does not say how people sign in"}
		check.Equal(t, what, asks.Try(t.Context()), signin.Trial{
			{Name: "reach", State: signin.Passed, Title: "Reached " + hostOf(t, issuer.URL)},
			{Name: "discover", State: one.want, Title: title[one.want], Detail: strings.ReplaceAll(one.detail, "HERE", issuer.URL)},
		})
	}
}

func TestATrialSaysThatNobodyIsThere(t *testing.T) {
	t.Parallel()
	config := company()
	config.Encrypted = true
	issuer, asks := serve(t, config)
	trial := asks.Try(t.Context())
	check.Contains(t, trial[0].Detail, "x509: ")
	trial[0].Detail = "" // It is worded differently on each system.
	check.Equal(t, "its certificate is not trusted", trial, signin.Trial{
		{Name: "reach", State: signin.Failed, Title: hostOf(t, issuer.URL) + " shows a certificate that is not trusted"},
		{Name: "discover", State: signin.NotReached, Title: "How people sign in"},
	})

	s := settings(issuer)
	s.Issuer = "http://127.0.0.1:1"
	check.Equal(t, "it is not there", open(t, s).Try(t.Context()), signin.Trial{
		{Name: "reach", State: signin.Failed, Title: "127.0.0.1:1 does not answer", Detail: "dial tcp 127.0.0.1:1: connect: connection refused"},
		{Name: "discover", State: signin.NotReached, Title: "How people sign in"},
	})
}

func TestAnIssuerHasToShowWhoItIsAndSendNobodyWhereNothingIsEncrypted(t *testing.T) {
	t.Parallel()
	config := company()
	config.Encrypted = true
	issuer := oidcissuer.Start(t, config)
	s := settings(issuer)
	s.Authority = issuer.Authority()
	check.Must[signin.Person](t)(signIn(t, issuer, open(t, s)))
	s.Authority, s.Unchecked = "", true
	check.Must[signin.Person](t)(signIn(t, issuer, open(t, s)))

	for _, name := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri", "userinfo_endpoint"} {
		config.Says = func(all map[string]any) { all[name] = "http://id.example.net/plain" }
		issuer := oidcissuer.Start(t, config)
		s := settings(issuer)
		s.Authority = issuer.Authority()
		check.Equal(t, name, open(t, s).Try(t.Context())[1].Detail, "it names http://id.example.net/plain, which is not encrypted")
	}
}
