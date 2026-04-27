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

// Command providers is a company whose people have no password of this server: a directory, an
// OpenID Connect issuer and a SAML identity provider, on this computer alone. The tests in a
// browser sign in with them, and so can whoever wants to see what that is like. It is no part
// of a release.
//
//	go run ./testsupport/providers http://127.0.0.1:8080
//
// That is the server which they sign people in for, as a browser reaches it. What it has to be
// set up with is written out as JSON, by the names of the settings. All of them are there until
// there is nothing more to read on the standard input.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"sync"
	"testing"

	"github.com/gonetboot/netboot/testsupport/ldapserver"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

const (
	base     = "dc=example,dc=net"
	account  = "cn=netboot,ou=service," + base
	bindPW   = "looks people up"
	secret   = "what the issuer gave us"
	password = "correct horse battery" // which is everybody's in the directory
)

// person is somebody who works there.
type person struct {
	Name, Full string
	groups     []string
}

// Gustav works there and may not use Netboot. Alice looks after it, and is not the one who made
// the first account of the server by that name.
var people = []person{
	{"farah", "Farah Nasser", []string{"netboot-operators", "staff"}},
	{"kwame", "Kwame Mensah", []string{"netboot-operators", "staff"}},
	{"imani", "Imani Okoro", []string{"netboot-operators", "staff"}},
	{"hana", "Hana Sato", []string{"netboot-admins", "staff"}},
	{"alice", "Alice Lindqvist", []string{"netboot-admins", "staff"}},
	{"gustav", "Gustav Lind", []string{"staff"}},
}

func (p person) mail() string { return p.Name + "@example.net" }

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "Say which server they sign people in for: providers http://127.0.0.1:8080")
		os.Exit(2)
	}
	server := os.Args[1]
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"directory": directory(), "oidc": issuer(server), "saml": identity(server)})
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func directory() map[string]string {
	group := func(name string) string { return "cn=" + name + ",ou=groups," + base }
	entries := []ldapserver.Entry{{DN: account, Password: bindPW}}
	for _, p := range people {
		var in []string
		for _, name := range p.groups {
			in = append(in, group(name))
		}
		entries = append(entries, ldapserver.Entry{
			DN: "cn=" + p.Full + ",ou=people," + base, Password: password,
			Attributes: map[string][]string{"objectClass": {"person"}, "uid": {p.Name}, "displayName": {p.Full}, "mail": {p.mail()}},
			Hidden:     map[string][]string{"entryUUID": {p.Name}, "memberOf": in},
		})
	}
	return map[string]string{
		"directory_url": ldapserver.Start(lasting{}, ldapserver.Config{Entries: entries}).Address(), "directory_base_dn": "ou=people," + base,
		"directory_bind_dn": account, "directory_bind_password": bindPW,
		"directory_group_roles": group("netboot-admins") + "=admin\n" + group("netboot-operators") + "=operator",
	}
}

// Both of these are at localhost, which to a browser is another site than 127.0.0.1. Whoever
// comes back from there brings no cookie that is only for people who were here all along.
const elsewhere = "localhost"

func issuer(server string) map[string]string {
	var who sync.Map // is signing in, by what the token will repeat
	there := oidcissuer.Start(lasting{}, oidcissuer.Config{
		ClientID: "netboot", Secret: secret, Redirect: server + "/api/v1/sso/oidc/callback", Host: elsewhere,
		Instead: func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != "/authorize" {
				return false
			}
			comes, known := asks(w, r)
			who.Store(r.URL.Query().Get("nonce"), comes)
			return !known
		},
		Token: func(_, claims map[string]any) {
			if comes, known := who.LoadAndDelete(claims["nonce"]); known {
				p, _ := comes.(person)
				maps.Copy(claims, map[string]any{"sub": p.Name, "preferred_username": p.Name, "name": p.Full, "email": p.mail(), "groups": p.groups})
			}
		},
	})
	return map[string]string{
		"oidc_issuer": there.URL, "oidc_client_id": "netboot", "oidc_client_secret": secret,
		"oidc_name": "Sign in with Example ID", "oidc_group_roles": "netboot-admins=admin\nnetboot-operators=operator",
	}
}

func identity(server string) map[string]string {
	var there *samlidp.Provider
	there = samlidp.Start(lasting{}, samlidp.Config{Host: elsewhere, Instead: func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/sso" {
			return false
		}
		comes, known := asks(w, r)
		if !known {
			return true
		}
		there.Know(lasting{}, metadata(r.Context(), server))
		says := there.Visit(lasting{}, "http://"+r.Host+r.URL.String(), func(a *samlidp.Answer) {
			a.NameID = comes.Name
			for i, values := range [][]string{{comes.Name}, {comes.Full}, {comes.mail()}, comes.groups} {
				a.Attributes[i].Values = values
			}
		})
		show(w, "back", struct {
			To   string
			Says url.Values
		}{server + "/api/v1/sso/saml/callback", says})
		return true
	}})
	return map[string]string{
		"saml_metadata_url": there.URL, "saml_name": "SAML at Example ID", "saml_group_roles": "netboot-admins=admin\nnetboot-operators=operator",
	}
}

// metadata is what the server says of itself. It is asked each time, because it may have made
// another key since.
func metadata(ctx context.Context, server string) []byte {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server+"/api/v1/sso/saml/metadata", nil)
	if err != nil {
		panic(err)
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		panic(err)
	}
	defer func() { _ = answer.Body.Close() }()
	document, _ := io.ReadAll(answer.Body)
	return document
}

// asks finds out who has come. Here they are believed, and only have to press their name.
func asks(w http.ResponseWriter, r *http.Request) (person, bool) {
	for _, p := range people {
		if r.URL.Query().Get("as") == p.Name {
			return p, true
		}
	}
	show(w, "who", struct {
		At     string
		People []person
	}{r.URL.String(), people})
	return person{}, false
}

var pages = template.Must(template.New("").Parse(`
{{define "who"}}<!doctype html>
<html lang="en"><title>Example ID</title>
<h1>Who are you?</h1>
{{range .People}}<p><a href="{{$.At}}&amp;as={{.Name}}">{{.Full}}</a></p>
{{end}}</html>{{end}}

{{define "back"}}<!doctype html>
<html lang="en"><title>Example ID</title>
<form method="post" action="{{.To}}">
{{range $name, $values := .Says}}{{range $values}}<input type="hidden" name="{{$name}}" value="{{.}}">
{{end}}{{end}}<button>Go on</button></form>
<script>document.forms[0].submit()</script></html>{{end}}
`))

func show(w http.ResponseWriter, page string, with any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pages.ExecuteTemplate(w, page, with); err != nil {
		panic(err)
	}
}

// lasting stands in for the test that each of them is otherwise there for, and is not over
// before the program is.
type lasting struct{ testing.TB }

func (lasting) Helper()                           {}
func (lasting) Cleanup(func())                    {}
func (lasting) Context() context.Context          { return context.Background() }
func (lasting) Fatalf(format string, args ...any) { panic(fmt.Sprintf(format, args...)) }
