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

package sso_test

import (
	"cmp"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

const (
	here     = "http://example.com" // where the server of a test is
	settings = "/api/v1/settings/sign-in/"
	secret   = "what the issuer gave us"

	oidcSignIn, oidcCallback   = "/api/v1/sso/oidc/sign-in", "/api/v1/sso/oidc/callback"
	samlSignIn, samlCallback   = "/api/v1/sso/saml/sign-in", "/api/v1/sso/saml/callback"
	samlFinish, serverMetadata = "/api/v1/sso/saml/finish", "/api/v1/sso/saml/metadata"
)

type body = map[string]string

// browser keeps the cookies that it is given, and shows them where a real one would.
type browser struct {
	t       *testing.T
	client  *apptest.Client
	cookies map[string]*http.Cookie
}

func newBrowser(t *testing.T, server *apptest.Server) *browser {
	t.Helper()
	return &browser{t: t, client: server.Client(), cookies: map[string]*http.Cookie{}}
}

// Whose page has a browser ask for something.
type site string

const (
	ours   site = "same-origin"
	others site = "cross-site"
)

func (b *browser) goes(by site, method, address, form string) *apptest.Answer {
	b.t.Helper()
	client, shown := b.client.With("Sec-Fetch-Site", string(by)), []string{}
	path, _, _ := strings.Cut(address, "?")
	for _, one := range b.cookies {
		lax := one.SameSite == http.SameSiteLaxMode && method == http.MethodGet
		if (by == ours || lax) && (one.Path == path || strings.HasPrefix(path, strings.TrimSuffix(one.Path, "/")+"/")) {
			shown = append(shown, one.Name+"="+one.Value)
		}
	}
	if len(shown) > 0 {
		client = client.With("Cookie", strings.Join(shown, "; "))
	}
	if form != "" {
		client = client.With("Content-Type", "application/x-www-form-urlencoded")
	}
	answer := client.Do(method, address, form)
	for _, line := range answer.Header.Values("Set-Cookie") {
		cookie := check.Must[*http.Cookie](b.t)(http.ParseSetCookie(line))
		if cookie.MaxAge < 0 {
			delete(b.cookies, cookie.Name)
		} else {
			b.cookies[cookie.Name] = cookie
		}
	}
	return answer
}

// sentTo is where an answer sends a browser.
func sentTo(answer *apptest.Answer) string {
	return answer.Is(http.StatusSeeOther).Header.Get("Location")
}

// door is what the sign-in page asks for.
type door struct {
	Ways    []struct{ Kind, Name string }
	Refused *struct{ Code, Message string }
	Me      *struct{ Username, Role, Source string }
}

func (b *browser) looks() door {
	b.t.Helper()
	return apptest.Read[door](b.goes(ours, "GET", "/api/v1/auth", "").Is(200))
}

// refused is what somebody is told who was sent back to the sign-in page, and where they would
// go on to from there.
func (b *browser) refused(answer *apptest.Answer) (why, next string) {
	b.t.Helper()
	at := check.Must[*url.URL](b.t)(url.Parse(sentTo(answer)))
	check.Equal(b.t, "where they are sent", at.Scheme+at.Host+at.Path, "/login")
	is := b.looks()
	check.True(b.t, "nobody is signed in", is.Me == nil && b.cookies["netboot_session"] == nil)
	if is.Refused == nil {
		b.t.Fatalf("nobody says why somebody is on the sign-in page again: %+v", answer.Header)
	}
	check.True(b.t, "it is said once", b.looks().Refused == nil)
	return is.Refused.Message, cmp.Or(at.Query().Get("next"), "/")
}

// start is a server that an admin has set up.
func start(t *testing.T, change ...func(*config.Config)) (*apptest.Server, *apptest.Client) {
	t.Helper()
	t.Parallel()
	server := apptest.Start(t, change...)
	return server, server.SignedIn(server.Somebody(models.RoleAdmin, func(u *models.User) { u.Username = "alice" }))
}

// farah is whom the providers sign in.
func farah() map[string]any {
	return map[string]any{
		"sub": "248289761001", "preferred_username": "farah", "name": "Farah Nasser", "email": "farah@example.net",
		"groups": []string{"netboot-operators", "staff"},
	}
}

// withOIDC has the server send people to an issuer.
func withOIDC(t *testing.T, admin *apptest.Client, change ...func(*oidcissuer.Config)) *oidcissuer.Issuer {
	t.Helper()
	is := oidcissuer.Config{ClientID: "netboot", Secret: secret, Redirect: here + oidcCallback, Claims: farah()}
	for _, one := range change {
		one(&is)
	}
	issuer := oidcissuer.Start(t, is)
	admin.Patch(settings+"oidc", body{
		"oidc_enabled": "true", "oidc_name": "Sign in with Example ID", "oidc_issuer": issuer.URL, "oidc_client_id": "netboot", "oidc_client_secret": secret,
		"oidc_group_roles": "netboot-operators=operator",
	}).Is(200)
	return issuer
}

// withSAML has it send them to a provider, which has read what there is to know of the server.
func withSAML(t *testing.T, server *apptest.Server, admin *apptest.Client) *samlidp.Provider {
	t.Helper()
	provider := samlidp.Start(t, samlidp.Config{})
	admin.Patch(settings+"saml", body{"saml_enabled": "true", "saml_metadata_url": provider.URL, "saml_group_roles": "netboot-operators=operator"}).Is(200)
	metadata := server.Client().Get(serverMetadata).Is(200)
	check.Equal(t, "what it is", metadata.Header.Get("Content-Type"), "application/samlmetadata+xml")
	provider.Know(t, metadata.Body)
	return provider
}

// goThere goes to the issuer from the sign-in page, signs in there, and comes back.
func (b *browser) goThere(issuer *oidcissuer.Issuer, query string) *apptest.Answer {
	b.t.Helper()
	address := sentTo(b.goes(ours, "GET", oidcSignIn+query, ""))
	return b.goes(others, "GET", oidcCallback+"?"+issuer.Visit(b.t, address).Encode(), "")
}

// goToSAML is the same with SAML, up to where somebody would be signed in.
func (b *browser) goToSAML(provider *samlidp.Provider, query string, changes ...func(*samlidp.Answer)) *apptest.Answer {
	b.t.Helper()
	address := sentTo(b.goes(ours, "GET", samlSignIn+query, ""))
	return b.goes(others, "POST", samlCallback, provider.Visit(b.t, address, changes...).Encode())
}

// sam is somebody else than farah, whose name is taken where both ways are tried.
func sam(a *samlidp.Answer) { a.Attributes[0].Values = []string{"sam"} }

func TestSomebodySignsInWithTheButtonOfTheirIssuer(t *testing.T) {
	server, admin := start(t)
	b := newBrowser(t, server)
	check.Equal(t, "the buttons before", len(b.looks().Ways), 0)
	issuer := withOIDC(t, admin)
	check.Equal(t, "the buttons", b.looks().Ways, []struct{ Kind, Name string }{{"oidc", "Sign in with Example ID"}})

	begun := b.goes(ours, "GET", oidcSignIn+"?next=/machines/42%3Ftab%3Dhistory", "")
	asked := check.Must[*url.URL](t)(url.Parse(sentTo(begun)))
	for name, want := range map[string]string{
		"response_type": "code", "client_id": "netboot", "redirect_uri": here + oidcCallback, "code_challenge_method": "S256", "scope": "openid profile email",
	} {
		check.Equal(t, name, asked.Query().Get(name), want)
	}
	for _, name := range []string{"state", "nonce", "code_challenge"} {
		check.True(t, "there is a "+name, len(asked.Query().Get(name)) >= 26)
	}
	keeps := b.cookies["netboot_oidc"]
	check.Equal(t, "what the browser keeps", []any{keeps.HttpOnly, keeps.Secure, keeps.SameSite, keeps.Path, keeps.MaxAge},
		[]any{true, false, http.SameSiteLaxMode, "/api/v1/sso/", 600})
	check.Lacks(t, keeps.Value, asked.Query().Get("state"))
	check.Lacks(t, asked.String(), secret)

	back := b.goes(others, "GET", oidcCallback+"?"+issuer.Visit(t, asked.String()).Encode(), "")
	check.Equal(t, "where they go on", sentTo(back), "/machines/42?tab=history")
	check.Equal(t, "who they are", *b.looks().Me, struct{ Username, Role, Source string }{"farah", "operator", "oidc"})
	session := b.cookies["netboot_session"]
	check.Equal(t, "their session", []any{session.HttpOnly, session.SameSite, session.MaxAge}, []any{true, http.SameSiteStrictMode, 0})
	check.True(t, "nothing else is left", b.cookies["netboot_oidc"] == nil)

	stays := newBrowser(t, server)
	check.Equal(t, "without a page to go to", sentTo(stays.goThere(issuer, "?remember=true")), "/")
	check.Equal(t, "they stay signed in, as they asked", stays.cookies["netboot_session"].MaxAge, 30*24*60*60)
}

func TestSomebodySignsInWithTheButtonOfTheirSAMLProvider(t *testing.T) {
	server, admin := start(t)
	server.Client().Get(serverMetadata).Is(404)
	provider := withSAML(t, server, admin)
	b := newBrowser(t, server)
	check.Equal(t, "the buttons", b.looks().Ways, []struct{ Kind, Name string }{{"saml", "SAML"}})

	posted := b.goToSAML(provider, "?next=/machines&remember=true")
	check.Equal(t, "nobody is signed in by what another site has a browser post", len(posted.Header.Values("Set-Cookie")), 0)
	check.True(t, "they are sent on", strings.HasPrefix(sentTo(posted), samlFinish+"?ticket="))
	back := b.goes(others, "GET", sentTo(posted), "")
	check.Equal(t, "where they go on", sentTo(back), "/machines")
	check.Equal(t, "who they are", *b.looks().Me, struct{ Username, Role, Source string }{"farah", "operator", "saml"})
	check.Equal(t, "they stay signed in, as they asked", b.cookies["netboot_session"].MaxAge, 30*24*60*60)
	check.True(t, "nothing else is left", b.cookies["netboot_saml"] == nil)
}

func TestNobodyIsSentAnywhereElse(t *testing.T) {
	server, admin := start(t)
	issuer, provider := withOIDC(t, admin), withSAML(t, server, admin)
	for _, next := range []string{
		"", "machines", "..", "https://evil.example/", "http://evil.example", "//evil.example/", `\\evil.example\`, `/\evil.example`, `\/evil.example`,
		"javascript:alert(1)", "data:text/html,<script>", "/%2Fevil.example", "/%2F%2Fevil.example", "/%5Cevil.example", "/%09/evil.example",
		"/%0a/evil.example", "/%0D/evil.example", "/%7F", "/\t/evil.example", " //evil.example", "/ /evil.example", "///evil.example", "/x//evil.example",
		"/../evil.example", "/x/%2e%2e//evil.example", "/x/..", "/ü", "/\x00", "/%zz", "@evil.example", "/api/v1/sso/oidc/sign-in", "?next=/", "#/", "https:/evil.example",
		"https:evil.example", `/"onload="x`, "/" + strings.Repeat("a", 1000),
	} {
		query := "?" + url.Values{"next": {next}}.Encode()
		check.Equal(t, "with OpenID Connect, instead of "+next, sentTo(newBrowser(t, server).goThere(issuer, query)), "/")
		b := newBrowser(t, server)
		check.Equal(t, "with SAML, instead of "+next, sentTo(b.goes(others, "GET", sentTo(b.goToSAML(provider, query, sam)), "")), "/")
	}
	for _, next := range []string{"/", "/machines/42", "/machines?state=waiting&q=web%2001#top", "/settings/sign-in", "/files/%C3%BC", "/x..y", "/" + strings.Repeat("a", 999)} {
		query := "?" + url.Values{"next": {next}}.Encode()
		check.Equal(t, "as they wanted", sentTo(newBrowser(t, server).goThere(issuer, query)), next)
		refused := newBrowser(t, server).goes(others, "GET", oidcCallback+"?state=x&next="+url.QueryEscape("https://evil.example"), "")
		check.Equal(t, "whoever comes without having set out", sentTo(refused), "/login")
	}
}

// The provider sends people to one address of this server. What their browser is given to show
// there has to come from there.
func TestWhoeverComesByAnotherNameOfTheServerIsSentToTheOneItIsSetUpWith(t *testing.T) {
	server, admin := start(t)
	withOIDC(t, admin)
	withSAML(t, server, admin)
	at := "http://netboot.example.net:8080"
	admin.Patch(settings+"oidc", body{"oidc_redirect_url": at + oidcCallback}).Is(200)
	admin.Patch(settings+"saml", body{"saml_root_url": at}).Is(200)
	for _, path := range []string{oidcSignIn, samlSignIn} {
		b := newBrowser(t, server)
		sent := sentTo(b.goes(ours, "GET", path+"?remember=true&next=/machines", ""))
		check.Equal(t, "where to", sent, at+path+"?here=true&next=%2Fmachines&remember=true")
		check.Equal(t, "what it is given here", len(b.cookies), 0)
		// A proxy can keep a server from knowing that it is at that address, so it goes on then.
		on := sentTo(b.goes(ours, "GET", strings.TrimPrefix(sent, at), ""))
		check.True(t, "it goes on from there: "+on, strings.HasPrefix(on, "http://127.0.0.1:"))
		check.Equal(t, "what it is given then", len(b.cookies), 1)
	}
}

func TestBehindAProxyWithHTTPSItIsTheAddressOfTheProxyThatCounts(t *testing.T) {
	server, admin := start(t, func(c *config.Config) { c.Settings = body{"TRUSTED_PROXIES": "10.0.0.1"} })
	issuer := withOIDC(t, admin, func(c *oidcissuer.Config) { c.Redirect = "https://boot.example.net" + oidcCallback })
	admin.Patch(settings+"oidc", body{"oidc_redirect_url": "https://boot.example.net" + oidcCallback}).Is(200)
	b := newBrowser(t, server)
	b.client = b.client.From("10.0.0.1:5000").With("X-Forwarded-For", "192.0.2.99").With("X-Forwarded-Proto", "https").With("X-Forwarded-Host", "boot.example.net")
	b.goes(ours, "GET", oidcSignIn, "")
	check.True(t, "what the browser keeps is only sent over HTTPS", b.cookies["netboot_oidc"].Secure)
	check.Equal(t, "and they get in", sentTo(b.goThere(issuer, "")), "/")
}

func TestOnlyTheBrowserThatSetOutIsSignedIn(t *testing.T) {
	server, admin := start(t)
	issuer, provider := withOIDC(t, admin), withSAML(t, server, admin)
	const notOpen = "That took too long, or was started somewhere else. Try again."

	// Mallory signs in and does not come back, but has somebody else go there in their place.
	mallory, victim := newBrowser(t, server), newBrowser(t, server)
	answer := issuer.Visit(t, sentTo(mallory.goes(ours, "GET", oidcSignIn, ""))).Encode()
	why, _ := victim.refused(victim.goes(others, "GET", oidcCallback+"?"+answer, ""))
	check.Equal(t, "why", why, notOpen)
	victim.goes(ours, "GET", oidcSignIn, "") // They may be about to sign in themselves.
	why, _ = victim.refused(victim.goes(others, "GET", oidcCallback+"?"+answer, ""))
	check.Equal(t, "why", why, notOpen)
	check.True(t, "their own sign-in goes on", victim.cookies["netboot_oidc"] != nil)

	form := provider.Visit(t, sentTo(mallory.goes(ours, "GET", samlSignIn, ""))).Encode()
	victim.goes(ours, "GET", samlSignIn, "")
	posted := victim.goes(others, "POST", samlCallback, form)
	why, _ = victim.refused(victim.goes(others, "GET", sentTo(posted), ""))
	check.Equal(t, "why", why, notOpen)
	why, _ = mallory.refused(mallory.goes(others, "GET", sentTo(posted), "")) // It is used up.
	check.Equal(t, "why", why, notOpen)

	// What was good once is not so again, also not for whom it was meant.
	b := newBrowser(t, server)
	address := sentTo(b.goes(ours, "GET", oidcSignIn, ""))
	keeps, answer := b.cookies["netboot_oidc"], issuer.Visit(t, address).Encode()
	check.Equal(t, "the first time", sentTo(b.goes(others, "GET", oidcCallback+"?"+answer, "")), "/")
	again := newBrowser(t, server)
	again.cookies["netboot_oidc"] = keeps
	why, _ = again.refused(again.goes(others, "GET", oidcCallback+"?"+answer, ""))
	check.Equal(t, "why", why, notOpen)
	form = provider.Visit(t, sentTo(again.goes(ours, "GET", samlSignIn+"?next=/machines", ""))).Encode()
	again.goes(others, "POST", samlCallback, form)
	why, _ = again.refused(again.goes(others, "POST", samlCallback, form))
	check.Equal(t, "why", why, notOpen)
	why, _ = again.refused(again.goes(others, "GET", samlFinish, ""))
	check.Equal(t, "why", why, notOpen)
	check.Equal(t, "who has an account", people(t, server), []string{"alice", "farah"})
}

func port(address string) string { return address[strings.LastIndex(address, ":")+1:] }

func people(t *testing.T, server *apptest.Server) (names []string) {
	t.Helper()
	check.OK(t, server.DB.Model(&models.User{}).Order("username").Pluck("username", &names).Error)
	return names
}

func TestWhatWentWrongIsSaidOnTheSignInPage(t *testing.T) {
	server, admin := start(t)
	claims, deny := farah(), false
	issuer := withOIDC(t, admin, func(c *oidcissuer.Config) {
		c.Claims = nil
		c.Token = func(_, token map[string]any) { maps.Copy(token, claims) }
	})
	provider := withSAML(t, server, admin)
	b := newBrowser(t, server)
	tells := func(what, words string) {
		t.Helper()
		address := sentTo(b.goes(ours, "GET", oidcSignIn+"?next=/machines", ""))
		answer := issuer.Visit(t, address)
		if deny {
			answer = url.Values{"state": answer["state"], "error": {"access_denied"}, "error_description": {"Not <b>today</b>"}}
		}
		why, next := b.refused(b.goes(others, "GET", oidcCallback+"?"+answer.Encode(), ""))
		check.Contains(t, why, words)
		check.Equal(t, what+": where they go on from there", next, "/machines")
	}
	claims["groups"] = []string{"staff"}
	tells("in no group", "Your account is not in a group that can use Netboot.")
	claims["groups"], claims["preferred_username"] = []string{"netboot-operators"}, "alice"
	tells("a name that somebody has", "Somebody else is called alice here.")
	claims["nonce"] = "another"
	tells("an answer to something else", "does not prove who you are.")
	deny = true
	tells("whom the provider turns away", "127.0.0.1:"+port(issuer.URL)+" did not sign you in.")

	why, next := b.refused(b.goToSAML(provider, "?next=/machines", func(a *samlidp.Answer) { a.SignsAssertion = false }))
	check.Contains(t, why, "does not prove who you are.")
	check.Equal(t, "where they go on from there", next, "/machines")
	why, _ = b.refused(b.goes(others, "POST", samlCallback, "SAMLResponse=%zz"))
	check.Contains(t, why, "can’t be read")
	why, _ = b.refused(b.goes(others, "POST", samlCallback, "SAMLResponse="+strings.Repeat("a", 1<<20)))
	check.Contains(t, why, "can’t be read")
	check.Equal(t, "who has an account", people(t, server), []string{"alice"})

	// Nobody at all answers.
	admin.Patch(settings+"oidc", body{"oidc_issuer": "http://127.0.0.1:1", "oidc_client_secret": secret}).Is(200)
	admin.Patch(settings+"saml", body{"saml_metadata_url": "http://127.0.0.1:1/metadata"}).Is(200)
	for _, path := range []string{oidcSignIn, samlSignIn} {
		why, next = b.refused(b.goes(ours, "GET", path+"?next=/machines", ""))
		check.Contains(t, why, "127.0.0.1:1 can’t be asked at the moment.")
		check.Equal(t, "where they go on from there", next, "/machines")
	}

	// Once it is off, an old link leads to a sign-in page that has no such button.
	admin.Patch(settings+"oidc", body{"oidc_enabled": "false"}).Is(200)
	admin.Patch(settings+"saml", body{"saml_enabled": "false"}).Is(200)
	for _, path := range []string{oidcSignIn, samlSignIn, oidcCallback, samlFinish} {
		check.Equal(t, "where it leads", sentTo(b.goes(ours, "GET", path, "")), "/login")
	}
	check.True(t, "nothing is said", b.looks().Refused == nil)
}

func TestADatabaseThatFailsSignsNobodyInAndIsNotShown(t *testing.T) {
	server, admin := start(t)
	issuer, provider := withOIDC(t, admin), withSAML(t, server, admin)
	for name, back := range map[string]func(b *browser) *apptest.Answer{
		"oidc": func(b *browser) *apptest.Answer {
			address := oidcCallback + "?" + issuer.Visit(t, sentTo(b.goes(ours, "GET", oidcSignIn, ""))).Encode()
			return b.goes(others, "GET", address, "")
		},
		"saml": func(b *browser) *apptest.Answer {
			return b.goes(others, "GET", sentTo(b.goToSAML(provider, "", sam)), "")
		},
	} {
		failed := 0
		for n := 1; ; n++ {
			b := newBrowser(t, server)
			server.Faults.At(n)
			answer := back(b)
			if !server.Faults.Off() {
				check.Equal(t, name+": where they go once it works", sentTo(answer), "/")
				break
			}
			failed++
			why, _ := b.refused(answer)
			check.Contains(t, why, "Something went wrong on the server.")
			check.Lacks(t, why, "database")
		}
		check.True(t, name+": it was asked something", failed > 3)
	}
}

// The log is read by more people than sign in, and is kept for longer than any of this is good
// for. That goes for what does not work out as well.
func TestNothingOfASignInIsInTheLog(t *testing.T) {
	server, admin := start(t)
	issuer, provider := withOIDC(t, admin), withSAML(t, server, admin)
	b := newBrowser(t, server)
	var secrets []string
	hides := func(values ...string) { secrets = append(secrets, values...) }
	for _, good := range []bool{true, false} {
		asked := check.Must[*url.URL](t)(url.Parse(sentTo(b.goes(ours, "GET", oidcSignIn, ""))))
		answer := issuer.Visit(t, asked.String())
		hides(asked.Query().Get("state"), asked.Query().Get("nonce"), answer.Get("code"), b.cookies["netboot_oidc"].Value)
		if !good {
			answer.Set("code", "a code that is none")
			hides("a code that is none")
		}
		b.goes(others, "GET", oidcCallback+"?"+answer.Encode(), "")

		form := provider.Visit(t, sentTo(b.goes(ours, "GET", samlSignIn, "")), sam, func(a *samlidp.Answer) { a.SignsAssertion = good })
		hides(form.Get("SAMLResponse")[:200], form.Get("RelayState"), b.cookies["netboot_saml"].Value)
		on := sentTo(b.goes(others, "POST", samlCallback, form.Encode()))
		if good {
			hides(strings.TrimPrefix(on, samlFinish+"?ticket="))
			b.goes(others, "GET", on, "")
		}
		hides(b.cookies["netboot_session"].Value)
	}
	said := server.Said()
	check.Contains(t, said, "an account was made")
	check.Contains(t, said, samlFinish)
	check.Contains(t, said, "does not prove who you are")
	for _, one := range append(secrets, secret) {
		check.Lacks(t, said, one)
	}
	check.True(t, "there was something to look for", len(slices.Compact(secrets)) >= 16)
}
