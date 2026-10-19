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
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/ldapserver"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

const (
	all = "/api/v1/settings/sign-in"

	people   = "ou=people,dc=example,dc=net"
	account  = "cn=netboot,ou=service,dc=example,dc=net"
	bindPW   = "looks people up"
	farahPW  = "correct horse battery"
	operator = "cn=netboot-operators,ou=groups,dc=example,dc=net"
	secret   = "what the issuer gave us"
)

type body = map[string]string

type way struct {
	Kind   string
	On     bool
	SetUp  bool `json:"set_up"`
	Name   string
	People struct {
		Names []string
		Total int
	}
	Health struct {
		State   string
		AskedAt *time.Time `json:"asked_at"`
		Since   *time.Time
		Asking  bool

		tried
	}

	Settings    body
	Secrets     map[string]bool
	Address     string
	Certificate *struct {
		From, Until time.Time
		SHA256, PEM string
	}
}

type overview struct {
	KeptHere struct {
		Names []string
		Total int
	} `json:"kept_here"`
	Ways          []way
	EncryptedWith *string `json:"encrypted_with"`
}

type tried struct {
	Steps []struct{ Name, State, Title, Detail string }
	Good  bool
	Says  string
}

func (is tried) how() string {
	steps := make([]string, len(is.Steps))
	for i, one := range is.Steps {
		steps[i] = one.Name + " " + one.State
	}
	return strings.Join(steps, ", ")
}

func start(t *testing.T, change ...func(*config.Config)) (*apptest.Server, *apptest.Client) {
	t.Helper()
	return startWith(t, nil, change...)
}

// startWith starts one that somebody has set something on before.
func startWith(t *testing.T, saved body, change ...func(*config.Config)) (*apptest.Server, *apptest.Client) {
	t.Helper()
	t.Parallel()
	server := apptest.StartWith(t, saved, change...)
	return server, server.SignedIn(server.Somebody(models.RoleAdmin, func(u *models.User) { u.Username = "alice" }))
}

func company(t *testing.T) *ldapserver.Server {
	t.Helper()
	return ldapserver.Start(t, ldapserver.Config{Entries: []ldapserver.Entry{
		{DN: account, Password: bindPW},
		{
			DN: "cn=Farah Nasser," + people, Password: farahPW,
			Attributes: map[string][]string{"objectClass": {"person"}, "uid": {"farah"}, "displayName": {"Farah Nasser"}},
			Hidden:     map[string][]string{"entryUUID": {"f1"}, "memberOf": {operator}},
		},
	}})
}

func directoryAt(address string) body {
	return body{
		"directory_enabled": "true", "directory_url": address, "directory_base_dn": people, "directory_bind_dn": account, "directory_bind_password": bindPW,
		"directory_group_roles": operator + "=operator",
	}
}

func TestAnAdminSeesEveryWayAndWhoUsesIt(t *testing.T) {
	server, admin := start(t)
	got := apptest.Read[overview](admin.Survive("GET", all, nil).Is(200))
	check.Equal(t, "who has their password here", got.KeptHere.Names, []string{"alice"})
	check.True(t, "nothing is saved", got.EncryptedWith == nil)
	for i, kind := range []string{"oidc", "directory", "saml"} {
		is := got.Ways[i]
		check.Equal(t, "what is there", []any{is.Kind, is.On, is.SetUp, is.Health.State, is.Health.AskedAt, is.People.Total}, []any{kind, false, false, "off", (*time.Time)(nil), 0})
		check.True(t, "nobody is a list as well", is.People.Names != nil)
	}

	for _, name := range []string{"dmitri", "carla", "ben", "erin"} {
		subject := name
		server.Somebody(models.RoleViewer, func(u *models.User) { u.Username, u.Source, u.Subject = name, models.SourceDirectory, &subject })
	}
	there := company(t)
	admin.Patch(all+"/directory", directoryAt(there.Address())).Is(200)
	got = apptest.Read[overview](admin.Survive("POST", all, nil).Is(200)) // which waits for the answer
	is := got.Ways[1]
	check.Equal(t, "how it is", []any{is.On, is.SetUp, is.Name, is.Health.State, is.Health.Asking}, []any{true, true, "", "working", false})
	check.True(t, "by what", time.Since(*is.Health.AskedAt) < time.Minute && time.Since(*is.Health.Since) < time.Minute)
	check.Equal(t, "who uses it", is.People.Names, []string{"ben", "carla", "dmitri", "erin"})
	check.Equal(t, "how many do", is.People.Total, 4)
	check.True(t, "where the key is", strings.HasSuffix(*got.EncryptedWith, "/auth-encryption.key"))
	check.OK(t, second(os.Stat(*got.EncryptedWith)))
}

