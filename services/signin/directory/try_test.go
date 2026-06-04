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

package directory_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/directory"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/ldapserver"
)

// The steps, as they are before anything is tried.
var ahead = signin.Trial{
	{Name: "reach", State: signin.NotReached, Title: "The directory"},
	{Name: "bind", State: signin.NotReached, Title: "The bind account"},
	{Name: "person", State: signin.NotReached, Title: "The person"},
	{Name: "password", State: signin.NotReached, Title: "Their password"},
	{Name: "groups", State: signin.NotReached, Title: "Which groups they are in"},
}

// after is a trial of which this much has happened.
func after(steps signin.Trial, happened ...signin.Step) signin.Trial {
	trial := append(signin.Trial{}, steps...)
	for i, step := range happened {
		step.Name = trial[i].Name
		trial[i] = step
	}
	return trial
}

func passed(title, detail string) signin.Step {
	return signin.Step{State: signin.Passed, Title: title, Detail: detail}
}

func failed(title, detail string) signin.Step {
	return signin.Step{State: signin.Failed, Title: title, Detail: detail}
}

var (
	reached  = passed("Reached 127.0.0.1", "")
	takesUs  = passed("It takes the bind account", "")
	hasFarah = passed("Found Farah N.", farahDN)
)

func TestATrialGoesTheWayOfASignIn(t *testing.T) {
	t.Parallel()
	server, d := serve(t, company())
	trial, person := d.Try(t.Context(), "farah", farahPW)
	check.Equal(t, "the steps", trial,
		after(ahead, reached, takesUs, hasFarah, passed("The password is right", ""), passed("In netboot-operators", "")))
	check.Equal(t, "who they are", person, check.Must[signin.Person](t)(d.SignIn(t.Context(), "farah", farahPW)))
	asked := server.Asked()
	check.Equal(t, "what each of the two asked", asked[:3], asked[3:])

	trial, person = d.Try(t.Context(), "farah", "wrong")
	check.Equal(t, "with a wrong password", trial, after(ahead, reached, takesUs, hasFarah,
		failed("It would not take that password", "LDAP result 49: invalid credentials")))
	check.Equal(t, "who they are all the same", person.Username, "farah")
}

func TestATrialNeedsNoPasswordAndNoName(t *testing.T) {
	t.Parallel()
	server, d := serve(t, company())
	trial, person := d.Try(t.Context(), "farah", "")
	check.Equal(t, "without a password", trial,
		after(append(ahead[:3:3], ahead[4]), reached, takesUs, hasFarah, passed("In netboot-operators", "")))
	check.Equal(t, "their groups", person.Groups, []string{operators})
	check.Equal(t, "what was asked", server.Asked(), []string{"bind " + account, "search " + people})

	trial, _ = d.Try(t.Context(), "", "")
	check.Equal(t, "without a name", trial, after(ahead[:3], reached, takesUs))
}

