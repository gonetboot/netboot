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
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/oidc"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
)

const (
	redirect = "https://netboot.example.net" + oidc.CallbackPath
	secret   = "it's a secret: 100% & more"
)

// company is an issuer that knows this server, and Farah.
func company() oidcissuer.Config {
	return oidcissuer.Config{
		ClientID: "netboot", Secret: secret, Redirect: redirect,
		Claims: map[string]any{
			"sub": "248289761001", "preferred_username": "farah", "name": "Farah Nasser", "email": "farah@example.net",
			"email_verified": true, "groups": []string{"netboot-operators", "staff"},
		},
	}
}

// farah is who that is.
func farah() signin.Person {
	return signin.Person{
		Subject: "248289761001", Username: "farah", FullName: "Farah Nasser", Email: "farah@example.net",
		Groups: []string{"netboot-operators", "staff"},
	}
}

func settings(issuer *oidcissuer.Issuer) oidc.Settings {
	return oidc.Settings{Issuer: issuer.URL, ClientID: "netboot", ClientSecret: secret, Redirect: redirect, RolesByGroup: true}
}

func open(t testing.TB, s oidc.Settings) *oidc.Issuer {
	t.Helper()
	return check.Must[*oidc.Issuer](t)(oidc.New(s, testsupport.Logger()))
}

// serve is an issuer, and what asks it.
func serve(t testing.TB, config oidcissuer.Config) (*oidcissuer.Issuer, *oidc.Issuer) {
	t.Helper()
	issuer := oidcissuer.Start(t, config)
	return issuer, open(t, settings(issuer))
}

func begin(t testing.TB, asks *oidc.Issuer) (string, oidc.Pending) {
	t.Helper()
	address, pending, err := asks.Begin(t.Context())
	check.OK(t, err)
	return address, pending
}

// signIn goes all the way there and back.
func signIn(t testing.TB, issuer *oidcissuer.Issuer, asks *oidc.Issuer) (signin.Person, error) {
	t.Helper()
	address, pending := begin(t, asks)
	person, err := asks.Finish(t.Context(), pending, issuer.Visit(t, address))
	if err == nil { // It is another each time, and the same for everybody.
		check.Equal(t, "whose word it is", strings.TrimSuffix(person.Provider, "/"), issuer.URL)
		person.Provider = ""
	}
	return person, err
}

func TestSomebodySignsInAtTheirIssuer(t *testing.T) {
	t.Parallel()
	issuer, asks := serve(t, company())
	check.Equal(t, "asked before anybody signs in", issuer.Asked(), []string(nil))

	check.Equal(t, "who they are", check.Must[signin.Person](t)(signIn(t, issuer, asks)), farah())
	once := []string{"GET /.well-known/openid-configuration", "GET /authorize", "POST /token", "GET /keys"}
	check.Equal(t, "what was asked", issuer.Asked(), once)

	check.Must[signin.Person](t)(signIn(t, issuer, asks))
	check.Equal(t, "what was asked for the next", issuer.Asked()[4:], []string{"GET /authorize", "POST /token"})
}

func TestAnIssuerIsAskedTheWayItWants(t *testing.T) {
	t.Parallel()
	for what, change := range map[string]func(*oidcissuer.Config, *oidc.Settings){
		"the secret only in the body": func(c *oidcissuer.Config, _ *oidc.Settings) { c.InBody = true },
		"no secret":                   func(c *oidcissuer.Config, s *oidc.Settings) { c.Secret, s.ClientSecret = "", "" },
		"an RSA key":                  func(c *oidcissuer.Config, _ *oidc.Settings) { c.RSA = true },
		"a slash behind its name": func(c *oidcissuer.Config, _ *oidc.Settings) {
			c.Says = func(says map[string]any) { says["issuer"] = says["issuer"].(string) + "/" }
			c.Token = func(_, claims map[string]any) { claims["iss"] = claims["iss"].(string) + "/" }
		},
		"no word on how it signs": func(c *oidcissuer.Config, _ *oidc.Settings) {
			c.RSA = true
			c.Says = func(says map[string]any) { delete(says, "id_token_signing_alg_values_supported") }
		},
	} {
		config, s := company(), oidc.Settings{}
		s.ClientSecret = secret
		change(&config, &s)
		issuer := oidcissuer.Start(t, config)
		s.Issuer, s.ClientID, s.Redirect = issuer.URL, " netboot ", redirect
		if _, err := signIn(t, issuer, open(t, s)); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		tries := strings.Count(strings.Join(issuer.Asked(), " "), "POST /token")
		check.True(t, "the secret is only shown twice when it was not taken at first", tries == 1 || config.InBody && tries == 2)
	}
}