func second[A any](_ A, err error) error { return err }

func TestAnAdminSetsADirectoryUp(t *testing.T) {
	server, admin := start(t)
	there := company(t)
	got := apptest.Read[way](admin.Survive("PATCH", all+"/directory", directoryAt(there.Address())).Is(200))
	check.Equal(t, "what is said", []any{got.Kind, got.On, got.Settings["directory_url"], got.Secrets},
		[]any{"directory", true, there.Address(), map[string]bool{"directory_bind_password": true}})
	check.True(t, "whether it works is being asked", got.Health.State == "waiting" && got.Health.Asking)

	// Whoever is there is in, with the password that they have.
	in := server.Client().Post("/api/v1/auth/sign-in", body{"username": "farah", "password": farahPW}).Is(200)
	check.Contains(t, string(in.Body), `"username":"farah"`)
	check.Contains(t, string(in.Body), `"role":"operator","source":"directory"`)

	wrong := apptest.Read[response.ErrorBody](admin.Patch(all+"/directory", body{"directory_url": "https://dc", "directory_timeout": "soon"}).Is(422))
	check.Contains(t, wrong.Fields["directory_url"], "ldaps://")
	check.Contains(t, wrong.Fields["directory_timeout"], "10s")
	wrong = apptest.Read[response.ErrorBody](admin.Patch(all+"/directory", body{"directory_url": "ldaps://dc.evil.example"}).Is(422))
	check.Contains(t, wrong.Fields["directory_bind_password"], "Type it again.")
	admin.Patch(all+"/directory", body{"oidc_issuer": "https://id.example.net"}).Is(400)
	admin.Patch(all+"/directory", "nonsense").Is(400)
	for _, path := range []string{"/ldap", "/local", "/DIRECTORY"} {
		admin.Get(all + path).Is(404)
		admin.Patch(all+path, body{}).Is(404)
		admin.Post(all+path+"/try", nil).Is(404)
	}
	check.Equal(t, "how it is then", apptest.Read[way](admin.Survive("GET", all+"/directory", nil).Is(200)).Settings["directory_url"], there.Address())
	admin.Patch(all+"/directory", body{"directory_enabled": "false"}).Is(200)
	server.Client().Post("/api/v1/auth/sign-in", body{"username": "farah", "password": farahPW}).Is(401)
}

func TestNoAnswerEverHasASecretInIt(t *testing.T) {
	server, admin := start(t)
	there := company(t)
	answers := []*apptest.Answer{
		admin.Patch(all+"/oidc", body{"oidc_issuer": "https://id.example.net", "oidc_client_id": "netboot", "oidc_client_secret": secret}).Is(200),
		admin.Patch(all+"/oidc", body{"oidc_issuer": "https://192.0.2.66"}).Is(422),
		admin.Patch(all+"/directory", directoryAt(there.Address())).Is(200),
		admin.Patch(all+"/directory", body{"directory_url": "ldaps://dc", "directory_bind_password": bindPW, "directory_timeout": "no"}).Is(422),
		admin.Post(all+"/directory/try", map[string]any{"username": "farah", "password": farahPW}).Is(200),
		admin.Post(all+"/directory/try", map[string]any{"settings": body{"directory_bind_password": bindPW + "x"}, "username": "farah", "password": farahPW}).Is(200),
		admin.Patch(all+"/oidc", body{"oidc_name": "Work"}).Is(200), admin.Patch(all+"/saml", body{"saml_name": "Work"}).Is(200), admin.Post(all, nil).Is(200),
	}
	for _, path := range []string{"", "/directory", "/oidc", "/saml"} {
		answers = append(answers, admin.Get(all+path).Is(200))
	}
	var rows []models.Setting
	check.OK(t, server.DB.Find(&rows).Error)
	said := server.Said() + fmt.Sprint(rows)
	for _, one := range answers {
		said += string(one.Body)
	}
	for _, hidden := range []string{bindPW, farahPW, secret, "PRIVATE KEY", "sealed:sealed"} {
		check.Lacks(t, said, hidden)
	}
	for path, name := range map[string]string{"/directory": "directory_bind_password", "/oidc": "oidc_client_secret"} {
		is := apptest.Read[way](admin.Get(all + path).Is(200))
		check.Equal(t, "what is said of it", is.Secrets, map[string]bool{name: true})
		check.Lacks(t, fmt.Sprint(is.Settings), name)
	}
}

