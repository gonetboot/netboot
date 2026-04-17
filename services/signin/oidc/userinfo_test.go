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
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/oidc"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
)

// brief is a company that leaves the groups out of its tokens and says them when it is asked.
// What else it says then is in other words, so that a test sees where something is from.
func brief() oidcissuer.Config {
	config := company()
	delete(config.Claims, "groups")
	config.UserInfo = map[string]any{
		"sub": "248289761001", "preferred_username": "f.nasser", "name": "F. Nasser", "email": "f.nasser@example.net",
		"email_verified": true, "groups": []string{"netboot-admins"},
	}
	return config
}

func askedForMore(issuer *oidcissuer.Issuer) bool {
	return slices.Contains(issuer.Asked(), "GET /userinfo")
}

func TestAnIssuerIsAskedForWhatItsTokenLeavesOut(t *testing.T) {
	t.Parallel()
	for name, takes := range map[string]func(*signin.Person){
		"preferred_username": func(p *signin.Person) { p.Username = "f.nasser" },
		"name":               func(p *signin.Person) { p.FullName = "F. Nasser" },
		"email":              func(p *signin.Person) { p.Email = "f.nasser@example.net" },
		"groups":             func(p *signin.Person) { p.Groups = []string{"netboot-admins"} },
	} {
		for what, leave := range map[string]func(claims map[string]any){
			"not there": func(claims map[string]any) { delete(claims, name) },
			"null":      func(claims map[string]any) { claims[name] = nil },
			"a blank":   func(claims map[string]any) { claims[name] = " " },
		} {
			config := brief()
			config.Claims = company().Claims
			leave(config.Claims)
			issuer, asks := serve(t, config)
			want := farah()
			takes(&want)
			check.Equal(t, name+" is "+what, check.Must[signin.Person](t)(signIn(t, issuer, asks)), want)
			check.Equal(t, "what was asked", issuer.Asked(), []string{
				"GET /.well-known/openid-configuration", "GET /authorize", "POST /token", "GET /keys", "GET /userinfo",
			})
		}
	}
}

func TestATokenThatSaysItAllIsEnough(t *testing.T) {
	t.Parallel()
	for what, groups := range map[string]any{
		"some groups":      []string{"staff"},
		"no groups":        []string{},
		"something else":   7,
		"a group in words": "staff",
	} {
		config := brief()
		config.Claims["groups"] = groups
		issuer, asks := serve(t, config)
		person := check.Must[signin.Person](t)(signIn(t, issuer, asks))
		check.True(t, "nobody has a group that the token does not name", !slices.Contains(person.Groups, "netboot-admins"))
		check.True(t, "nothing more is asked after "+what, !askedForMore(issuer))
	}
}

func TestClaimsOfOnesOwnAreAskedForAsWell(t *testing.T) {
	t.Parallel()
	config := brief()
	config.Claims = company().Claims
	config.UserInfo["upn"], config.UserInfo["https://example.net/roles"] = "farah@corp", []string{"admins"}
	issuer := oidcissuer.Start(t, config)
	s := settings(issuer)
	s.Username, s.Groups = "upn", "https://example.net/roles"
	want := farah()
	want.Username, want.Groups = "farah@corp", []string{"admins"}
	check.Equal(t, "who they are", check.Must[signin.Person](t)(signIn(t, issuer, open(t, s))), want)
}