func TestEveryBrowserIsSentWithSomethingOfItsOwn(t *testing.T) {
	t.Parallel()
	_, asks := serve(t, company())
	address, pending := begin(t, asks)
	asked := check.Must[*url.URL](t)(url.Parse(address)).Query()
	challenge := asked.Get("code_challenge")
	asked.Del("code_challenge")
	check.Equal(t, "how it is sent", asked, url.Values{
		"client_id": {"netboot"}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {"openid profile email"},
		"state": {pending.State}, "nonce": {pending.Nonce}, "code_challenge_method": {"S256"},
	})
	check.Lacks(t, address, pending.Verifier)

	_, another := begin(t, asks)
	seen := map[string]bool{}
	for _, one := range []string{pending.State, pending.Nonce, pending.Verifier, challenge, another.State, another.Nonce, another.Verifier} {
		check.True(t, "nobody guesses it", len(one) >= 26)
		seen[one] = true
	}
	check.Equal(t, "how many differ", len(seen), 7)
}

func TestTheScopesAreThoseThatWereAskedForAndTheOneThatIsNeeded(t *testing.T) {
	t.Parallel()
	issuer := oidcissuer.Start(t, company())
	for want, scopes := range map[string][]string{
		"openid groups":       {"groups"},
		"email openid groups": {"email", "openid", "groups"},
	} {
		s := settings(issuer)
		s.Scopes = scopes
		address, _ := begin(t, open(t, s))
		check.Equal(t, "the scopes", check.Must[*url.URL](t)(url.Parse(address)).Query().Get("scope"), want)
	}
}

func TestATokenHasToBeTheIssuersForThisServerFromNow(t *testing.T) {
	t.Parallel()
	hs256 := func(key string) func([]byte) []byte {
		return func(signed []byte) []byte {
			sum := hmac.New(sha256.New, []byte(key))
			sum.Write(signed)
			return sum.Sum(nil)
		}
	}
	ago := func(d time.Duration) int64 { return time.Now().Add(-d).Unix() }
	for what, one := range map[string]struct {
		token func(header, claims map[string]any)
		sign  func([]byte) []byte
		says  string
	}{
		"for another sign-in":            {token: func(_, c map[string]any) { c["nonce"] = "another" }, says: "for another sign-in"},
		"for no sign-in":                 {token: func(_, c map[string]any) { delete(c, "nonce") }, says: "for another sign-in"},
		"for another server":             {token: func(_, c map[string]any) { c["aud"] = "wiki" }, says: "expected audience"},
		"for nobody":                     {token: func(_, c map[string]any) { delete(c, "aud") }, says: "expected audience"},
		"given to another server":        {token: func(_, c map[string]any) { c["aud"], c["azp"] = []string{"netboot", "wiki"}, "wiki" }, says: `the token was given to "wiki"`},
		"given to something odd":         {token: func(_, c map[string]any) { c["azp"] = []string{"netboot"} }, says: "the token was given to"},
		"from another issuer":            {token: func(_, c map[string]any) { c["iss"] = "https://id.example.com" }, says: "different provider"},
		"from its name with a slash":     {token: func(_, c map[string]any) { c["iss"] = c["iss"].(string) + "/" }, says: "different provider"},
		"out of date":                    {token: func(_, c map[string]any) { c["exp"] = ago(time.Second) }, says: "expired"},
		"without a date":                 {token: func(_, c map[string]any) { delete(c, "exp") }, says: "expired"},
		"from tomorrow":                  {token: func(_, c map[string]any) { c["nbf"] = ago(-time.Hour) }, says: "before the nbf"},
		"about nobody":                   {token: func(_, c map[string]any) { delete(c, "sub") }, says: "whom it is about"},
		"about a blank":                  {token: func(_, c map[string]any) { c["sub"] = " " }, says: "whom it is about"},
		"with an empty signature":        {sign: func([]byte) []byte { return nil }, says: "signature"},
		"signed with nothing":            {token: func(h, _ map[string]any) { h["alg"] = "none" }, sign: func([]byte) []byte { return nil }, says: "signature algorithm"},
		"signed with the secret":         {token: func(h, _ map[string]any) { h["alg"] = "HS256" }, sign: hs256(secret), says: "signature algorithm"},
		"signed by somebody else":        {sign: oidcissuer.Stranger(t), says: "failed to verify"},
		"signed with a key of no issuer": {token: func(h, _ map[string]any) { h["kid"] = "mine" }, says: "failed to verify"},
		"signed for another algorithm":   {token: func(h, _ map[string]any) { h["alg"] = "RS256" }, says: "signature algorithm"},
		"signed over nothing":            {sign: func([]byte) []byte { return make([]byte, 64) }, says: "failed to verify"},
		"with what it says not in order": {token: func(_, c map[string]any) { c["sub"] = 7 }, says: "unmarshal claims"},
	} {
		config := brief()
		config.Token, config.Sign = one.token, one.sign
		issuer, asks := serve(t, config)
		_, err := signIn(t, issuer, asks)
		if apierr.CodeOf(err) != apierr.CodeUnauthorized || !strings.Contains(err.Error(), one.says) {
			t.Errorf("a token %s: %v", what, err)
		}
		check.True(t, "nothing more is asked about whoever it is for", !askedForMore(issuer))
	}
}

