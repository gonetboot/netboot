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
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin/secret"
	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/ldapserver"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
	"github.com/gonetboot/netboot/testsupport/samlidp"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type texts = map[string]string

const (
	people  = "ou=people,dc=example,dc=net"
	account = "cn=netboot,ou=service,dc=example,dc=net"
	bindPW  = "looks people up"
	farahDN = "cn=Farah Nasser," + people
	farahPW = "correct horse battery"
	groups  = ",ou=groups,dc=example,dc=net"

	clientSecret = "what the issuer gave us"
	server       = "http://netboot.example.net"
	callback     = server + "/api/v1/sso/oidc/callback"

	home = "192.0.2.10"
)

// here is the ways of a server that nobody has set anything up on.
type here struct {
	*ways.Service

	t      *testing.T
	db     *gorm.DB
	set    *settings.Service
	folder string
	log    *logbook.Book
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	return (&here{t: t, db: testsupport.OpenDB(t), folder: t.TempDir(), log: &logbook.Book{}}).again("")
}

// again is the server after a restart. A key is another one to seal with than the one in its
// folder.
func (h *here) again(key string) *here {
	h.t.Helper()
	log := slog.New(h.log.Keep(slog.NewTextHandler(io.Discard, nil)))
	set := check.Must[*settings.Service](h.t)(settings.New(h.t.Context(), h.db, log))
	box := check.Must[*secret.Box](h.t)(secret.New(key, h.folder, log))
	return &here{Service: ways.New(set, box, log), t: h.t, db: h.db, set: set, folder: h.folder, log: h.log}
}

// save changes settings the way that a page does.
func (h *here) save(source models.Source, changes texts) {
	h.t.Helper()
	check.OK(h.t, h.Save(h.t.Context(), source, changes))
}

// run has the ways looked after until the test is over.
func (h *here) run() {
	h.t.Helper()
	ctx, stop := context.WithCancel(h.t.Context())
	over := make(chan struct{})
	go func() { h.Run(ctx); close(over) }()
	h.t.Cleanup(func() { stop(); <-over })
}

// becomes waits for a way to do as it is meant to.
func (h *here) becomes(source models.Source, state ways.State) ways.Way {
	h.t.Helper()
	for range 1000 {
		if is := h.Way(source); is.State == state && !is.Asking {
			return is
		}
		time.Sleep(5 * time.Millisecond)
	}
	h.t.Fatalf("it never became %s: %+v", state, h.Way(source))
	return ways.Way{}
}

// said is every line of the log, with all that is on it.
func (h *here) said() string {
	lines, _ := h.log.Lines(logbook.Look{Limit: 1000})
	all := ""
	for _, line := range lines {
		all += line.Message + " " + line.Details + "\n"
	}
	return all
}

// company is a directory with an account that looks people up, and with Farah.
func company() ldapserver.Config {
	return ldapserver.Config{Entries: []ldapserver.Entry{
		{DN: account, Password: bindPW},
		{
			DN: farahDN, Password: farahPW,
			Attributes: map[string][]string{
				"objectClass": {"person"}, "uid": {"farah"}, "displayName": {"Farah Nasser"}, "mail": {"farah@example.net"},
			},
			Hidden: map[string][]string{"entryUUID": {"f1"}, "memberOf": {"cn=staff" + groups, "cn=netboot-operators" + groups}},
		},
	}}
}

// directoryAt is what somebody fills in for one.
func directoryAt(address string) texts {
	return texts{
		"directory_enabled": "true", "directory_url": address, "directory_base_dn": people, "directory_bind_dn": account, "directory_bind_password": bindPW,
		"directory_group_roles": "cn=netboot-admins" + groups + "=admin\nCN=Netboot-Operators, OU=Groups, DC=example, DC=net=operator",
	}
}

func issuer(t *testing.T, change ...func(*oidcissuer.Config)) *oidcissuer.Issuer {
	t.Helper()
	config := oidcissuer.Config{ClientID: "netboot", Secret: clientSecret, Redirect: callback, Claims: map[string]any{
		"sub": "7", "preferred_username": "farah", "name": "Farah Nasser", "email": "farah@example.net", "email_verified": true, "groups": []string{"netboot-operators", "staff"},
	}}
	for _, one := range change {
		one(&config)
	}
	return oidcissuer.Start(t, config)
}

