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

package directory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-ldap/ldap/v3"

	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// Try goes the way of SignIn and says how far it came. Without a password it leaves that step
// out, and without a name it only sees whether the directory takes the bind account. What it
// says is for an admin: whoever signs in is told less.
func (d *Directory) Try(ctx context.Context, name, password string) (signin.Trial, signin.Person) {
	steps := []signin.Step{
		{Name: "reach", Title: "The directory"},
		{Name: "bind", Title: "The bind account"},
		{Name: "person", Title: "The person"},
	}
	if name != "" && password != "" {
		steps = append(steps, signin.Step{Name: "password", Title: "Their password"})
	}
	if name != "" {
		steps = append(steps, signin.Step{Name: "groups", Title: "Which groups they are in"})
	}
	trial := signin.NewTrial(steps...)
	return trial, d.try(ctx, trial, name, password)
}

func (d *Directory) try(ctx context.Context, trial signin.Trial, name, password string) (person signin.Person) {
	ctx, cancel := context.WithTimeout(ctx, d.wait)
	defer cancel()

	conn, err := d.reach(ctx)
	if err != nil {
		trial.Fail(ask.Unreached(d.host, err), d.answered(err))
		return person
	}
	defer conn.end()
	trial.Pass("Reached "+d.host, "")

	if err := conn.introduce(); err != nil {
		trial.Fail(refused(err, "It does not take the bind account"), d.said(err, d.password))
		return person
	}
	if d.account == "" {
		trial.Pass("There is no bind account, so it has to let anybody look", "")
	} else {
		trial.Pass("It takes the bind account", "")
	}
	if name == "" {
		return person
	}

	entry, err := conn.find(name)
	switch {
	case errors.Is(err, errNobody):
		trial.Fail("Nobody there has that name", d.finds(name))
		return person
	case errors.Is(err, errSeveral):
		trial.Fail("More than one person there has that name", d.finds(name))
		return person
	case err != nil:
		trial.Fail("It does not look for them", d.answered(err))
		return person
	}
	person = d.person(entry, name)
	trial.Pass("Found "+cmp.Or(person.FullName, person.Username), entry.DN)

	if password != "" {
		if err := conn.bind(entry.DN, password); err != nil {
			trial.Fail(refused(err, "It would not take that password"), d.said(err, password))
			return person
		}
		trial.Pass("The password is right", "")
	}
	trial.Pass(in(person.Groups))
	return person
}

// OnlyEncrypted is where a trial ends at a directory that sees a password and does not look
// whether it is right, because anybody on the way could have read it as well.
const OnlyEncrypted = "It only takes passwords that are encrypted"

// refused is why a directory did not let somebody in, which can have nothing to do with their
// password.
func refused(err error, otherwise string) string {
	if ldap.IsErrorAnyOf(err, ldap.LDAPResultStrongAuthRequired, ldap.LDAPResultConfidentialityRequired) {
		return OnlyEncrypted
	}
	return otherwise
}

// in says which groups somebody is in, by their short names.
func in(groups []string) (title, detail string) {
	names := make([]string, len(groups))
	for i, group := range groups {
		names[i] = called(group)
	}
	switch list := strings.Join(names, ", "); {
	case len(names) == 0:
		return "In no group", "The directory has no memberOf for them"
	case len(names) > 3:
		return fmt.Sprintf("In %d groups", len(names)), ask.Cut(list)
	default:
		return "In " + list, ""
	}
}

// called is the short name of a group or a person: what comes first in a distinguished name.
func called(dn string) string {
	if name, err := ldap.ParseDN(dn); err == nil && len(name.RDNs) > 0 {
		return name.RDNs[0].Attributes[0].Value
	}
	return dn
}
