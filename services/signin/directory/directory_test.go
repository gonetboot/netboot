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
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/directory"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/ldapserver"
)

const (
	people  = "ou=people,dc=example,dc=net"
	account = "cn=netboot,ou=service,dc=example,dc=net"
	bindPW  = "looks people up"
	farahDN = "cn=Farah Nasser," + people
	farahPW = "correct horse battery"
	benDN   = "CN=Ben Weiss," + people
	benPW   = "staple"

	operators = "cn=netboot-operators,ou=groups,dc=example,dc=net"
)

type values = map[string][]string

// company is a directory with somebody as OpenLDAP writes them down, and somebody as Active
// Directory does.
func company() ldapserver.Config {
	return ldapserver.Config{Entries: []ldapserver.Entry{
		{DN: account, Password: bindPW},
		{
			DN: farahDN, Password: farahPW,
			Attributes: values{
				"objectClass": {"top", "person", "inetOrgPerson"}, "uid": {"farah"}, "cn": {"Farah Nasser"},
				"displayName": {"Farah N."}, "mail": {"farah@example.net"},
			},
			Hidden: values{"entryUUID": {"5F0C2B1A-6e6b-103f-9d3c-c5b2d4a1e0f7"}, "memberOf": {operators}},
		},
		{
			DN: benDN, Password: benPW,
			Attributes: values{
				"objectClass": {"top", "person", "user"}, "sAMAccountName": {"BWeiss"}, "cn": {"Ben Weiss"},
				"userPrincipalName": {"ben@example.net"}, "uid": {"4711"},
				"objectGUID": {"\x33\x22\x11\x00\x55\x44\x77\x66\x88\x99\xaa\xbb\xcc\xdd\xee\xff"},
			},
		},
	}}
}

func settings(server *ldapserver.Server) directory.Settings {
	return directory.Settings{Address: server.Address(), Base: people, BindAccount: account, BindPassword: bindPW}
}

func open(t testing.TB, s directory.Settings) *directory.Directory {
	t.Helper()
	return check.Must[*directory.Directory](t)(directory.New(s))
}

// serve is a directory, and what asks it.
func serve(t testing.TB, config ldapserver.Config) (*ldapserver.Server, *directory.Directory) {
	t.Helper()
	server := ldapserver.Start(t, config)
	return server, open(t, settings(server))
}

func TestSomebodySignsInWithTheirDirectoryPassword(t *testing.T) {
	t.Parallel()
	server, d := serve(t, company())
	check.Equal(t, "asked before anybody signs in", server.Asked(), []string(nil))

	farah := check.Must[signin.Person](t)(d.SignIn(t.Context(), "farah", farahPW))
	check.Equal(t, "who they are", farah, signin.Person{
		Subject: "5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7", Username: "farah", FullName: "Farah N.",
		Email: "farah@example.net", Groups: []string{operators},
	})
	check.Equal(t, "what was asked", server.Asked(), []string{"bind " + account, "search " + people, "bind " + farahDN})

	for _, name := range []string{"BWeiss", "bweiss", "ben@example.net", "4711"} {
		ben := check.Must[signin.Person](t)(d.SignIn(t.Context(), name, benPW))
		check.Equal(t, "who "+name+" is", ben, signin.Person{
			Subject: "00112233-4455-6677-8899-aabbccddeeff", Username: "BWeiss", FullName: "Ben Weiss", Groups: []string{},
		})
	}
}

func TestAWrongPasswordAndANameThatNobodyHasLookTheSame(t *testing.T) {
	t.Parallel()
	_, d := serve(t, company())
	_, wrong := d.SignIn(t.Context(), "farah", "Correct horse battery")
	_, nobody := d.SignIn(t.Context(), "nobody", farahPW)
	_, another := d.SignIn(t.Context(), "farah", benPW)
	for _, err := range []error{wrong, nobody, another} {
		check.Code(t, err, apierr.CodeUnauthorized)
		said, _ := errors.AsType[*apierr.Error](err)
		check.Equal(t, "what they read", said.Message, "That name and that password don’t go together.")
	}
	check.Fails(t, nobody, "nobody has that name")

	// Nor does it take less to say so, which would tell them apart from far away.
	server, d := serve(t, company())
	_, err := d.SignIn(t.Context(), "nobody", farahPW)
	check.Code(t, err, apierr.CodeUnauthorized)
	asked := server.Asked()
	check.Equal(t, "how often it was asked", len(asked), 3)
	made := strings.TrimSuffix(strings.TrimPrefix(asked[2], "bind cn="), ","+people)
	check.True(t, "whom it was asked to let in then, who is nobody: "+asked[2], len(made) == 26)
}

