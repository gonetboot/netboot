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
	"net/http"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/ldapserver"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

// somebody is what a server makes of whoever a test asks about.
type somebody struct {
	here  string // whose password is here
	user  *models.User
	wrong error
	asked *accounts.Outsider
}

func (s *somebody) KeptHere(_ context.Context, name string) (bool, error) { return name == s.here, nil }

func (s *somebody) WouldBe(_ context.Context, who accounts.Outsider) (*models.User, error) {
	s.asked = &who
	if s.user == nil && s.wrong == nil {
		return &models.User{Username: who.Username, Role: who.Role}, nil
	}
	return s.user, s.wrong
}

// how is a trial in short.
func how(tried *ways.Tried) (steps string) {
	for _, step := range tried.Steps {
		steps += step.Name + " " + string(step.State) + ", "
	}
	return strings.TrimSuffix(steps, ", ")
}

func TestADirectoryIsTriedStepByStep(t *testing.T) {
	h := start(t)
	there := ldapserver.Start(t, company())
	good := directoryAt(there.Address())
	demanding := ldapserver.Start(t, ldapserver.Config{Instead: func(string) (ldapserver.Result, bool) {
		return ldapserver.Result{Code: 8, Message: "BindSimple: Transport encryption required."}, true
	}})
	const passed, found = "reach passed, bind passed", "reach passed, bind passed, person passed"
	for name, one := range map[string]struct {
		changes        texts
		name, password string
		people         somebody
		how            string
		good           bool
		says           string
	}{
		"nobody in particular": {good, "", "", somebody{}, passed + ", person not_reached", true, "It works so far. With somebody’s name, it says whether they would get in."},
		"somebody":             {good, " farah ", farahPW, somebody{}, found + ", password passed, groups passed", true, "farah would sign in as an operator."},
		"without a password":   {good, "farah", "", somebody{}, found + ", groups passed", true, "farah would sign in as an operator, with the right password."},
		"a wrong password":     {good, "farah", "wrong", somebody{}, found + ", password failed, groups not_reached", false, "Everything else is right. Type their password again."},
		"nobody there":         {good, "nobody", "x", somebody{}, passed + ", person failed, password not_reached, groups not_reached", false, "Is that what they sign in with there, and is that where people are?"},
		"a wrong account": {
			with(good, "directory_bind_password", "wrong"), "farah", "", somebody{},
			"reach passed, bind failed, person not_reached, groups not_reached", false, "Are that account and its password right?",
		},
		"one that wants to be asked over TLS": {
			with(good, "directory_url", demanding.Address()), "farah", farahPW, somebody{},
			"reach passed, bind failed, person not_reached, password not_reached, groups not_reached", false,
			"Turn on StartTLS, or give an address that begins with ldaps://.",
		},
		"nothing there": {
			with(good, "directory_url", "ldap://127.0.0.1:1"), "", "", somebody{},
			"reach failed, bind not_reached, person not_reached", false, "Is the address right, and may this server reach port 1 there?",
		},
		"an account here": {
			good, "farah", farahPW, somebody{here: "farah"}, passed + ", person not_reached", false,
			"farah has an account whose password is kept here, so the directory is never asked about that name.",
		},
		"somebody who is stopped": {
			good, "farah", farahPW, somebody{wrong: apierr.Forbidden("This account can’t sign in here any more.")}, found + ", password passed, groups passed", false,
			"They would not get in, but be told: “This account can’t sign in here any more.”",
		},
		"somebody who is called something else here": {
			good, "farah", farahPW, somebody{user: &models.User{Username: "farah.n", Role: models.RoleAdmin}}, found + ", password passed, groups passed", true, "farah.n would sign in as an admin.",
		},
	} {
		tried, err := h.TryDirectory(t.Context(), one.changes, one.name, one.password, &one.people)
		check.OK(t, err)
		check.Equal(t, name+": how far it went", how(tried), one.how)
		check.Equal(t, name+": what that comes to", []any{tried.Says, tried.Good}, []any{one.says, one.good})
	}
	check.Equal(t, "what was saved", len(h.rows()), 0)
	check.Equal(t, "what is in its folder", len(files(t, h.folder)), 0)
	check.Equal(t, "nothing is on", h.Way(models.SourceDirectory).State, ways.Off)
	before := len(there.Asked())
	_ = check.Must[*ways.Tried](t)(h.TryDirectory(t.Context(), good, " Farah ", farahPW, &somebody{here: "Farah"}))
	check.Equal(t, "what it was asked about a name that is kept here", there.Asked()[before:], []string{"bind " + account})
	check.True(t, "the log has no password", !strings.Contains(h.said(), farahPW) && !strings.Contains(h.said(), bindPW))

	broken := &somebody{wrong: testsupport.ErrDatabase}
	_, err := h.TryDirectory(t.Context(), good, "farah", farahPW, broken)
	check.Fails(t, err, "the database went away")
	_, err = h.TryDirectory(t.Context(), good, "farah", farahPW, &database{})
	check.Fails(t, err, "the database went away")
	_, err = h.TryDirectory(t.Context(), with(good, "directory_url", "dc", "directory_timeout", "soon"), "", "", nobody)
	check.Equal(t, "what is wrong, each at its field", len(apierr.FieldsOf(err)), 2)
	_, err = h.TryDirectory(t.Context(), with(good, "directory_bind_password", strings.Repeat("a", 1001)), "", "", nobody)
	check.Field(t, err, "directory_bind_password", "1000 characters")
}