func TestADirectoryIsTriedBeforeAnybodyReliesOnIt(t *testing.T) {
	server, admin := start(t)
	there := company(t)
	try := func(settings body, name, password string) tried {
		t.Helper()
		return apptest.Read[tried](admin.Post(all+"/directory/try", map[string]any{"settings": settings, "username": name, "password": password}).Is(200))
	}
	got := try(directoryAt(there.Address()), "farah", farahPW)
	check.Equal(t, "how far it goes", got.how(), "reach passed, bind passed, person passed, password passed, groups passed")
	check.Equal(t, "what that comes to", []any{got.Good, got.Says}, []any{true, "farah would sign in as an operator."})
	check.Contains(t, got.Steps[2].Detail, "cn=Farah Nasser")
	got = try(directoryAt(there.Address()), "alice", "the password of alice")
	check.Contains(t, got.Says, "alice has an account whose password is kept here")
	check.Equal(t, "nothing was asked about her", there.Asked()[len(there.Asked())-1], "bind "+account)
	check.True(t, "nothing is set up", !apptest.Read[way](admin.Get(all+"/directory").Is(200)).SetUp)
	var known int64
	check.OK(t, server.DB.Model(&models.User{}).Count(&known).Error)
	check.Equal(t, "who has an account", known, int64(1))

	wrong := apptest.Read[response.ErrorBody](admin.Post(all+"/directory/try", map[string]any{"settings": body{"directory_url": "dc"}}).Is(422))
	check.Contains(t, wrong.Fields["directory_url"], "ldaps://")
	check.Contains(t, wrong.Fields["directory_base_dn"], "ou=people")
	admin.Post(all+"/directory/try", "nonsense").Is(400)
	admin.Survive("POST", all+"/directory/try", map[string]any{"settings": directoryAt(there.Address()), "username": "farah"}).Is(200)
}

// An admin cannot find out the passwords of others here any faster than at the door.
func TestGuessesAtAPasswordAreCountedWhereADirectoryIsTried(t *testing.T) {
	server, admin := start(t)
	good := directoryAt(company(t).Address())
	try := func(settings body, password string) *apptest.Answer {
		return admin.Post(all+"/directory/try", map[string]any{"settings": settings, "username": "farah", "password": password})
	}
	down := directoryAt("ldap://127.0.0.1:1")
	for range 10 {
		check.Contains(t, string(try(down, "a guess").Is(200).Body), "Is the address right") // which nobody has seen
		try(body{"directory_url": "dc"}, "a guess").Is(422)
		check.Contains(t, string(try(good, "a guess").Is(200).Body), "Type their password again.")
	}
	refused := try(good, farahPW).Is(429)
	check.True(t, "when to come again", refused.Header.Get("Retry-After") != "")
	server.Client().Post("/api/v1/auth/sign-in", body{"username": "alice", "password": "a guess"}).Is(429)
	try(good, "").Is(200) // That is no guess.
	admin.From("198.51.100.7:4000").Post(all+"/directory/try", map[string]any{"settings": good, "username": "farah", "password": farahPW}).Is(200)
}