// What is said where is as each of them documents it.
func TestIssuersThatPutLittleIntoATokenSayTheRest(t *testing.T) {
	t.Parallel()
	for what, one := range map[string]struct {
		token, userinfo map[string]any
		want            signin.Person
	}{
		"Authelia": {
			token: map[string]any{
				"sub": "6b4f0a52-3c1d-4f0e-9d55-0c6a1f3e2b7a", "jti": "0f3b9c1e", "auth_time": 1766570400, "amr": []string{"pwd"},
			},
			userinfo: map[string]any{
				"sub": "6b4f0a52-3c1d-4f0e-9d55-0c6a1f3e2b7a", "rat": 1766570395, "name": "Farah Nasser", "preferred_username": "farah",
				"email": "farah@example.net", "email_verified": true, "alt_emails": []string{"f.nasser@example.net"},
				"groups": []string{"netboot-operators", "staff"},
			},
			want: signin.Person{
				Subject: "6b4f0a52-3c1d-4f0e-9d55-0c6a1f3e2b7a", Username: "farah", FullName: "Farah Nasser", Email: "farah@example.net",
				Groups: []string{"netboot-operators", "staff"},
			},
		},
		"Okta": {
			token: map[string]any{
				"sub": "00uid4BxXw6I6TV4m0g3", "ver": 1, "jti": "ID.4eAWJOCMB3SX8XewDfVR", "amr": []string{"pwd"}, "idp": "00ok1u7AsAkrwdZL3z0g3",
				"auth_time": 1766570400, "at_hash": "cpqKfdQA5eH891Ff5oJr_Q",
				"name": "Farah Nasser", "preferred_username": "farah@example.net", "email": "farah@example.net",
			},
			userinfo: map[string]any{
				"sub": "00uid4BxXw6I6TV4m0g3", "name": "Farah Nasser", "given_name": "Farah", "family_name": "Nasser",
				"preferred_username": "farah@example.net", "zoneinfo": "America/Los_Angeles", "locale": "en-US", "updated_at": 1311280970,
				"email": "farah@example.net", "email_verified": true, "address": map[string]any{"country": "US"},
				"groups": []string{"Everyone", "netboot-operators"},
			},
			want: signin.Person{
				Subject: "00uid4BxXw6I6TV4m0g3", Username: "farah@example.net", FullName: "Farah Nasser", Email: "farah@example.net",
				Groups: []string{"Everyone", "netboot-operators"},
			},
		},
	} {
		config := company()
		config.Claims, config.UserInfo = one.token, one.userinfo
		issuer, asks := serve(t, config)
		check.Equal(t, what, check.Must[signin.Person](t)(signIn(t, issuer, asks)), one.want)
	}
}

func TestWhatIsSaidAboutAnotherSubjectIsNotUsed(t *testing.T) {
	t.Parallel()
	config := brief()
	delete(config.Claims, "email")
	config.UserInfo["sub"] = "OLu859SGc2Sr9ZsqbkG-QbeLgJlb41KcdiPoLYNpSFA"
	issuer := oidcissuer.Start(t, config)
	var log strings.Builder
	asks := check.Must[*oidc.Issuer](t)(oidc.New(settings(issuer), slog.New(slog.NewTextHandler(&log, nil))))

	person := check.Must[signin.Person](t)(signIn(t, issuer, asks))
	check.Equal(t, "who they are", person, signin.Person{Subject: "248289761001", Username: "farah", FullName: "Farah Nasser"})
	check.Contains(t, log.String(), "about another subject than its token")
	check.Contains(t, log.String(), "issuer="+issuer.URL)
	check.Contains(t, log.String(), `missing="[groups email]"`)
	for _, theirs := range []string{"248289761001", "OLu859", "arah", "asser", "netboot-admins"} {
		check.Lacks(t, log.String(), theirs)
	}
}