func TestAnAnswerIsOnlyForTheBrowserThatBegan(t *testing.T) {
	t.Parallel()
	issuer, asks := serve(t, company())
	address, pending := begin(t, asks)
	answer := issuer.Visit(t, address)
	asked := len(issuer.Asked())

	late := pending
	late.Begun = time.Now().Add(-10*time.Minute - time.Second)
	for what, one := range map[string]struct {
		pending oidc.Pending
		answer  url.Values
	}{
		"another state":     {pending, url.Values{"state": {"another"}, "code": answer["code"]}},
		"no state":          {pending, url.Values{"code": answer["code"]}},
		"nothing was begun": {oidc.Pending{Begun: time.Now()}, url.Values{"state": {""}, "code": answer["code"]}},
		"too late":          {late, answer},
	} {
		_, err := asks.Finish(t.Context(), one.pending, one.answer)
		if apierr.CodeOf(err) != apierr.CodeBadRequest {
			t.Errorf("%s: %v", what, err)
		}
	}
	check.Equal(t, "what the issuer was asked meanwhile", len(issuer.Asked()), asked)

	// Somebody puts the code of another into their own sign-in, or theirs into another's.
	_, own := begin(t, asks)
	_, err := asks.Finish(t.Context(), own, url.Values{"state": {own.State}, "code": answer["code"]})
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Fails(t, err, "invalid_grant")

	address, pending = begin(t, asks)
	answer = issuer.Visit(t, address)
	check.Must[signin.Person](t)(asks.Finish(t.Context(), pending, answer))
	_, err = asks.Finish(t.Context(), pending, answer)
	check.Code(t, err, apierr.CodeUnauthorized) // The code was good for one token.
}

func TestAnIssuerCanSayNo(t *testing.T) {
	t.Parallel()
	issuer, asks := serve(t, company())
	_, pending := begin(t, asks)
	_, err := asks.Finish(t.Context(), pending, url.Values{
		"state": {pending.State}, "error": {"access_denied"}, "error_description": {"not\nassigned"},
	})
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Fails(t, err, strings.TrimPrefix(issuer.URL, "http://")+" did not sign you in.", `"access_denied"`, `not\nassigned`)
}

// answers has an issuer answer something of the test's own at one address.
func answers(path string, status int, body string) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != path {
			return false
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
		return true
	}
}

func TestAnIssuerThatCannotBeAskedIsNobodysFault(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("all of a page ", 1000)
	for what, one := range map[string]struct {
		change func(*oidcissuer.Config)
		says   string
	}{
		"it says nothing of itself": {func(c *oidcissuer.Config) { c.Instead = answers("/.well-known/openid-configuration", 500, long) }, "ask how people sign in: "},
		"the secret is wrong":       {func(c *oidcissuer.Config) { c.Secret = "another" }, `exchange the code: oauth2: "invalid_client"`},
		"it breaks":                 {func(c *oidcissuer.Config) { c.Instead = answers("/token", 503, long) }, "exchange the code: oauth2: cannot fetch token: 503"},
		"it gives no token":         {func(c *oidcissuer.Config) { c.Token = func(_, claims map[string]any) { clear(claims) } }, "it sent no ID token"},
		"it says too much":          {func(c *oidcissuer.Config) { c.Claims["more"] = strings.Repeat("a", 1<<20) }, "exchange the code: "},
		"its keys are not there":    {func(c *oidcissuer.Config) { c.Instead = answers("/keys", 404, long) }, "read the keys that it signs with: it does not give its keys"},
		"its keys are none":         {func(c *oidcissuer.Config) { c.Instead = answers("/keys", 200, long) }, "read the keys that it signs with: it does not give its keys"},
	} {
		config := company()
		one.change(&config)
		issuer, asks := serve(t, config)
		address, pending, err := asks.Begin(t.Context())
		if err == nil {
			_, err = asks.Finish(t.Context(), pending, issuer.Visit(t, address))
		}
		if apierr.CodeOf(err) != apierr.CodeUnavailable || !strings.Contains(err.Error(), one.says) {
			t.Errorf("%s: %v", what, err)
		}
		check.True(t, "a page of it is not in the log", len(err.Error()) < 1000)
	}
}