func TestAnAdminSetsOpenIDConnectUp(t *testing.T) {
	server, admin := start(t)
	issuer := oidcissuer.Start(t, oidcissuer.Config{ClientID: "netboot", Secret: secret, Redirect: "http://example.com/api/v1/sso/oidc/callback"})
	is := apptest.Read[way](admin.Get(all + "/oidc").Is(200))
	check.Equal(t, "what they are told to begin with", []any{is.Address, is.Settings["oidc_redirect_url"], is.Name}, []any{"http://example.com", "", "Single sign-on"})

	change := body{"oidc_enabled": "true", "oidc_issuer": issuer.URL, "oidc_client_id": "netboot", "oidc_client_secret": secret, "oidc_default_role": "viewer"}
	got := apptest.Read[tried](admin.Post(all+"/oidc/try", map[string]any{"settings": change}).Is(200))
	check.Equal(t, "how far it goes", got.how(), "reach passed, discover passed")
	check.True(t, "what that comes to: "+got.Says, got.Good)
	refused := apptest.Read[response.ErrorBody](admin.Post(all+"/oidc/try", map[string]any{"settings": change, "username": "farah"}).Is(400))
	check.Contains(t, refused.Error, "Only a directory can be tried with somebody’s name.")

	is = apptest.Read[way](admin.Survive("PATCH", all+"/oidc", change).Is(200))
	check.Equal(t, "where people are sent back to", is.Settings["oidc_redirect_url"], "http://example.com/api/v1/sso/oidc/callback")
	check.Equal(t, "it is on", []any{is.On, is.SetUp, is.Secrets["oidc_client_secret"]}, []any{true, true, true})

	admin.Patch("/api/v1/settings/general", body{"public_url": "https://boot.example.net"}).Is(200)
	is = apptest.Read[way](admin.Get(all + "/oidc").Is(200))
	check.Equal(t, "where people reach this server by what the settings say", is.Address, "https://boot.example.net")
	check.Equal(t, "what the provider knows stays", is.Settings["oidc_redirect_url"], "http://example.com/api/v1/sso/oidc/callback")
	server.Script(models.RoleAdmin).Patch(all+"/oidc", body{"oidc_default_role": "admin"}).Is(403)
}

func TestAnAdminSetsSAMLUp(t *testing.T) {
	_, admin := start(t)
	provider := samlidp.Start(t, samlidp.Config{})
	metadata := all + "/saml/metadata?address=https://boot.example.net&entity_id=urn:netboot"
	admin.Get(metadata).Is(404) // There is nothing to sign with yet.
	is := apptest.Read[way](admin.Get(all + "/saml").Is(200))
	check.True(t, "nor a certificate", is.Certificate == nil)
	is = apptest.Read[way](admin.Survive("POST", all+"/saml/key", body{}).Is(200))
	first := is.Certificate
	check.True(t, "what it says", time.Since(first.From) > 0 && time.Until(first.Until) > 9*365*24*time.Hour && len(first.SHA256) == 95)
	check.True(t, "it can be copied", strings.HasPrefix(first.PEM, "-----BEGIN CERTIFICATE-----\n"))
	check.True(t, "nothing else is set up", !is.SetUp && !is.On)
	file := admin.Get(metadata).Is(200)
	check.Equal(t, "what it is", []string{file.Header.Get("Content-Type"), file.Header.Get("Content-Disposition")},
		[]string{"application/samlmetadata+xml", `attachment; filename="netboot-metadata.xml"`})
	check.Contains(t, string(file.Body), `entityID="urn:netboot"`)
	check.Contains(t, string(file.Body), `Location="https://boot.example.net/api/v1/sso/saml/callback"`)
	admin.Get(all + "/saml/metadata?address=nowhere").Is(422)

	change := body{"saml_enabled": "true", "saml_metadata_url": provider.URL, "saml_default_role": "viewer"}
	got := apptest.Read[tried](admin.Post(all+"/saml/try", map[string]any{"settings": change}).Is(200))
	check.Equal(t, "how far it goes", got.how(), "metadata passed, provider passed, certificate passed")
	is = apptest.Read[way](admin.Survive("PATCH", all+"/saml", change).Is(200))
	check.Equal(t, "what it says of this server", []any{is.Settings["saml_root_url"], is.Certificate.SHA256}, []any{"http://example.com", first.SHA256})

	admin.Post(all+"/saml/key", body{"replaces": "7C:41"}).Is(409)
	is = apptest.Read[way](admin.Post(all+"/saml/key", body{"replaces": first.SHA256}).Is(200))
	check.True(t, "there is a new one", is.Certificate.SHA256 != first.SHA256)
	admin.Post(all+"/saml/key", body{"replaces": first.SHA256}).Is(409)
	admin.Post(all+"/saml/key", "nonsense").Is(400)
	for _, name := range []string{"saml_private_key", "saml_certificate"} {
		admin.Patch(all+"/saml", body{name: "mine"}).Is(400)
	}
}

// A certificate that cannot be read is no reason not to show the page that says so.
func TestACertificateThatCannotBeReadIsSaid(t *testing.T) {
	_, admin := startWith(t, body{
		"saml_enabled": "true", "saml_metadata_url": "https://id.example.net", "saml_root_url": "https://boot.example.net",
		"saml_private_key": "sealed:none", "saml_certificate": "none",
	})
	is := apptest.Read[way](admin.Get(all + "/saml").Is(200))
	check.Equal(t, "how it is", []any{is.Health.State, is.Health.Steps[0].Title, is.Health.how(), is.Certificate == nil}, []any{"failing", "It can’t be used as it is set up", "settings failed", true})
}