func TestSomebodyIsFoundWithoutTheirPassword(t *testing.T) {
	t.Parallel()
	server, d := serve(t, company())
	farah := check.Must[signin.Person](t)(d.Find(t.Context(), "farah"))
	check.Equal(t, "who they are", farah, signin.Person{
		Subject: "5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7", Username: "farah", FullName: "Farah N.",
		Email: "farah@example.net", Groups: []string{operators},
	})
	check.Equal(t, "what was asked", server.Asked(), []string{"bind " + account, "search " + people})

	for _, name := range []string{"nobody", "", "f\x00", "*", strings.Repeat("a", 1025)} {
		_, err := d.Find(t.Context(), name)
		check.Code(t, err, apierr.CodeNotFound)
		check.Equal(t, "what is said", apierr.Message(err), "The directory knows nobody by that name.")
	}
	gone := open(t, directory.Settings{Address: "ldap://127.0.0.1:1", Base: people})
	_, err := gone.Find(t.Context(), "farah")
	check.Code(t, err, apierr.CodeUnavailable)
}

func TestADirectoryThatTakesAnEmptyPasswordIsNotAsked(t *testing.T) {
	t.Parallel()
	server, d := serve(t, company())
	for _, typed := range [][2]string{
		{"farah", ""}, {"", farahPW}, {"farah", "\x00"}, {"farah", farahPW + "\x00"}, {"farah\x00", farahPW},
		{"farah", strings.Repeat("a", 1025)}, {strings.Repeat("a", 1025), farahPW},
	} {
		_, err := d.SignIn(t.Context(), typed[0], typed[1])
		check.Code(t, err, apierr.CodeUnauthorized)
	}
	check.Equal(t, "what was asked", server.Asked(), []string(nil))
}

func TestATypedNameIsOnlyAName(t *testing.T) {
	t.Parallel()
	odd := `Ops (night)*\2a %s`
	config := company()
	config.Entries = append(config.Entries, ldapserver.Entry{
		DN: "cn=ops," + people, Password: benPW, Attributes: values{"objectClass": {"person"}, "uid": {odd}},
	})
	_, d := serve(t, config)
	check.Equal(t, "who has an odd name", check.Must[signin.Person](t)(d.SignIn(t.Context(), odd, benPW)).Username, odd)

	for _, name := range []string{
		"*", "f*", "*arah", "fara?", "farah)(uid=*", "*)(uid=*", "nobody)(|(uid=farah", "farah))(|(cn=*", ")(", "%s", "%s%s",
		`\66arah`, "farah,ou=people", "(uid=farah)", "&", "|",
	} {
		_, err := d.SignIn(t.Context(), name, farahPW)
		check.Fails(t, err, "nobody has that name")
		check.Code(t, err, apierr.CodeUnauthorized)
	}
}

func TestANameThatSeveralHaveSignsNobodyIn(t *testing.T) {
	t.Parallel()
	config := company()
	for _, one := range []string{"first", "second", "third"} {
		config.Entries = append(config.Entries, ldapserver.Entry{
			DN: "cn=" + one + "," + people, Password: "shared", Attributes: values{"objectClass": {"person"}, "uid": {"kiosk", "not-" + one}},
		})
	}
	_, d := serve(t, config)
	_, err := d.SignIn(t.Context(), "kiosk", "shared") // which stops at two of them
	check.Code(t, err, apierr.CodeUnavailable)
	check.Fails(t, err, "The directory knows more than one person by that name.")

	server, _ := serve(t, config)
	two := settings(server)
	two.Filter = "(&(uid=%s)(!(uid=not-third)))"
	_, err = open(t, two).SignIn(t.Context(), "kiosk", "shared")
	check.Fails(t, err, "more than one person")
}

