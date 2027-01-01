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

package saml_test

import (
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/saml"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

const (
	transient = "urn:oasis:names:tc:SAML:2.0:nameid-format:transient"
	microsoft = "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/"
)

func TestWhoSomebodyIsComesFromTheAttributesThereAre(t *testing.T) {
	t.Parallel()
	provider, _ := serve(t, samlidp.Config{})
	said := func(name string, values ...string) samlidp.Attribute {
		return samlidp.Attribute{Name: name, Values: values}
	}
	for what, one := range map[string]struct {
		settings   saml.Settings // the attributes to read, if not the usual ones
		format     string
		attributes []samlidp.Attribute
		want       signin.Person
	}{
		"nothing but a name": {want: signin.Person{Subject: "7", Username: "7", StandIn: true}},
		"by their numbers": {
			attributes: []samlidp.Attribute{
				said("urn:oid:0.9.2342.19200300.100.1.1", "farah"), said("urn:oid:0.9.2342.19200300.100.1.3", "farah@example.net"),
				said("urn:oid:2.16.840.1.113730.3.1.241", "Farah"), said("urn:oid:1.3.6.1.4.1.5923.1.5.1.1", "staff"),
			},
			want: signin.Person{Subject: "7", Username: "farah", Email: "farah@example.net", FullName: "Farah", Groups: []string{"staff"}},
		},
		"the way Microsoft does": {
			attributes: []samlidp.Attribute{
				said(microsoft+"upn", "farah@corp.example.net"), said(microsoft+"emailaddress", "farah@example.net"), said(microsoft+"name", "farah@corp.example.net"),
				said("http://schemas.microsoft.com/identity/claims/displayname", "Farah"),
				said("http://schemas.microsoft.com/ws/2008/06/identity/claims/groups", "9f2c", "11aa"),
			},
			want: signin.Person{Subject: "7", Username: "farah@corp.example.net", Email: "farah@example.net", FullName: "Farah", Groups: []string{"11aa", "9f2c"}},
		},
		"by both of their names": {
			attributes: []samlidp.Attribute{{Name: "urn:oid:1.3.6.1.4.1.5923.1.5.1.1", Friendly: "isMemberOf", Values: []string{"b", "a", "b"}}},
			want:       signin.Person{Subject: "7", Username: "7", StandIn: true, Groups: []string{"a", "b"}},
		},
		"by their short names only": {
			settings:   saml.Settings{Username: "login"},
			attributes: []samlidp.Attribute{{Name: "urn:id:1", Friendly: "mail", Values: []string{"farah@example.net"}}, {Name: "urn:id:2", Friendly: "login", Values: []string{"farah"}}},
			want:       signin.Person{Subject: "7", Username: "farah", Email: "farah@example.net"},
		},
		"groups by several names": {
			attributes: []samlidp.Attribute{said("groups", "a"), said("memberOf", "b"), said("groups", "c")},
			want:       signin.Person{Subject: "7", Username: "7", StandIn: true, Groups: []string{"a", "b", "c"}},
		},
		"blanks": {
			attributes: []samlidp.Attribute{said("uid", "", " \n"), said("username", " farah "), said("groups", "", "a")},
			want:       signin.Person{Subject: "7", Username: "farah", Groups: []string{"a"}},
		},
		"attributes of one's own": {
			settings:   saml.Settings{Username: " login ", Email: "contact", FullName: "called", Groups: "roles"},
			attributes: []samlidp.Attribute{said("login", "farah"), said("contact", "farah@example.net"), said("called", "Farah"), said("roles", "admins"), said("groups", "no")},
			want:       signin.Person{Subject: "7", Username: "farah", Email: "farah@example.net", FullName: "Farah", Groups: []string{"admins"}},
		},
		"attributes of one's own that are not there": {
			settings:   saml.Settings{Username: "login", Email: "contact", FullName: "called", Groups: "roles"},
			attributes: []samlidp.Attribute{said("uid", "no"), said("mail", "no"), said("displayName", "no"), said("groups", "no")},
			want:       signin.Person{Subject: "7", Username: "7", StandIn: true},
		},
		"another name each time": {
			format:     transient,
			attributes: []samlidp.Attribute{said("uid", "farah")},
			want:       signin.Person{Subject: "farah", Username: "farah"},
		},
	} {
		one.settings.MetadataAddress = provider.URL
		person := check.Must[signin.Person](t)(signIn(t, provider, open(t, one.settings), func(a *samlidp.Answer) {
			a.NameID, a.Attributes = "7", one.attributes
			if one.format != "" {
				a.Format = one.format
			}
		}))
		check.Equal(t, what, person, one.want)
	}
}

func TestANameThatChangesEachTimeIsNoName(t *testing.T) {
	t.Parallel()
	provider, sends := serve(t, samlidp.Config{})
	_, err := signIn(t, provider, sends, func(a *samlidp.Answer) { a.Format, a.Attributes = transient, nil })
	check.Code(t, err, apierr.CodeUnavailable)
	check.Contains(t, apierr.Message(err), "calls you by another name each time you sign in. It has to send your username as well, or a name that stays.")
}