func TestNobodySignsInWithoutWhatTheIssuerCannotBeAskedFor(t *testing.T) {
	t.Parallel()
	const path = "/userinfo"
	long := strings.Repeat("all of a page ", 1000)
	says := func(name string, value any) func(*oidcissuer.Config) {
		return func(c *oidcissuer.Config) { c.UserInfo[name] = value }
	}
	for what, one := range map[string]struct {
		change func(*oidcissuer.Config)
		says   string
	}{
		"it breaks":                  {func(c *oidcissuer.Config) { c.Instead = answers(path, 500, long) }, "500 Internal Server Error at "},
		"it does not know the token": {func(c *oidcissuer.Config) { c.Instead = answers(path, 401, "") }, "401 Unauthorized at "},
		"it wants another scope":     {func(c *oidcissuer.Config) { c.Instead = answers(path, 403, "") }, "403 Forbidden at "},
		"it is somewhere else": {func(c *oidcissuer.Config) {
			c.Instead = func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path == path {
					http.Redirect(w, r, "/elsewhere", http.StatusFound)
				}
				return r.URL.Path == path
			}
		}, "302 Found at "},
		"it hangs up": {func(c *oidcissuer.Config) {
			c.Instead = func(_ http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path == path {
					panic(http.ErrAbortHandler)
				}
				return false
			}
		}, "EOF"},
		"it says too much":          {says("more", strings.Repeat("a", 1<<20)), "it sends more than 1048576 bytes"},
		"it answers with a page":    {func(c *oidcissuer.Config) { c.Instead = answers(path, 200, "<html>"+long) }, "is not to be read: invalid character '<'"},
		"it says nothing":           {func(c *oidcissuer.Config) { c.Instead = answers(path, 200, "") }, "is not to be read: unexpected end"},
		"it answers with a list":    {func(c *oidcissuer.Config) { c.Instead = answers(path, 200, `[{"sub": "248289761001"}]`) }, "is not to be read: json: "},
		"it answers with null":      {func(c *oidcissuer.Config) { c.Instead = answers(path, 200, "null") }, "does not say whom it is about"},
		"it says of nobody":         {func(c *oidcissuer.Config) { delete(c.UserInfo, "sub") }, "does not say whom it is about"},
		"it says of a blank":        {says("sub", " "), "does not say whom it is about"},
		"it says of something else": {says("sub", 7), "does not say whom it is about"},
	} {
		config := brief()
		one.change(&config)
		issuer, asks := serve(t, config)
		person, err := signIn(t, issuer, asks)
		if apierr.CodeOf(err) != apierr.CodeUnavailable || !strings.Contains(err.Error(), one.says) || !strings.Contains(err.Error(), "what its token leaves out: ") {
			t.Errorf("%s: %v", what, err)
		}
		check.Equal(t, "who signed in", person, signin.Person{})
		check.True(t, "a page of it is not in the log", err != nil && len(err.Error()) < 1000)
		asked := issuer.Asked()
		check.Equal(t, "the last thing that was asked", asked[len(asked)-1], "GET "+path)
	}
}

func TestAMissingNameKeepsNobodyOut(t *testing.T) {
	t.Parallel()
	config := company()
	delete(config.Claims, "name")
	config.UserInfo = map[string]any{"sub": "248289761001"}
	config.Instead = answers("/userinfo", 500, "")
	issuer := oidcissuer.Start(t, config)
	var log strings.Builder
	asks := check.Must[*oidc.Issuer](t)(oidc.New(settings(issuer), slog.New(slog.NewTextHandler(&log, nil))))
	want := farah()
	want.FullName = ""
	check.Equal(t, "who they are", check.Must[signin.Person](t)(signIn(t, issuer, asks)), want)
	check.Contains(t, log.String(), "missing=[name] error=")
	check.Contains(t, log.String(), "500 Internal Server Error at ")
}

func TestGroupsThatNoRoleFollowsFromAreNotAskedFor(t *testing.T) {
	t.Parallel()
	issuer := oidcissuer.Start(t, brief())
	s := settings(issuer)
	s.RolesByGroup = false
	want := farah()
	want.Groups = nil
	check.Equal(t, "who they are", check.Must[signin.Person](t)(signIn(t, issuer, open(t, s))), want)
	check.True(t, "nothing more is asked", !askedForMore(issuer))
}

func TestAnAnswerThatIsSignedIsSaidNotToBeRead(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"application/jwt", "Application/JWT; charset=utf-8"} {
		config := brief()
		config.Instead = func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path == "/userinfo" {
				w.Header().Set("Content-Type", kind)
				_, _ = io.WriteString(w, "eyJhbGciOiJub25lIn0.eyJzdWIiOiIyNDgyODk3NjEwMDEifQ.")
			}
			return r.URL.Path == "/userinfo"
		}
		issuer, asks := serve(t, config)
		_, err := signIn(t, issuer, asks)
		check.Code(t, err, apierr.CodeUnavailable)
		check.Equal(t, "what is said", apierr.Message(err), hostOf(t, issuer.URL)+
			" signs or encrypts its UserInfo, and this server does not read that. It has to be turned off there.")
	}
}