// database is one that is not there to be asked.
type database struct{ somebody }

func (*database) KeptHere(context.Context, string) (bool, error) {
	return false, testsupport.ErrDatabase
}

func TestWhatIsTriedIsWhatIsOnThePageAndTheRestAsItWasSaved(t *testing.T) {
	h := start(t)
	there := ldapserver.Start(t, company())
	h.save(models.SourceDirectory, directoryAt(there.Address()))
	who := &somebody{}
	tried := check.Must[*ways.Tried](t)(h.TryDirectory(t.Context(), texts{"directory_group_roles": "cn=staff" + groups + "=viewer"}, "farah", "", who))
	check.Equal(t, "with other groups", tried.Says, "farah would sign in as a viewer, with the right password.")
	check.Equal(t, "whom the server was asked about", []any{who.asked.Source, who.asked.Subject}, []any{models.SourceDirectory, "f1"})
	check.Equal(t, "what counts", h.set.Now().Directory.Roles.ByGroup[0].Role, models.RoleAdmin)

	tried = check.Must[*ways.Tried](t)(h.TryDirectory(t.Context(), texts{"directory_bind_dn": ""}, "", "", nobody))
	check.Equal(t, "without the account", tried.Steps[1].Title, "There is no bind account, so it has to let anybody look")
	check.Equal(t, "what the directory was sent for that", len(there.Asked()), 2)
	check.True(t, "its password is still there", h.set.Now().Directory.BindPassword.There())
}

func TestAnIssuerIsTriedWithoutAnybodySigningIn(t *testing.T) {
	h := start(t)
	at := issuer(t)
	odd := issuer(t, func(c *oidcissuer.Config) {
		c.Instead = func(w http.ResponseWriter, _ *http.Request) bool { _, _ = io.WriteString(w, "a page"); return true }
	})
	for name, one := range map[string]struct {
		changes texts
		how     string
		good    bool
		says    string
	}{
		"with a secret":     {issuerAt(at.URL), "reach passed, discover passed", true, "People would be sent there, and come back signed in. The client secret is only tried when somebody does."},
		"a public client":   {with(issuerAt(at.URL), "oidc_client_secret", ""), "reach passed, discover passed", true, "People would be sent there, and come back signed in."},
		"nobody has a role": {with(issuerAt(at.URL), "oidc_group_roles", ""), "reach passed, discover passed", false, "People would be sent there, and nobody would get in: no group has a role yet."},
		"everybody has one": {with(issuerAt(at.URL), "oidc_group_roles", "", "oidc_default_role", "viewer"), "reach passed, discover passed", true, "People would be sent there, and come back signed in. The client secret is only tried when somebody does."},
		"something else":    {issuerAt(odd.URL), "reach passed, discover failed", false, "Is that the address that its .well-known/openid-configuration is under?"},
		"nothing there":     {issuerAt("http://127.0.0.1:1"), "reach failed, discover not_reached", false, "Is the issuer right, and may this server reach port 1 there?"},
	} {
		tried := check.Must[*ways.Tried](t)(h.TryOIDC(t.Context(), one.changes))
		check.Equal(t, name, []any{how(tried), tried.Good, tried.Says}, []any{one.how, one.good, one.says})
	}
	check.Equal(t, "what the issuer was asked", at.Asked()[0], "GET /.well-known/openid-configuration")
	check.Equal(t, "what was saved", len(h.rows()), 0)
	check.Code(t, second(h.TryOIDC(t.Context(), texts{"oidc_enabled": "true"})), apierr.CodeInvalid)
}