// Whoever reads the log could go on with any of them.
func TestWhatAnIssuerRepeatsOfASecretIsNotInTheLog(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"/token", "/userinfo"} {
		config := brief()
		var sent []string
		config.Instead = func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != at {
				return false
			}
			sent = []string{r.PostFormValue("code"), r.PostFormValue("code_verifier"), secret, strings.TrimPrefix(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), "Basic ")}
			said := strings.Join(sent, " ") + " " + url.QueryEscape(secret)
			if at == "/userinfo" { // A header can say it as well.
				connection, buffer, err := http.NewResponseController(w).Hijack()
				check.OK(t, err)
				_, _ = buffer.WriteString("HTTP/1.1 401 I do not know " + said + "\r\nContent-Length: 0\r\n\r\n")
				_ = buffer.Flush()
				_ = connection.Close()
				return true
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant", "error_description": "I do not know " + said})
			return true
		}
		issuer, asks := serve(t, config)
		_, err := signIn(t, issuer, asks)
		check.Fails(t, err, "I do not know ")
		for _, one := range append(sent, url.QueryEscape(secret)) {
			if at == "/userinfo" && (one == secret || one == url.QueryEscape(secret)) {
				continue // It is not sent there, so only this test knows it.
			}
			check.True(t, "the log has none of it: "+err.Error(), one == "" || !strings.Contains(err.Error(), one))
		}
	}
}

func TestSomebodyWhoLeavesSaysNothingAboutTheIssuer(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"/.well-known/openid-configuration", "/token", "/keys", "/userinfo"} {
		ctx, leave := context.WithCancel(t.Context())
		over := make(chan struct{})
		config := brief()
		config.Instead = func(_ http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path == at {
				leave()
				<-over
			}
			return r.URL.Path == at
		}
		issuer, asks := serve(t, config)
		t.Cleanup(func() { close(over) })
		address, pending, err := asks.Begin(ctx)
		if err == nil {
			_, err = asks.Finish(ctx, pending, issuer.Visit(t, address))
		}
		check.True(t, "it was given up on at "+at, errors.Is(err, context.Canceled))
		check.Equal(t, "the code", apierr.CodeOf(err), apierr.Code(""))
	}
}

func TestAnIssuerCanChangeItsKey(t *testing.T) {
	t.Parallel()
	issuer, asks := serve(t, company())
	check.Must[signin.Person](t)(signIn(t, issuer, asks))
	issuer.NewKey(t)
	check.Must[signin.Person](t)(signIn(t, issuer, asks))
	check.Equal(t, "what was asked after that", issuer.Asked()[4:], []string{"GET /authorize", "POST /token", "GET /keys"})
}

func TestAnIssuerThatWasDownIsAskedAgain(t *testing.T) {
	t.Parallel()
	var down atomic.Bool
	config := company()
	config.Instead = func(w http.ResponseWriter, r *http.Request) bool {
		return down.Load() && answers(r.URL.Path, 502, "")(w, r)
	}
	issuer, asks := serve(t, config)
	down.Store(true)
	_, _, err := asks.Begin(t.Context())
	check.Code(t, err, apierr.CodeUnavailable)
	down.Store(false)
	address, pending := begin(t, asks)
	answer := issuer.Visit(t, address)

	// This server was started again while they were there.
	again := open(t, settings(issuer))
	down.Store(true)
	_, err = again.Finish(t.Context(), pending, answer)
	check.Code(t, err, apierr.CodeUnavailable)
	down.Store(false)
	check.Must[signin.Person](t)(again.Finish(t.Context(), pending, answer))
}