// The key that all of it is sealed with lies beside the folder that any machine can fetch from.
func TestNobodyFetchesTheKeyThatSecretsAreSealedWith(t *testing.T) {
	var data string
	server, admin := start(t, func(c *config.Config) { data = c.DataDir })
	admin.Patch(all+"/directory", directoryAt(company(t).Address())).Is(200)
	key := strings.TrimSpace(string(check.Must[[]byte](t)(os.ReadFile(filepath.Join(data, "auth-encryption.key")))))
	check.Equal(t, "how long it is", len(key), 44)

	check.OK(t, os.WriteFile(filepath.Join(data, "media", "vmlinuz"), []byte("a kernel"), 0o600))
	check.Equal(t, "what machines do fetch", string(server.Client().Get("/media/vmlinuz").Is(200).Body), "a kernel")

	const file = "auth-encryption.key"
	for _, path := range []string{
		"/media/" + file, "/media/../" + file, "/media/%2e%2e/" + file, "/media/%2e%2e%2f" + file, "/media/..%5c" + file, "/media//" + filepath.Join(data, file),
		"/media/debian/../../" + file, "/boot/../" + file, "/" + file, "/../" + file, "/data/" + file, "/assets/../../" + file,
	} {
		for _, who := range []*apptest.Client{server.Client(), admin} {
			if answer := who.Get(path); strings.Contains(string(answer.Body), key) {
				t.Errorf("%s has the key", path)
			}
		}
	}
	check.Lacks(t, string(admin.Get(all).Is(200).Body)+string(admin.Get(all+"/directory").Is(200).Body)+string(admin.Get("/api/v1/settings/general").Is(200).Body)+server.Said(), key)
}

// What a cloud keeps for its own computers is at such an address, and an answer that is no
// metadata is shown to whoever tries it.
func TestNoTrialReadsWhatOnlyThisServerCanReach(t *testing.T) {
	_, admin := start(t)
	is := apptest.Read[tried](admin.Post(all+"/saml/try", map[string]any{"settings": body{"saml_metadata_url": "http://169.254.169.254/latest/meta-data/iam/security-credentials/"}}).Is(200))
	check.Equal(t, "how far it comes", is.how(), "metadata failed, provider not_reached, certificate not_reached")
	check.Contains(t, is.Steps[0].Detail, "169.254.169.254 is not an address that anything is fetched from.")
}

// The server runs here, so that it looks after its ways by itself.
func TestAWayThatDoesNotWorkIsSeenWithoutAnybodyAsking(t *testing.T) {
	var up atomic.Bool
	issuer := oidcissuer.Start(t, oidcissuer.Config{Instead: func(w http.ResponseWriter, _ *http.Request) bool {
		if !up.Load() {
			w.WriteHeader(http.StatusBadGateway)
		}
		return !up.Load()
	}})
	server, admin := startWith(t, body{
		"oidc_enabled": "true", "oidc_issuer": issuer.URL, "oidc_client_id": "netboot", "oidc_redirect_url": "http://example.com/api/v1/sso/oidc/callback",
	})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.App.Run(ctx) }()
	defer func() { stop(); check.OK(t, <-done) }()

	var is way
	for began := time.Now(); is.Health.State != "failing"; time.Sleep(time.Millisecond) {
		check.True(t, "it is asked", time.Since(began) < 20*time.Second)
		is = apptest.Read[way](admin.Get(all + "/oidc").Is(200))
	}
	check.Equal(t, "how far one comes", is.Health.how(), "reach passed, discover failed")
	check.Equal(t, "what does not work", is.Health.Steps[1].Title, "It does not say how people sign in")
	check.Contains(t, is.Health.Steps[1].Detail, "502")
	check.Equal(t, "what to look at", is.Health.Says, "Is that the address that its .well-known/openid-configuration is under?")
	up.Store(true)
	got := apptest.Read[overview](admin.Post(all, nil).Is(200))
	check.Equal(t, "how it is when it is asked again", got.Ways[0].Health.State, "working")
	check.Equal(t, "what is wrong then", got.Ways[0].Health.how()+got.Ways[0].Health.Says, "")
}