func TestADirectoryThatCannotBeAskedIsNoWrongGuess(t *testing.T) {
	t.Parallel()
	// instead has one request end in another way.
	instead := func(prefix string, code int, message string) func(string) (ldapserver.Result, bool) {
		return func(request string) (ldapserver.Result, bool) {
			return ldapserver.Result{Code: code, Message: message}, strings.HasPrefix(request, prefix)
		}
	}
	for what, one := range map[string]struct {
		change  func(*directory.Settings)
		instead func(string) (ldapserver.Result, bool)
		says    string
	}{
		"nobody is there":            {change: func(s *directory.Settings) { s.Address = "ldap://127.0.0.1:1" }, says: "reach the directory: dial tcp"},
		"it speaks something else":   {change: func(s *directory.Settings) { s.Address = ldapserver.Say(t, []byte("HTTP/1.1 400\r\n\r\n")) }, says: "is not LDAP"},
		"the bind account is wrong":  {change: func(s *directory.Settings) { s.BindPassword = "old" }, says: "sign in with the bind account"},
		"the base is wrong":          {change: func(s *directory.Settings) { s.Base = "dc=example,dc=com" }, says: "No Such Object"},
		"it wants to know who looks": {change: func(s *directory.Settings) { s.BindAccount = "" }, says: "a successful bind must be completed"},
		"it is busy looking":         {instead: instead("search", 51, "come back later"), says: "come back later"},
		"it is busy letting in":      {instead: instead("bind cn=Farah", 51, "come back later"), says: "come back later"},
		"it is unwilling":            {instead: instead("bind cn=Farah", 53, "Account inactivated."), says: "Account inactivated."},
	} {
		config := company()
		config.Instead = one.instead
		s := settings(ldapserver.Start(t, config))
		if one.change != nil {
			one.change(&s)
		}
		_, err := open(t, s).SignIn(t.Context(), "farah", farahPW)
		if apierr.CodeOf(err) != apierr.CodeUnavailable {
			t.Errorf("%s, and what is said of it is: %v", what, err)
		}
		check.Contains(t, err.Error(), one.says)
	}
}

func TestADirectoryThatDoesNotAnswerIsNotWaitedForWithoutEnd(t *testing.T) {
	t.Parallel()
	d := open(t, directory.Settings{Address: ldapserver.Say(t, nil), Base: people, BindAccount: account, BindPassword: bindPW})

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := d.SignIn(ctx, "farah", farahPW)
	check.Code(t, err, apierr.CodeUnavailable)
	late, ok := errors.AsType[net.Error](err)
	check.True(t, "it was the wait that ended", ok && late.Timeout())

	// Somebody who closes the page says nothing about the directory.
	ctx, leave := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, leave)
	_, err = d.SignIn(ctx, "farah", farahPW)
	check.True(t, "it was given up on", errors.Is(err, context.Canceled))
	check.Equal(t, "the code", apierr.CodeOf(err), apierr.Code(""))
}

func TestADirectoryIsNotWhereOnlyThisServerCanReach(t *testing.T) {
	t.Parallel()
	d := open(t, directory.Settings{Address: "ldap://169.254.169.254:80", Base: people, BindAccount: account, BindPassword: bindPW})
	_, err := d.SignIn(t.Context(), "farah", farahPW)
	check.Code(t, err, apierr.CodeUnavailable)
	check.Fails(t, err, "is not an address that anything is fetched from")
}

func TestTheDirectoryHasToShowWhoItIs(t *testing.T) {
	t.Parallel()
	for what, change := range map[string]func(*ldapserver.Config, *directory.Settings){
		"from the beginning":         func(c *ldapserver.Config, _ *directory.Settings) { c.Encrypted = true },
		"when it is asked":           func(c *ldapserver.Config, s *directory.Settings) { c.StartTLS, s.StartTLS = true, true },
		"without having to be asked": func(c *ldapserver.Config, s *directory.Settings) { c.Encrypted, s.StartTLS = true, true },
	} {
		config, s := company(), directory.Settings{}
		change(&config, &s)
		server := ldapserver.Start(t, config)
		s.Address, s.Base, s.BindAccount, s.BindPassword = server.Address(), people, account, bindPW
		signIn := func() error {
			_, err := open(t, s).SignIn(t.Context(), "farah", farahPW)
			return err
		}

		check.Fails(t, signIn(), "x509: ")
		s.Authority = server.Authority()
		check.OK(t, signIn())
		s.Address = strings.Replace(s.Address, "127.0.0.1", "localhost", 1) // which its certificate is not for
		check.Code(t, signIn(), apierr.CodeUnavailable)
		s.Authority, s.Unchecked = "", true
		check.OK(t, signIn())

		sent := 0
		for _, request := range server.Asked() {
			if strings.HasPrefix(request, "bind") {
				sent++
			}
		}
		check.Equal(t, what+", binds of the two that were trusted", sent, 4)
	}
}

func TestNothingIsSaidUnencryptedToADirectoryThatHasToEncrypt(t *testing.T) {
	t.Parallel()
	server := ldapserver.Start(t, company()) // which does not know how to
	s := settings(server)
	s.StartTLS = true
	_, err := open(t, s).SignIn(t.Context(), "farah", farahPW)
	check.Code(t, err, apierr.CodeUnavailable)
	check.Fails(t, err, "begin with TLS", "unsupported extended operation")
	check.Equal(t, "what was asked", server.Asked(), []string{"starttls"})
}

