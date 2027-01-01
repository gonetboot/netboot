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

package saml

import (
	"slices"
	"strings"

	"github.com/crewjam/saml"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
)

// What providers call the attributes that say who somebody is, for when the settings do not:
// by the names of a directory, by their numbers, and the way Microsoft does.
var (
	usernames = []string{
		"uid", "urn:oid:0.9.2342.19200300.100.1.1", "sAMAccountName", "preferred_username", "username", "userName",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/upn",
	}
	emails = []string{
		"mail", "email", "emailAddress", "urn:oid:0.9.2342.19200300.100.1.3",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress",
	}
	fullNames = []string{
		"displayName", "name", "cn", "urn:oid:2.16.840.1.113730.3.1.241", "urn:oid:2.5.4.3",
		// Entra ID has the account's name in the second of these.
		"http://schemas.microsoft.com/identity/claims/displayname",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name",
	}
	groups = []string{
		"groups", "group", "memberOf", "isMemberOf", "urn:oid:1.3.6.1.4.1.5923.1.5.1.1",
		"http://schemas.xmlsoap.org/claims/Group", "http://schemas.microsoft.com/ws/2008/06/identity/claims/groups",
	}
)

// person is who an assertion is about. A name that lasts only until the next sign-in is no
// name: with it, somebody would get a new account each time.
func (p *Provider) person(assertion *saml.Assertion) (signin.Person, error) {
	said := attributes{}
	for _, statement := range assertion.AttributeStatements {
		for _, one := range statement.Attributes {
			said.add(one)
		}
	}
	name := assertion.Subject.NameID
	lasts := strings.TrimSpace(name.Value)
	if name.Format == string(saml.TransientNameIDFormat) {
		lasts = ""
	}
	person := signin.Person{
		Username: said.first(p.username, usernames),
		FullName: said.first(p.fullName, fullNames),
		Email:    said.first(p.email, emails),
		Groups:   said.every(p.groups, groups),
	}
	if person.Username == "" {
		person.Username, person.StandIn = lasts, true
	}
	if person.Subject = lasts; lasts == "" {
		person.Subject = person.Username
	}
	if person.Subject == "" {
		return signin.Person{}, apierr.Unavailable("%s calls you by another name each time you sign in. "+
			"It has to send your username as well, or a name that stays.", p.host)
	}
	return person, nil
}

// attributes are what an assertion says about somebody, by both the names that each can have.
type attributes map[string][]string

func (a attributes) add(one saml.Attribute) {
	for _, name := range []string{one.Name, one.FriendlyName} {
		for _, value := range one.Values {
			if text := strings.TrimSpace(value.Value); text != "" {
				a[name] = append(a[name], text)
			}
		}
	}
}

// first is what the attribute of that name says, or if no name is set, the first of the usual
// ones that says something.
func (a attributes) first(set string, usual []string) string {
	for _, name := range named(set, usual) {
		if len(a[name]) > 0 {
			return a[name][0]
		}
	}
	return ""
}

// every is all that the attribute of that name says, or if no name is set, all of the usual
// ones together. One attribute can be there twice, by each of its names.
func (a attributes) every(set string, usual []string) (all []string) {
	for _, name := range named(set, usual) {
		all = append(all, a[name]...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

func named(set string, usual []string) []string {
	if set = strings.TrimSpace(set); set != "" {
		return []string{set}
	}
	return usual
}