func issuerAt(address string) texts {
	return texts{
		"oidc_enabled": "true", "oidc_name": "Sign in with Example ID", "oidc_issuer": address, "oidc_client_id": "netboot", "oidc_client_secret": clientSecret,
		"oidc_redirect_url": callback, "oidc_group_roles": "netboot-admins=admin\nnetboot-operators=operator",
	}
}

func providerAt(address string) texts {
	return texts{
		"saml_enabled": "true", "saml_metadata_url": address, "saml_root_url": server,
		"saml_group_roles": "netboot-admins=admin\nnetboot-operators=operator",
	}
}

func TestNothingIsOnUntilSomebodySaysSo(t *testing.T) {
	h := start(t)
	h.run()
	for _, one := range h.All() {
		check.Equal(t, "how it is", []any{one.On, one.SetUp, one.State, one.Asking}, []any{false, false, ways.Off, false})
	}
	check.Equal(t, "the buttons", len(h.Buttons()), 0)
	check.True(t, "nobody is asked for a password", !h.Directory().Attached())
	for _, err := range []error{
		second(h.Directory().SignIn(t.Context(), "farah", farahPW)), third(h.BeginOIDC(t.Context(), ways.Back{})), second(h.BeginSAML(t.Context(), "a browser", home, ways.Back{})),
	} {
		check.Code(t, err, apierr.CodeUnavailable)
	}
	_, err := h.Metadata()
	check.Code(t, err, apierr.CodeNotFound)
	var rows int64
	check.OK(t, h.db.Model(&models.Setting{}).Count(&rows).Error)
	check.Equal(t, "what was saved", rows, int64(0))
	check.Equal(t, "what is in its folder", len(files(t, h.folder)), 0)
}

// files are the names of what is in a folder.
func files(t *testing.T, folder string) (names []string) {
	t.Helper()
	for _, one := range check.Must[[]os.DirEntry](t)(os.ReadDir(folder)) {
		names = append(names, one.Name())
	}
	return names
}

func second[A any](_ A, err error) error        { return err }
func third[A, B any](_ A, _ B, err error) error { return err }

// It is asked once, when it was set up. What it is said to do goes by that until somebody signs in.
func TestAWayThatIsOnIsAskedAndThenLeftAlone(t *testing.T) {
	h := start(t)
	h.Hurry()
	there, at, saml := ldapserver.Start(t, company()), issuer(t), samlidp.Start(t, samlidp.Config{})
	h.run()
	h.save(models.SourceDirectory, directoryAt(there.Address()))
	h.save(models.SourceOIDC, issuerAt(at.URL))
	h.save(models.SourceSAML, providerAt(saml.URL))
	for _, source := range []models.Source{models.SourceDirectory, models.SourceOIDC, models.SourceSAML} {
		is := h.becomes(source, ways.Working)
		check.True(t, "when it was asked", time.Since(is.AskedAt) < time.Minute && !is.Since.After(is.AskedAt))
	}
	buttons := h.Buttons()
	check.Equal(t, "the buttons", []string{buttons[0].Button, buttons[1].Button}, []string{"Sign in with Example ID", "SAML"})
	for range 3 {
		h.Look(models.SourceDirectory) // Somebody looks at its page, a moment after it was asked.
	}
	time.Sleep(20 * time.Millisecond)
	check.Equal(t, "what the directory was asked", there.Asked(), []string{"bind " + account})
	check.Equal(t, "what the issuer was asked", at.Asked(), []string{"GET /.well-known/openid-configuration"})
	check.Equal(t, "how often the provider was asked", saml.Asked(), 1)

	h.save(models.SourceDirectory, texts{"directory_enabled": "false"})
	check.Equal(t, "how it is once it is off", h.Way(models.SourceDirectory).State, ways.Off)
	h.AskAll(t.Context())
	h.Look(models.SourceDirectory)
	check.Equal(t, "who is asked again", []int{len(there.Asked()), len(at.Asked()), saml.Asked()}, []int{1, 2, 2})
}