func TestWhoSomebodyIsComesFromTheClaimsThereAre(t *testing.T) {
	t.Parallel()
	for what, one := range map[string]struct {
		claims           map[string]any
		username, groups string // the claims to read, if not the usual ones
		want             signin.Person
	}{
		"all but a username": {
			claims: map[string]any{"email": "farah@example.net", "email_verified": true, "name": "Farah"},
			want:   signin.Person{Username: "farah@example.net", StandIn: true, FullName: "Farah", Email: "farah@example.net"},
		},
		"an address proven in words": {
			claims: map[string]any{"email": "farah@example.net", "email_verified": "true"},
			want:   signin.Person{Username: "farah@example.net", StandIn: true, Email: "farah@example.net"},
		},
		"an address that nobody has proven": {
			claims: map[string]any{"email": "admin@example.net", "email_verified": false},
			want:   signin.Person{Username: "7", StandIn: true, Email: "admin@example.net"},
		},
		"an address of which nothing is said": {
			claims: map[string]any{"email": "admin@example.net"},
			want:   signin.Person{Username: "7", StandIn: true, Email: "admin@example.net"},
		},
		"nothing": {claims: map[string]any{}, want: signin.Person{Username: "7", StandIn: true}},
		"claims of one's own": {
			claims:   map[string]any{"upn": "farah", "preferred_username": "no", "https://example.net/groups": "admins"},
			username: " upn ", groups: "https://example.net/groups",
			want: signin.Person{Username: "farah", Groups: []string{"admins"}},
		},
		"claims of another kind": {
			claims: map[string]any{"preferred_username": 7, "name": []string{"Farah"}, "groups": []any{"staff", 7, "", nil, "admins"}},
			want:   signin.Person{Username: "7", StandIn: true, Groups: []string{"staff", "admins"}},
		},
	} {
		config := company()
		config.Claims = one.claims
		config.Claims["sub"] = "7"
		issuer := oidcissuer.Start(t, config)
		s := settings(issuer)
		s.Username, s.Groups = one.username, one.groups
		person := check.Must[signin.Person](t)(signIn(t, issuer, open(t, s)))
		one.want.Subject = "7"
		check.Equal(t, what, person, one.want)
	}
}

func TestSettingsThatCannotWorkAreSaid(t *testing.T) {
	t.Parallel()
	good := oidc.Settings{Issuer: "https://id.example.net", ClientID: "netboot", Redirect: redirect}
	open(t, good)
	for _, one := range []struct {
		change      func(*oidc.Settings)
		field, says string
	}{
		{func(s *oidc.Settings) { s.Issuer = "id.example.net" }, "issuer", "begins with https://"},
		{func(s *oidc.Settings) { s.ClientID = " " }, "client_id", "it is needed here"},
		{func(s *oidc.Settings) { s.Redirect = "/api/v1/sso/oidc/callback" }, "redirect_uri", "begins with https://"},
		{func(s *oidc.Settings) { s.Authority = "none" }, "certificate_authority", "not a certificate"},
	} {
		s := good
		one.change(&s)
		_, err := oidc.New(s, testsupport.Logger())
		check.Field(t, err, one.field, one.says)
	}
}

func FuzzWhateverAnIssuerSays(f *testing.F) {
	asks := open(f, oidc.Settings{Issuer: "https://id.example.net", ClientID: "netboot", Redirect: redirect})
	f.Add([]byte(`{"issuer": "https://id.example.net", "authorization_endpoint": "https://id.example.net/a",
		"token_endpoint": "https://id.example.net/t", "jwks_uri": "https://id.example.net/k"}`), []byte(`{"sub": "7"}`))
	f.Add([]byte(`{"issuer": "https://id.example.net/", "authorization_endpoint": "javascript:alert(1)"}`), []byte(`{"sub": "7", "groups": "a"}`))
	f.Add([]byte(`[]`), []byte(`{"sub": 7, "email": "a", "email_verified": "true", "groups": [["a"], {}, null]}`))
	f.Fuzz(func(t *testing.T, document, claims []byte) {
		if address, err := asks.Read(document); err == nil {
			at, err := url.Parse(address)
			check.OK(t, err)
			check.Equal(t, "where people are sent", at.Scheme, "https")
		}
		var said map[string]any
		if json.Unmarshal(claims, &said) == nil {
			person := asks.PersonOf(said)
			check.True(t, "whoever has a subject has a username", person.Subject == "" || person.Username != "")
		}
	})
}