// Whoever sits in between can put something behind the answer that nobody has encrypted yet.
// It must not count as having been said by the directory.
func TestWhatIsSaidBeforeEncryptionBeginsIsNotTaken(t *testing.T) {
	t.Parallel()
	yes := "\x30\x0c\x02\x01\x01\x78\x07\x0a\x01\x00\x04\x00\x04\x00"
	letIn := "\x30\x0c\x02\x01\x01\x61\x07\x0a\x01\x00\x04\x00\x04\x00"
	s := directory.Settings{Address: ldapserver.Say(t, []byte(yes+letIn), nil), StartTLS: true, Unchecked: true, Base: people}
	_, err := open(t, s).SignIn(t.Context(), "farah", farahPW)
	check.Code(t, err, apierr.CodeUnavailable)
	check.Fails(t, err, "tls: ")

	for _, no := range []string{"", "\x30\x00", "\x30\x02\x02\x00", "\x30\x03\x02\x01\x01", "\x30\x05\x02\x01\x01\x78\x00", "220 smtp ready\r\n"} {
		s.Address = ldapserver.Say(t, []byte(no))
		_, err := open(t, s).SignIn(t.Context(), "farah", farahPW)
		check.Code(t, err, apierr.CodeUnavailable)
	}
}

// activeDirectory refuses Farah the way that Active Directory does.
func activeDirectory(code string) ldapserver.Config {
	config := company()
	config.Instead = func(request string) (ldapserver.Result, bool) {
		message := "80090308: LdapErr: DSID-0C090447, comment: AcceptSecurityContext error, data " + code + ", v4563\x00"
		return ldapserver.Result{Code: 49, Message: message}, request == "bind "+farahDN
	}
	return config
}

func TestActiveDirectorySaysWhyToWhoeverKnowsThePassword(t *testing.T) {
	t.Parallel()
	for code, says := range map[string]string{
		"530": "The directory does not let you in at this time of day.",
		"531": "The directory does not let you in from here.",
		"532": "Your password has expired. Change it, then sign in again.",
		"533": "Your account in the directory is disabled.",
		"701": "Your account in the directory has expired.",
		"773": "Your password has to be changed before you can sign in here.",
	} {
		_, d := serve(t, activeDirectory(code))
		_, err := d.SignIn(t.Context(), "farah", farahPW)
		check.Code(t, err, apierr.CodeForbidden)
		said, _ := errors.AsType[*apierr.Error](err)
		check.Equal(t, code, said.Message, says)
	}
	// These it says to anybody, so that they would tell a stranger who has an account.
	for _, code := range []string{"525", "52e", "775", "999"} {
		_, d := serve(t, activeDirectory(code))
		_, err := d.SignIn(t.Context(), "farah", farahPW)
		check.Code(t, err, apierr.CodeUnauthorized)
		said, _ := errors.AsType[*apierr.Error](err)
		check.Equal(t, code, said.Message, "That name and that password don’t go together.")
	}
}

func TestWhatADirectoryRepeatsOfAPasswordIsNotInTheLogNorOnThePage(t *testing.T) {
	t.Parallel()
	for _, who := range []string{account, farahDN} {
		config := company()
		config.Instead = func(request string) (ldapserver.Result, bool) {
			return ldapserver.Result{Code: 49, Message: "no such pair: " + bindPW + ", " + farahPW + ", farah"}, request == "bind "+who
		}
		_, d := serve(t, config)
		_, err := d.SignIn(t.Context(), "farah", farahPW)
		check.Fails(t, err, "no such pair: ")
		trial, _ := d.Try(t.Context(), "farah", farahPW)
		said := ""
		for _, step := range trial {
			said += step.Detail
		}
		check.Contains(t, said, "no such pair: ")
		sent := map[string]string{account: bindPW, farahDN: farahPW}[who]
		check.Lacks(t, err.Error()+said, sent)
	}
	config := company()
	config.Instead = func(request string) (ldapserver.Result, bool) {
		return ldapserver.Result{Code: 1, Message: "I can’t look for (uid=hunter2)"}, strings.HasPrefix(request, "search")
	}
	_, d := serve(t, config)
	_, err := d.SignIn(t.Context(), "hunter2", "farah") // the one in the field of the other
	check.Fails(t, err, "I can’t look for (uid=…)")
}