func TestAWayThatDoesNotWorkIsSaidAndComesRightByItself(t *testing.T) {
	h := start(t)
	h.Hurry()
	var up atomic.Bool
	at := issuer(t, func(c *oidcissuer.Config) {
		c.Instead = func(w http.ResponseWriter, _ *http.Request) bool {
			if !up.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, strings.Repeat("<p>We’ll be back soon.</p>", 3000))
			}
			return !up.Load()
		}
	})
	h.run()
	h.save(models.SourceOIDC, issuerAt(at.URL))
	is := h.becomes(models.SourceOIDC, ways.Failing)
	check.Equal(t, "what does not work", []string{is.Steps.Stopped().Name, is.Steps.Stopped().Title, is.Says}, []string{"discover", "It does not say how people sign in", "Is that the address that its .well-known/openid-configuration is under?"})
	check.True(t, "why, for somebody to read: "+is.Steps.Stopped().Detail, strings.Contains(is.Steps.Stopped().Detail, "503") && len(is.Steps.Stopped().Detail) < 500)
	for len(at.Asked()) < 5 {
		time.Sleep(time.Millisecond)
	}
	check.Equal(t, "since when, however often it is asked", h.Way(models.SourceOIDC).Since, is.Since)
	check.Equal(t, "the button stays", len(h.Buttons()), 1)
	up.Store(true)
	h.becomes(models.SourceOIDC, ways.Working)
	check.Equal(t, "how often the log has it", []int{strings.Count(h.said(), "does not work"), strings.Count(h.said(), "works again")}, []int{1, 1})
}

// Somebody who signs in says as much as asking does, and somebody who cannot is a reason to ask.
func TestHowAWayDoesFollowsFromWhoeverSignsIn(t *testing.T) {
	h := start(t)
	var down atomic.Bool
	config := company()
	config.Instead = func(string) (ldapserver.Result, bool) {
		return ldapserver.Result{Code: 51, Message: "busy"}, down.Load()
	}
	there := ldapserver.Start(t, config)
	h.save(models.SourceDirectory, directoryAt(there.Address()))
	check.Equal(t, "before anybody has asked", h.Way(models.SourceDirectory).State, ways.Waiting)

	down.Store(true)
	check.Code(t, second(h.Directory().SignIn(t.Context(), "farah", farahPW)), apierr.CodeUnavailable)
	check.Equal(t, "somebody who could not", h.Way(models.SourceDirectory).State, ways.Waiting)
	h.AskAll(t.Context())
	is := h.Way(models.SourceDirectory)
	check.Equal(t, "when it was asked for that", []any{is.State, is.Steps.Stopped().Name, is.Asking}, []any{ways.Failing, "bind", false})
	down.Store(false)
	check.Code(t, second(h.Directory().SignIn(t.Context(), "farah", "wrong")), apierr.CodeUnauthorized)
	check.Equal(t, "a wrong password says nothing", h.Way(models.SourceDirectory).State, ways.Failing)
	check.OK(t, second(h.Directory().SignIn(t.Context(), "farah", farahPW)))
	check.Equal(t, "somebody who got in", h.Way(models.SourceDirectory).State, ways.Working)

	down.Store(true)
	check.Code(t, second(h.Directory().SignIn(t.Context(), "farah", farahPW)), apierr.CodeUnavailable)
	check.True(t, "one that worked a moment ago is not asked for everybody who cannot sign in", !h.Way(models.SourceDirectory).Asking)
	h.Hurry()
	check.Code(t, second(h.Directory().SignIn(t.Context(), "farah", farahPW)), apierr.CodeUnavailable)
	check.True(t, "after a while it is", h.Way(models.SourceDirectory).Asking)

	gone, cancel := context.WithCancel(t.Context())
	cancel()
	h.AskAll(gone)
	check.Equal(t, "whoever does not wait for the answer", h.Way(models.SourceDirectory).State, ways.Working)
}

