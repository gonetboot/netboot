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

package ways

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-ldap/ldap/v3"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
)

// outsider is somebody whom a provider has vouched for, with what their groups make of them.
func (s *Service) outsider(source models.Source, who signin.Person, roles settings.Roles) accounts.Outsider {
	canonical := folded
	if source == models.SourceDirectory {
		canonical = canonicalDN
	}
	is := accounts.Outsider{
		Source: source, Provider: who.Provider, Subject: who.Subject, Username: who.Username, StandIn: who.StandIn,
		FullName: who.FullName, Email: who.Email, Role: roleOf(roles, who.Groups, canonical),
	}
	if !is.Role.Valid() {
		// An admin sees from this which names the provider has for the groups.
		s.log.Info("somebody is in no group that has a role here", "with", source, "groups", few(who.Groups))
	}
	return is
}

// roleOf is what somebody's groups make of them: the most that any of them has. Whoever is in
// none of the groups that have a role is everybody else.
func roleOf(roles settings.Roles, groups []string, canonical func(string) string) models.Role {
	by := map[string]models.Role{}
	for _, one := range roles.ByGroup {
		name := canonical(one.Group)
		by[name] = max(by[name], one.Role)
	}
	delete(by, "") // which is the name of nothing
	var role models.Role
	for _, group := range groups {
		role = max(role, by[canonical(group)])
	}
	if role.Valid() {
		return role
	}
	return roles.Otherwise
}

// folded is a name without its capitals, because providers differ in how they write one.
//
// Two letters outside of ASCII have a small letter that is in it: the sign for Kelvin is a k to
// most programs. They are left as they are, or somebody could make a group whose name only looks
// like that of the admins.
func folded(name string) string {
	return strings.Map(func(r rune) rune {
		small := unicode.ToLower(r)
		if small < utf8.RuneSelf && r >= utf8.RuneSelf {
			return r
		}
		return small
	}, name)
}

// canonicalDN is the distinguished name of a group in a directory, written the one way: capitals
// and spaces around its signs mean nothing in it. It is nothing for what is not such a name.
func canonicalDN(name string) string {
	dn, err := ldap.ParseDN(name)
	if err != nil || len(dn.RDNs) == 0 {
		return ""
	}
	parts := make([]string, len(dn.RDNs))
	for i, one := range dn.RDNs {
		pairs := make([]string, len(one.Attributes))
		for j, pair := range one.Attributes {
			pairs[j] = fmt.Sprintf("%q=%q", folded(pair.Type), folded(pair.Value))
		}
		slices.Sort(pairs)
		parts[i] = strings.Join(pairs, "+")
	}
	return strings.Join(parts, ",")
}

// few is as much of some groups as anybody reads.
func few(groups []string) []string {
	const most, longest = 20, 200
	some := make([]string, 0, most)
	for _, group := range groups[:min(len(groups), most)] {
		letters := []rune(group)
		some = append(some, string(letters[:min(len(letters), longest)]))
	}
	return some
}