func TestAWayCanHaveItsCertificateFromAnAuthorityOfOnesOwn(t *testing.T) {
	h := start(t)
	id := issuer(t, func(c *oidcissuer.Config) { c.Encrypted = true })
	idp := samlidp.Start(t, samlidp.Config{Encrypted: true})
	encrypted := company()
	encrypted.StartTLS = true
	people := ldapserver.Start(t, encrypted)
	directory := func(ctx context.Context, changes texts) (*ways.Tried, error) {
		return h.TryDirectory(ctx, with(changes, "directory_start_tls", "true"), "", "", nobody)
	}
	for name, one := range map[string]struct {
		try       func(context.Context, texts) (*ways.Tried, error)
		is        texts
		authority string
	}{
		"oidc_ca_certificate":      {func(ctx context.Context, to texts) (*ways.Tried, error) { return h.TryOIDC(ctx, to) }, issuerAt(id.URL), id.Authority()},
		"saml_ca_certificate":      {func(ctx context.Context, to texts) (*ways.Tried, error) { return h.TrySAML(ctx, to) }, providerAt(idp.URL), idp.Authority()},
		"directory_ca_certificate": {directory, directoryAt(people.Address()), people.Authority()},
	} {
		tried := check.Must[*ways.Tried](t)(one.try(t.Context(), one.is))
		check.True(t, name+": it does not work", tried.Steps.Stopped().Name != "")
		check.Equal(t, name+": what to do about it", tried.Says, "Is its certificate from an authority of your own? Then paste that of the authority under Seldom needed.")
		tried = check.Must[*ways.Tried](t)(one.try(t.Context(), with(one.is, name, one.authority)))
		check.Equal(t, name+": where it stops with that", tried.Steps.Stopped(), signin.Step{})
	}

	h.save(models.SourceOIDC, with(issuerAt(id.URL), "oidc_ca_certificate", id.Authority()))
	check.OK(t, third(goThere(h, id)))
	// Whoever another one vouches for would be sent the secret.
	check.Field(t, h.Save(t.Context(), models.SourceOIDC, texts{"oidc_ca_certificate": ""}), "oidc_client_secret", "Type it again.")
}

func TestAProviderIsTriedWithoutAnybodySigningIn(t *testing.T) {
	h := start(t)
	at := samlidp.Start(t, samlidp.Config{})
	us := samlidp.Start(t, samlidp.Config{Says: func(is string) string { return strings.ReplaceAll(is, "IDPSSODescriptor", "SPSSODescriptor") }})
	old := samlidp.Start(t, samlidp.Config{Says: func(is string) string { return strings.ReplaceAll(is, `use="signing"`, `use="encryption"`) }})
	there := strings.TrimPrefix(strings.TrimSuffix(at.URL, "/metadata"), "http://")
	const all = "metadata passed, provider passed, certificate passed"
	for name, one := range map[string]struct {
		changes texts
		how     string
		good    bool
		says    string
	}{
		"at an address":     {providerAt(at.URL), all, true, "People would be sent to " + there + "/sso, and come back signed in."},
		"pasted":            {with(providerAt(""), "saml_metadata_xml", at.Metadata()), all, true, "People would be sent to " + there + "/sso, and come back signed in."},
		"nobody has a role": {with(providerAt(at.URL), "saml_group_roles", ""), all, false, "People would be sent to " + there + "/sso, and nobody would get in: no group has a role yet."},
		"our own":           {providerAt(us.URL), "metadata passed, provider failed, certificate not_reached", false, "Is that the metadata of your identity provider?"},
		"no certificate":    {providerAt(old.URL), "metadata passed, provider passed, certificate failed", false, "Your identity provider needs a certificate that is good today, and has to say so in its metadata."},
		"nothing there":     {providerAt("http://127.0.0.1:1"), "metadata failed, provider not_reached, certificate not_reached", false, "Is the address right, and may this server reach port 1 there?"},
	} {
		tried := check.Must[*ways.Tried](t)(h.TrySAML(t.Context(), one.changes))
		check.Equal(t, name, []any{how(tried), tried.Good, tried.Says}, []any{one.how, one.good, one.says})
	}
	check.Equal(t, "what was saved", len(h.rows()), 0)
	tried := check.Must[*ways.Tried](t)(h.TryDirectory(t.Context(), directoryAt("ldaps://127.0.0.1"), "", "", nobody))
	check.Equal(t, "an address without a port", []any{tried.Steps[0].State, tried.Says}, []any{signin.Failed, "Is the address right, and may this server reach port 636 there?"})
}