func TestSomebodyStaysWhoTheyAreWhenTheirNameChanges(t *testing.T) {
	t.Parallel()
	const uuid = "5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7"
	for what, one := range map[string]struct {
		dn     string
		hidden values
		want   string
	}{
		"OpenLDAP":             {farahDN, values{"entryUUID": {uuid}}, uuid},
		"389 Directory Server": {farahDN, values{"entryuuid": {uuid}, "nsuniqueid": {"E3A2A8A1-4a0b11ed-8bd5a4fb-9a9bb6a2"}}, "e3a2a8a1-4a0b11ed-8bd5a4fb-9a9bb6a2"},
		"a GUID that is none":  {farahDN, values{"objectGUID": {"short"}}, strings.ToLower(farahDN)},
		"nothing better":       {"CN=Farah Nasser, OU=People,dc=example,DC=net", nil, "cn=farah nasser,ou=people,dc=example,dc=net"},
		"nothing that is one":  {"Farah, " + people, nil, "farah, " + people},
	} {
		_, d := serve(t, ldapserver.Config{AnybodyLooks: true, Entries: []ldapserver.Entry{{
			DN: one.dn, Password: farahPW, Attributes: values{"objectClass": {"person"}, "uid": {"farah"}}, Hidden: one.hidden,
		}, {DN: account, Password: bindPW}, {DN: people}}})
		person := check.Must[signin.Person](t)(d.SignIn(t.Context(), "farah", farahPW))
		check.Equal(t, what, person.Subject, one.want)
	}
}

func TestAnAdminSaysWhichAttributesToRead(t *testing.T) {
	t.Parallel()
	config := company()
	config.Entries[1].Attributes["employeeNumber"] = []string{"17"}
	server := ldapserver.Start(t, config)
	s := settings(server)
	s.Filter, s.Username, s.Email, s.FullName = "(employeeNumber=%s)", " CN ", "uid", "sn"
	person := check.Must[signin.Person](t)(open(t, s).SignIn(t.Context(), "17", farahPW))
	person.Subject, person.Groups = "", nil
	check.Equal(t, "who they are", person, signin.Person{Username: "Farah Nasser", Email: "farah"})

	s.Username, s.FullName = "nothing", "UID"
	person = check.Must[signin.Person](t)(open(t, s).SignIn(t.Context(), "17", farahPW))
	check.Equal(t, "without the attribute, what they typed", []any{person.Username, person.StandIn}, []any{"17", true})
}

func TestSettingsThatCannotWorkAreSaid(t *testing.T) {
	t.Parallel()
	good := directory.Settings{Address: "ldaps://dc.example.net", Base: people}
	check.Must[*directory.Directory](t)(directory.New(good))
	for _, one := range []struct {
		change      func(*directory.Settings)
		field, says string
	}{
		{func(s *directory.Settings) { s.Address = "" }, "address", "ldaps://dc.example.com"},
		{func(s *directory.Settings) { s.Address = "dc.example.net" }, "address", "ldaps://dc.example.com"},
		{func(s *directory.Settings) { s.Address = "https://dc.example.net" }, "address", "ldaps://dc.example.com"},
		{func(s *directory.Settings) { s.Address = "ldap://" }, "address", "ldaps://dc.example.com"},
		{func(s *directory.Settings) { s.Address = "ldap://%zz" }, "address", "ldaps://dc.example.com"},
		{func(s *directory.Settings) { s.Address = "ldaps://me:secret@dc.example.net" }, "address", "ldaps://dc.example.com"},
		{func(s *directory.Settings) { s.Address = "ldaps://dc.example.net/dc=example" }, "address", "ldaps://dc.example.com"},
		{func(s *directory.Settings) { s.Base = " " }, "base", "ou=people"},
		{func(s *directory.Settings) { s.Base = "example.net" }, "base", "ou=people"},
		{func(s *directory.Settings) { s.BindAccount = account }, "bind_password", "needs its password"},
		{func(s *directory.Settings) { s.Filter = "(uid=farah)" }, "filter", "has to be %s"},
		{func(s *directory.Settings) { s.Filter = "(uid=%s" }, "filter", "not a filter"},
		{func(s *directory.Settings) { s.Filter = "uid=%s" }, "filter", "not a filter"},
		{func(s *directory.Settings) { s.Wait = time.Second }, "wait", "between 2 and 60 seconds"},
		{func(s *directory.Settings) { s.Wait = time.Hour }, "wait", "between 2 and 60 seconds"},
		{func(s *directory.Settings) { s.Authority = "none" }, "certificate_authority", "not a certificate"},
	} {
		s := good
		one.change(&s)
		_, err := directory.New(s)
		check.Field(t, err, one.field, one.says)
	}
}