func TestAnAddressIsProvenOnlyByWhoeverNamesIt(t *testing.T) {
	t.Parallel()
	const own, admins = "farah@example.net", "admin@example.net"
	for what, one := range map[string]struct {
		token, userinfo map[string]any
		username, email string
	}{
		"both name it, and only the other says so": {
			map[string]any{"email": admins}, map[string]any{"email": admins, "email_verified": true}, "7", admins,
		},
		"each names one, and only the other says so": {
			map[string]any{"email": admins, "email_verified": false}, map[string]any{"email": own, "email_verified": true}, "7", admins,
		},
		"the token says so of no address": {
			map[string]any{"email_verified": true}, map[string]any{"email": admins}, "7", admins,
		},
		"the token says so of no address, and the other does not": {
			map[string]any{"email_verified": true}, map[string]any{"email": admins, "email_verified": false}, "7", admins,
		},
		"the token names it and says so": {
			map[string]any{"email": own, "email_verified": true}, map[string]any{"email": admins, "email_verified": false}, own, own,
		},
		"the other names it and says so": {
			map[string]any{"email_verified": false}, map[string]any{"email": own, "email_verified": "true"}, own, own,
		},
	} {
		config := company()
		config.Claims, config.UserInfo = one.token, one.userinfo
		config.Claims["sub"], config.UserInfo["sub"] = "7", "7"
		issuer, asks := serve(t, config)
		person := check.Must[signin.Person](t)(signIn(t, issuer, asks))
		check.Equal(t, what, person, signin.Person{Subject: "7", Username: one.username, StandIn: true, Email: one.email})
		check.True(t, "both were asked", askedForMore(issuer))
	}
}

func FuzzWhateverIsSaidBesidesAToken(f *testing.F) {
	asks := open(f, oidc.Settings{Issuer: "https://id.example.net", ClientID: "netboot", Redirect: redirect, RolesByGroup: true})
	f.Add([]byte(`{"name": "Farah"}`), []byte(`{"sub": "7", "name": "no", "email": "a@b", "email_verified": true, "groups": ["staff"]}`))
	f.Add([]byte(`{"email": "admin@b"}`), []byte(`{"sub": "7", "email": "a@b", "email_verified": true}`))
	f.Add([]byte(`{"email": "", "email_verified": true, "groups": []}`), []byte(`{"sub": "7", "email": "admin@b", "groups": "admins"}`))
	f.Add([]byte(`{"groups": null}`), []byte(`{"sub": "8", "groups": ["admins"]}`))
	f.Add([]byte(`{"name": 7}`), []byte(`{"sub": 7}`))
	f.Fuzz(func(t *testing.T, token, answer []byte) {
		var said map[string]any
		if json.Unmarshal(token, &said) != nil || said == nil {
			return
		}
		said["sub"] = "7"
		alone := asks.PersonOf(said)
		person, err := asks.PersonWith(said, answer)
		if err != nil {
			return // Nobody signs in.
		}
		var more map[string]any
		check.OK(t, json.Unmarshal(answer, &more))
		other := asks.PersonOf(more)
		if other.Subject != "7" {
			check.Equal(t, "who they are", person, alone)
			return
		}
		check.Equal(t, "the subject", person.Subject, "7")
		check.True(t, "the username is one of the two", person.Username == alone.Username || person.Username == other.Username)
		check.True(t, "the token’s name is first", person.FullName == alone.FullName || alone.FullName == "" && person.FullName == other.FullName)
		check.True(t, "the token’s address is first", person.Email == alone.Email || alone.Email == "" && person.Email == other.Email)
		check.True(t, "the token’s groups are first", reflect.DeepEqual(person.Groups, alone.Groups) ||
			alone.Groups == nil && reflect.DeepEqual(person.Groups, other.Groups))
	})
}
