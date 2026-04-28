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

package ways_test

import (
	"maps"
	"net/url"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
)

type person = accounts.Outsider

var wanted = ways.Back{Next: "/machines", Remember: true}

// goThere is a browser that is sent to the issuer, signs in there and comes back.
func goThere(h *here, at *oidcissuer.Issuer) (person, ways.Back, error) {
	h.t.Helper()
	address, keeps, err := h.BeginOIDC(h.t.Context(), wanted)
	if err != nil {
		return person{}, ways.Back{}, err
	}
	return h.FinishOIDC(h.t.Context(), keeps, home, at.Visit(h.t, address))
}

func TestSomebodySignsInAtTheirIssuer(t *testing.T) {
	h := start(t)
	at := issuer(t)
	h.save(models.SourceOIDC, issuerAt(at.URL))
	who, back, err := goThere(h, at)
	check.OK(t, err)
	check.Equal(t, "who they are", who, person{
		Source: models.SourceOIDC, Provider: at.URL, Subject: "7", Username: "farah", FullName: "Farah Nasser", Email: "farah@example.net", Role: models.RoleOperator,
	})
	check.Equal(t, "what they wanted", back, wanted)

	h.save(models.SourceOIDC, texts{"oidc_group_roles": "somebody else=admin"})
	who, _, err = goThere(h, at)
	check.OK(t, err)
	check.Equal(t, "what they are once their groups count for nothing", who.Role, models.Role(0))
	check.Contains(t, h.said(), "somebody is in no group that has a role here")
	check.Contains(t, h.said(), "netboot-operators")
}

// An attacker sends somebody the address that they themself came back with. Whoever goes there
// would be in the attacker's account, and tell it their secrets.
func TestASignInBelongsToTheBrowserThatBeganIt(t *testing.T) {
	h := start(t)
	at := issuer(t)
	h.save(models.SourceOIDC, issuerAt(at.URL))
	begin := func() (address, keeps string) {
		address, keeps, err := h.BeginOIDC(t.Context(), wanted)
		check.OK(t, err)
		return address, keeps
	}
	there, mine := begin()
	theirs, others := begin()
	answer, their := at.Visit(t, there), at.Visit(t, theirs)
	mixed := maps.Clone(answer)
	mixed["code"] = their["code"]

	for name, one := range map[string]struct {
		keeps  string
		answer url.Values
	}{
		"nothing to show":              {"", answer},
		"what another browser has":     {others, answer},
		"something of its own":         {"bm90aGluZw", answer},
		"a part of it":                 {mine[:len(mine)-4], answer},
		"another letter in it":         {mine[:9] + strings.Repeat("A", 4) + mine[13:], answer},
		"no state":                     {mine, url.Values{"code": answer["code"]}},
		"nothing at all":               {mine, url.Values{}},
		"another state":                {mine, their},
		"a refusal of another sign-in": {mine, url.Values{"state": their["state"], "error": {"access_denied"}}},
	} {
		who, _, err := h.FinishOIDC(t.Context(), one.keeps, home, one.answer)
		check.True(t, name+" is refused", apierr.CodeOf(err) == apierr.CodeBadRequest && who == person{})
		check.Equal(t, name, apierr.Message(err), apierr.Message(signin.NotOpen()))
	}
	check.Equal(t, "what the issuer was asked for all that", at.Asked(), []string{"GET /.well-known/openid-configuration", "GET /authorize", "GET /authorize"})

	// None of that has ended the sign-in of the browser that it belongs to.
	who, _, err := h.FinishOIDC(t.Context(), mine, home, answer)
	check.OK(t, err)
	check.Equal(t, "who it is", who.Username, "farah")
	_, back, err := h.FinishOIDC(t.Context(), mine, home, answer)
	check.Code(t, err, apierr.CodeBadRequest)
	check.Equal(t, "where to start again from", back, wanted)

	// The code of another sign-in, slipped into this one.
	there, mine = begin()
	mixed["state"] = at.Visit(t, there)["state"]
	check.Code(t, third(h.FinishOIDC(t.Context(), mine, home, mixed)), apierr.CodeUnauthorized)
	check.Code(t, third(h.FinishOIDC(t.Context(), mine, home, at.Visit(t, there))), apierr.CodeBadRequest) // It was for one use.
}

// Whoever has a say at one issuer must not finish a sign-in with that which was begun at another.
func TestASignInEndsWithTheIssuerThatItWasBegunAt(t *testing.T) {
	h := start(t)
	at, other := issuer(t), issuer(t)
	h.save(models.SourceOIDC, issuerAt(at.URL))
	address, keeps, err := h.BeginOIDC(t.Context(), wanted)
	check.OK(t, err)
	answer := at.Visit(t, address)
	h.save(models.SourceOIDC, issuerAt(other.URL))
	check.Code(t, third(h.FinishOIDC(t.Context(), keeps, home, answer)), apierr.CodeBadRequest)
	check.Equal(t, "what the other one was asked", len(other.Asked()), 0)

	h.save(models.SourceOIDC, issuerAt(at.URL))
	address, keeps, err = h.BeginOIDC(t.Context(), wanted)
	check.OK(t, err)
	answer = at.Visit(t, address)
	h.save(models.SourceOIDC, texts{"oidc_enabled": "false"})
	check.Code(t, third(h.FinishOIDC(t.Context(), keeps, home, answer)), apierr.CodeUnavailable)
}

func TestAnIssuerThatDoesNotSignSomebodyInIsHeard(t *testing.T) {
	h := start(t)
	at := issuer(t)
	h.save(models.SourceOIDC, issuerAt(at.URL))
	address, keeps, err := h.BeginOIDC(t.Context(), wanted)
	check.OK(t, err)
	state := at.Visit(t, address)["state"]
	_, back, err := h.FinishOIDC(t.Context(), keeps, home, url.Values{"state": state, "error": {"access_denied"}})
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Contains(t, apierr.Message(err), "did not sign you in.")
	check.Equal(t, "where they wanted to go", back, wanted)

	h.save(models.SourceOIDC, issuerAt("http://127.0.0.1:1"))
	check.Code(t, third(h.BeginOIDC(t.Context(), wanted)), apierr.CodeUnavailable)
	check.True(t, "it is looked into", h.Way(models.SourceOIDC).Asking)
}

// Two servers of one database can be behind one address, and a browser comes back to either.
func TestAnotherServerWithTheSameKeyFinishesASignIn(t *testing.T) {
	h := start(t)
	at := issuer(t)
	h.save(models.SourceOIDC, issuerAt(at.URL))
	other := h.again("", nil)
	address, keeps, err := h.BeginOIDC(t.Context(), wanted)
	check.OK(t, err)
	who, _, err := other.FinishOIDC(t.Context(), keeps, home, at.Visit(t, address))
	check.OK(t, err)
	check.Equal(t, "who it is", who.Username, "farah")
}