func TestSomebodyOfTheDirectoryIsWhoTheirGroupsMakeThem(t *testing.T) {
	h := start(t)
	h.save(models.SourceDirectory, directoryAt(ldapserver.Start(t, company()).Address()))
	want := person{Source: models.SourceDirectory, Subject: "f1", Username: "farah", FullName: "Farah Nasser", Email: "farah@example.net", Role: models.RoleOperator}
	who := check.Must[person](t)(h.Directory().SignIn(t.Context(), "Farah", farahPW))
	check.Equal(t, "who signed in", who, want)
	who = check.Must[person](t)(h.Directory().Find(t.Context(), "farah"))
	check.Equal(t, "who was looked up", who, want)
	check.Code(t, second(h.Directory().Find(t.Context(), "ben")), apierr.CodeNotFound)

	h.save(models.SourceDirectory, texts{"directory_group_roles": "cn=staff" + groups + "=viewer"})
	who = check.Must[person](t)(h.Directory().SignIn(t.Context(), "farah", farahPW))
	check.Equal(t, "what they are from their next sign-in on", who.Role, models.RoleViewer)
}

// A slow answer about what was there before says nothing about what is there now.
func TestWhatWasAskedBeforeAChangeIsNoNews(t *testing.T) {
	h := start(t)
	asked, answer := make(chan struct{}), make(chan struct{})
	slow := samlidp.Start(t, samlidp.Config{Instead: func(http.ResponseWriter, *http.Request) bool {
		close(asked)
		<-answer
		return false
	}})
	h.save(models.SourceSAML, providerAt(slow.URL))
	over := make(chan struct{})
	go func() { h.AskAll(t.Context()); close(over) }()
	<-asked
	h.save(models.SourceSAML, texts{"saml_metadata_url": "http://127.0.0.1:1/metadata"})
	close(answer)
	<-over
	check.Equal(t, "how the new one does", h.Way(models.SourceSAML).State, ways.Waiting)
}

// Nobody can save one like that, but another version of this server may have taken it.
func TestAWayThatCannotBeUsedAsItIsSetUpIsSaid(t *testing.T) {
	h := start(t)
	seed.Settings(t, h.db, texts{"oidc_enabled": "true", "oidc_issuer": "https://id.example.net", "directory_enabled": "true", "directory_url": "http://dc.example.net"})
	h = h.again("")
	is := h.Way(models.SourceOIDC)
	check.Equal(t, "how it is", []any{is.State, is.Steps.Stopped().Title, is.Asking}, []any{ways.Failing, "It can’t be used as it is set up", false})
	check.Contains(t, is.Steps.Stopped().Detail, "oidc_client_id: ")
	check.Contains(t, is.Steps.Stopped().Detail, "oidc_redirect_url: ")
	check.Contains(t, h.Way(models.SourceDirectory).Steps.Stopped().Detail, "directory_url: This has to look like ldaps://dc.example.com.")
	check.True(t, "people are not told that their password is wrong", h.Directory().Attached())
	check.Code(t, second(h.Directory().SignIn(t.Context(), "farah", farahPW)), apierr.CodeUnavailable)
	check.Contains(t, h.said(), "a way to sign in cannot be used as it is set up")
}

func TestADatabaseThatFailsLeavesAWayAsItWas(t *testing.T) {
	h := start(t)
	h.save(models.SourceDirectory, directoryAt("ldaps://dc.example.net"))
	before := h.set.Now().Directory
	testsupport.FaultsIn(t, h.db).Each(t, func() error {
		err := h.Save(t.Context(), models.SourceDirectory, texts{"directory_url": "ldaps://dc2.example.net", "directory_bind_password": "another"})
		if err != nil {
			check.Equal(t, "nothing has changed", h.set.Now().Directory, before)
		}
		return err
	})
	check.Equal(t, "what it is then", h.set.Now().Directory.Address, "ldaps://dc2.example.net")
	check.True(t, "with all of the rest", slices.Equal(h.set.Now().Directory.Roles.ByGroup, before.Roles.ByGroup))
}