func TestATrialSaysWhereItEndedAndWhy(t *testing.T) {
	t.Parallel()
	const filter = "(&(objectClass=person)(|(sAMAccountName=%s)(userPrincipalName=%s)(uid=%s)))"
	for what, one := range map[string]struct {
		config func(*ldapserver.Config)
		change func(*directory.Settings)
		name   string
		want   []signin.Step
	}{
		"it does not take the bind account": {
			change: func(s *directory.Settings) { s.BindPassword = "old" },
			want:   []signin.Step{reached, failed("It does not take the bind account", "LDAP result 49: invalid credentials")},
		},
		"it wants to be asked over TLS, and is a domain controller": {
			config: func(c *ldapserver.Config) {
				c.Instead = func(string) (ldapserver.Result, bool) {
					return ldapserver.Result{Code: 8, Message: "BindSimple: Transport encryption required."}, true
				}
			},
			want: []signin.Step{reached, failed("It only takes passwords that are encrypted", "LDAP result 8: strong auth required, BindSimple: Transport encryption required.")},
		},
		"it wants to be asked over TLS, and lets anybody look": {
			config: func(c *ldapserver.Config) {
				c.AnybodyLooks = true
				c.Instead = func(request string) (ldapserver.Result, bool) {
					return ldapserver.Result{Code: 13, Message: "confidentiality required"}, strings.HasPrefix(request, "bind ")
				}
			},
			change: func(s *directory.Settings) { s.BindAccount = "" },
			want: []signin.Step{
				reached, passed("There is no bind account, so it has to let anybody look", ""), hasFarah,
				failed("It only takes passwords that are encrypted", "LDAP result 13: confidentiality required, confidentiality required"),
			},
		},
		"nobody has the name": {
			name: "(nobody)",
			want: []signin.Step{reached, takesUs, failed("Nobody there has that name", strings.ReplaceAll(filter, "%s", `\28nobody\29`))},
		},
		"several have the name": {
			config: func(c *ldapserver.Config) { c.Entries = append(c.Entries, c.Entries[1]) },
			want:   []signin.Step{reached, takesUs, failed("More than one person there has that name", strings.ReplaceAll(filter, "%s", "farah"))},
		},
		"there is no such base": {
			change: func(s *directory.Settings) { s.Base = "dc=example,dc=com" },
			want:   []signin.Step{reached, takesUs, failed("It does not look for them", "LDAP result 32: no such object")},
		},
		"it wants to know who looks": {
			change: func(s *directory.Settings) { s.BindAccount = "" },
			want: []signin.Step{
				reached, passed("There is no bind account, so it has to let anybody look", ""),
				failed("It does not look for them", "LDAP result 1: operations error, 000004DC: LdapErr: DSID-0C090A5A, comment: "+
					"In order to perform this operation a successful bind must be completed on the connection., data 0, v4563"),
			},
		},
		"it does not know how to encrypt": {
			change: func(s *directory.Settings) { s.StartTLS = true },
			want:   []signin.Step{failed("127.0.0.1 does not encrypt as it should", "LDAP result 2: protocol error, unsupported extended operation")},
		},
		"its certificate is not trusted": {
			config: func(c *ldapserver.Config) { c.Encrypted = true },
			want: []signin.Step{failed("127.0.0.1 shows a certificate that is not trusted",
				"tls: failed to verify certificate: x509: certificate signed by unknown authority")},
		},
		"it hangs up": {
			change: func(s *directory.Settings) { s.Address = ldapserver.Say(t, []byte{}) },
			want:   []signin.Step{reached, failed("It does not take the bind account", "unable to read LDAP response packet: EOF")},
		},
		"it answers with nonsense": {
			change: func(s *directory.Settings) { s.Address = ldapserver.Say(t, []byte("\x30\x05\x02\x01\x01\x61\x00")) },
			want:   []signin.Step{reached, failed("It does not take the bind account", "invalid packet format")},
		},
	} {
		config := company()
		if one.config != nil {
			one.config(&config)
		}
		s := settings(ldapserver.Start(t, config))
		if one.change != nil {
			one.change(&s)
		}
		name := one.name
		if name == "" {
			name = "farah"
		}
		trial, _ := open(t, s).Try(t.Context(), name, farahPW)
		if last := one.want[len(one.want)-1]; strings.Contains(last.Detail, "x509: ") {
			trial[0].Detail = last.Detail // It is worded differently on each system.
		}
		check.Equal(t, what, trial, after(ahead, one.want...))
	}
}

func TestATrialSaysInWordsWhatActiveDirectorySaysInCodes(t *testing.T) {
	t.Parallel()
	for code, means := range map[string]string{
		"525": "525, nobody has that name",
		"52e": "52e, the password is wrong",
		"530": "530, they can’t sign in at this time",
		"531": "531, they can’t sign in from here",
		"532": "532, the password has expired",
		"533": "533, the account is disabled",
		"701": "701, the account has expired",
		"773": "773, the password has to be changed first",
		"775": "775, the account is locked",
		"999": "invalid credentials, 80090308: LdapErr: DSID-0C090447, comment: AcceptSecurityContext error, data 999, v4563",
	} {
		_, d := serve(t, activeDirectory(code))
		trial, _ := d.Try(t.Context(), "farah", farahPW)
		check.Equal(t, code, trial,
			after(ahead, reached, takesUs, hasFarah, failed("It would not take that password", "LDAP result 49: "+means)))
	}
}

func TestATrialOfADirectoryThatIsGone(t *testing.T) {
	t.Parallel()
	silent := ldapserver.Say(t, nil)
	port := check.Must[*url.URL](t)(url.Parse(silent)).Port()
	s := directory.Settings{Address: strings.Replace(silent, "ldap:", "ldaps:", 1), Base: people}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	trial, _ := open(t, s).Try(ctx, "", "")
	check.Equal(t, "it says nothing", trial,
		after(ahead[:3], failed("127.0.0.1 does not answer", "Nothing came back on port "+port+" in 10 seconds")))

	s.Address = "ldap://127.0.0.1:1"
	trial, _ = open(t, s).Try(t.Context(), "", "")
	check.Equal(t, "it is not there", trial,
		after(ahead[:3], failed("127.0.0.1 does not answer", "dial tcp 127.0.0.1:1: connect: connection refused")))
}

func TestATrialNamesTheGroups(t *testing.T) {
	t.Parallel()
	group := func(name string) string { return "cn=" + name + ",ou=groups,dc=example,dc=net" }
	for _, one := range []struct {
		groups        []string
		title, detail string
	}{
		{nil, "In no group", "The directory has no memberOf for them"},
		{[]string{group("staff"), group(`R\2C D`), "written oddly"}, "In staff, R, D, written oddly", ""},
		{[]string{group("a"), group("b"), group("c"), group("d")}, "In 4 groups", "a, b, c, d"},
	} {
		config := company()
		config.Entries[1].Hidden = values{"memberOf": one.groups}
		_, d := serve(t, config)
		trial, person := d.Try(t.Context(), "farah", "")
		check.Equal(t, "the last step", trial[3],
			signin.Step{Name: "groups", State: signin.Passed, Title: one.title, Detail: one.detail})
		check.Equal(t, "how many there are", len(person.Groups), len(one.groups))
	}
}
