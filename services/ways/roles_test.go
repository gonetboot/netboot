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
	"strings"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport/check"
)

func gives(otherwise models.Role, pairs ...any) settings.Roles {
	roles := settings.Roles{Otherwise: otherwise}
	for i := 0; i < len(pairs); i += 2 {
		roles.ByGroup = append(roles.ByGroup, settings.GroupRole{Group: pairs[i].(string), Role: pairs[i+1].(models.Role)}) //nolint:forcetypeassert // written below
	}
	return roles
}

func TestWhatGroupsMakeOfSomebody(t *testing.T) {
	t.Parallel()
	const viewer, operator, admin = models.RoleViewer, models.RoleOperator, models.RoleAdmin
	company := gives(0, "netboot-admins", admin, "Ops", operator, "Prüfer", viewer)
	open := gives(operator, "netboot-admins", admin, "interns", viewer)
	for name, one := range map[string]struct {
		roles  settings.Roles
		groups []string
		want   models.Role
	}{
		"one of them":                  {company, []string{"staff", "ops"}, operator},
		"the higher of two":            {company, []string{"OPS", "netboot-admins"}, admin},
		"whichever comes first":        {company, []string{"Netboot-Admins", "prüfer", "ops"}, admin},
		"in other capitals":            {company, []string{"PRÜFER"}, viewer},
		"none of them":                 {company, []string{"staff"}, 0},
		"no group at all":              {company, nil, 0},
		"everybody else":               {open, []string{"staff"}, operator},
		"nobody else, with less":       {open, []string{"interns"}, viewer},
		"no groups are set":            {gives(viewer), []string{"netboot-admins"}, viewer},
		"nothing is set":               {settings.Roles{}, []string{"", "netboot-admins"}, 0},
		"the beginning of a name":      {company, []string{"netboot", "netboot-admin", "op"}, 0},
		"more than a name":             {company, []string{"netboot-admins-not", "my netboot-admins", "/netboot-admins"}, 0},
		"a space too many":             {company, []string{"netboot-admins ", " ops", "ops\n", "ops\x00"}, 0},
		"all of it in one":             {company, []string{"netboot-admins,ops", "netboot-admins;ops", "netboot-admins=admin"}, 0},
		"a name that only looks alike": {company, []string{"netboot-adm\u0131ns", "netboot\u2010admins", "op\u017f", "\uff4f\uff50\uff53"}, 0},
		"nothing":                      {gives(0, "netboot-admins", admin), []string{""}, 0},
	} {
		check.Equal(t, name, ways.RoleOf(one.roles, one.groups, ways.Folded), one.want)
	}

	// Most programs take the sign for Kelvin for a k, and a long s for an s.
	kelvin := gives(0, "kiosk-admins", admin)
	check.Equal(t, "the group itself", ways.RoleOf(kelvin, []string{"KIOSK-Admins"}, ways.Folded), admin)
	for _, fake := range []string{"\u212aiosk-admins", "kio\u017fk-admins", "k\u0130osk-admins"} {
		check.True(t, "it is one of the letters to others: "+fake, strings.EqualFold(fake, "kiosk-admins") || strings.ToLower(fake) != fake)
		check.Equal(t, fake, ways.RoleOf(kelvin, []string{fake}, ways.Folded), models.Role(0))
	}
}

func TestAGroupOfADirectoryIsKnownByAllOfItsName(t *testing.T) {
	t.Parallel()
	const admins = "cn=netboot-admins,ou=groups,dc=example,dc=net"
	roles := gives(0, admins, models.RoleAdmin, `cn=Boot\, and more+ou=IT,dc=example,dc=net`, models.RoleOperator)
	for _, same := range []string{
		admins, "CN=netboot-admins,OU=groups,DC=example,DC=net", "cn=Netboot-Admins, ou=Groups, dc=EXAMPLE, dc=net", " cn = netboot-admins ,ou=groups,dc=example,dc=net",
	} {
		check.Equal(t, same, ways.RoleOf(roles, []string{same}, ways.CanonicalDN), models.RoleAdmin)
	}
	for _, same := range []string{`ou=it+cn=boot\, and more,dc=example,dc=net`, `CN=Boot\2C and more+OU=IT,DC=example,DC=net`} {
		check.Equal(t, same, ways.RoleOf(roles, []string{same}, ways.CanonicalDN), models.RoleOperator)
	}
	// Two ways to write one group, which only the settings of a server from elsewhere can have.
	twice := gives(0, admins, models.RoleOperator, "CN=netboot-admins, OU=groups, DC=example, DC=net", models.RoleViewer)
	check.Equal(t, "the more of the two", ways.RoleOf(twice, []string{admins}, ways.CanonicalDN), models.RoleOperator)
	// What is no name of a group is not the same as everything else that is none.
	none := gives(0, "netboot-admins", models.RoleAdmin, "", models.RoleAdmin)
	for _, other := range []string{"staff", "", "netboot-admins"} {
		check.Equal(t, "for what is no name: "+other, ways.RoleOf(none, []string{other}, ways.CanonicalDN), models.Role(0))
	}
	for _, other := range []string{
		"", " ", "netboot-admins", "cn=netboot-admins", "cn=netboot-admins,dc=example,dc=net",
		"cn=netboot-admins,ou=people,dc=example,dc=net",           // where somebody may make groups of their own
		"cn=netboot-admins,ou=groups,dc=example,dc=net,dc=evil",   // below somebody else
		"cn=x,cn=netboot-admins,ou=groups,dc=example,dc=net",      // something in the group
		`cn=netboot-admins\,ou\=groups\,dc\=example\,dc\=net`,     // one name that has all of it in it
		`cn=netboot-admins\,ou=groups,dc=example,dc=net`,          // and one that has some of it
		`cn="netboot-admins",ou=groups,dc=example,dc=net`,         // as it was written once, which means another today
		"ou=netboot-admins,cn=groups,dc=example,dc=net",           // the same words in other places
		"cn=netboot-admins;ou=groups,dc=example,dc=net,",          // no name at all
		"cn=netboot-admins,ou=groups,dc=example,dc=net\x00,dc=no", // which some take to be over
		"cn=netboot-admin\u017f,ou=groups,dc=example,dc=net",
	} {
		check.Equal(t, other, ways.RoleOf(roles, []string{other}, ways.CanonicalDN), models.Role(0))
	}
}
