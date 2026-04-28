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
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/ldapserver"
	"github.com/gonetboot/netboot/testsupport/oidcissuer"
)

// nobody is what a test tries a way out with that is not about people.
var nobody ways.People

// rows is all that is in the database about the settings.
func (h *here) rows() map[string]string {
	h.t.Helper()
	var all []models.Setting
	check.OK(h.t, h.db.Find(&all).Error)
	rows := map[string]string{}
	for _, one := range all {
		rows[one.Name] = one.Value
	}
	return rows
}

func with(changes texts, more ...string) texts {
	changes = maps.Clone(changes)
	for i := 0; i < len(more); i += 2 {
		changes[more[i]] = more[i+1]
	}
	return changes
}

func TestASecretIsKeptSealedAndShownToNobody(t *testing.T) {
	h := start(t)
	there, at := ldapserver.Start(t, company()), issuer(t)
	h.save(models.SourceDirectory, directoryAt(there.Address()))
	h.save(models.SourceOIDC, issuerAt(at.URL))
	h.save(models.SourceSAML, providerAt("http://127.0.0.1:1/metadata"))
	rows := h.rows()
	for _, name := range []string{"directory_bind_password", "oidc_client_secret", "saml_private_key"} {
		check.True(t, name+" is sealed", strings.HasPrefix(rows[name], "sealed:"))
	}
	var shown strings.Builder
	for _, one := range h.All() {
		check.OK(t, json.NewEncoder(&shown).Encode(one))
	}
	for _, section := range []settings.Section{settings.Directory, settings.OIDC, settings.SAML} {
		said, _ := h.set.Texts(section)
		check.OK(t, json.NewEncoder(&shown).Encode(said))
	}
	fmt.Fprintf(&shown, "%+v %s", h.set.Now(), h.said())
	for _, secret := range []string{bindPW, clientSecret, "PRIVATE KEY"} {
		check.Lacks(t, fmt.Sprint(rows), secret)
		check.Lacks(t, shown.String(), secret)
	}
	// It is still good for what it is there for, also after a restart.
	for _, h := range []*here{h, h.again("", nil)} {
		h.AskAll(t.Context())
		check.Equal(t, "the directory", h.Way(models.SourceDirectory).State, ways.Working)
		check.OK(t, second(h.Directory().SignIn(t.Context(), "farah", farahPW)))
		check.Equal(t, "the issuer", signIn(h, at).Username, "farah")
	}
}

func TestASecretStaysUntilAnotherIsTypedOrItIsTakenAway(t *testing.T) {
	h := start(t)
	at := issuer(t)
	h.save(models.SourceOIDC, issuerAt(at.URL))
	first := h.rows()["oidc_client_secret"]
	h.save(models.SourceOIDC, texts{"oidc_name": "Work", "oidc_scopes": "openid groups"})
	check.Equal(t, "what is kept", h.rows()["oidc_client_secret"], first)
	h.save(models.SourceOIDC, texts{"oidc_client_secret": "another"})
	_, _, err := goThere(h, at)
	check.Code(t, err, apierr.CodeUnavailable) // The issuer does not take it.
	h.save(models.SourceOIDC, texts{"oidc_client_secret": clientSecret})
	check.OK(t, third(goThere(h, at)))
	h.save(models.SourceOIDC, texts{"oidc_client_secret": ""})
	check.Equal(t, "what is kept of it", h.rows()["oidc_client_secret"], "")
	check.True(t, "there is none", !h.set.Now().OIDC.ClientSecret.There())

	h.save(models.SourceDirectory, directoryAt("ldaps://dc.example.net"))
	check.Field(t, h.Save(t.Context(), models.SourceDirectory, texts{"directory_bind_password": ""}), "directory_bind_password", "The bind account needs its password.")
	h.save(models.SourceDirectory, texts{"directory_bind_dn": ""})
	check.Equal(t, "without the account, its password goes as well", h.rows()["directory_bind_password"], "")
	check.Field(t, h.Save(t.Context(), models.SourceDirectory, texts{"directory_bind_password": bindPW}), "directory_bind_dn", "needs the account that it belongs to")
	check.Field(t, h.Save(t.Context(), models.SourceDirectory, texts{"directory_bind_password": strings.Repeat("a", 1001)}), "directory_bind_password", "1000 characters at most")
}

// Whoever can change a page, or has got hold of an admin's session, would have it sent to
// themself by naming a server of their own.
func TestASecretGoesOnlyWhereItWasTypedFor(t *testing.T) {
	h := start(t)
	theirs := ldapserver.Start(t, company())
	h.save(models.SourceDirectory, directoryAt("ldap://dc.example.net"))
	attacks := map[string]string{
		"directory_url": theirs.Address(), "directory_bind_dn": farahDN, "directory_start_tls": "true",
		"directory_insecure_skip_verify": "true", "directory_ca_certificate": theirs.Authority(),
	}
	for name, attack := range attacks {
		change := texts{name: attack}
		check.Field(t, h.Save(t.Context(), models.SourceDirectory, change), "directory_bind_password", "Type it again.")
		check.Field(t, h.Save(t.Context(), models.SourceDirectory, with(change, "directory_enabled", "false")), "directory_bind_password", "Type it again.")
		_, err := h.TryDirectory(t.Context(), change, "", "", nobody)
		check.Field(t, err, "directory_bind_password", "Type it again.")
	}
	check.Equal(t, "what came to a server of their own", len(theirs.Asked()), 0)
	h.save(models.SourceDirectory, texts{"directory_url": theirs.Address(), "directory_bind_password": bindPW})
	h.AskAll(t.Context())
	check.Equal(t, "with the password typed for it", theirs.Asked(), []string{"bind " + account})

	at := issuer(t)
	h.save(models.SourceOIDC, issuerAt("https://id.example.net"))
	change := texts{"oidc_issuer": at.URL}
	check.Field(t, h.Save(t.Context(), models.SourceOIDC, change), "oidc_client_secret", "Type it again.")
	_, err := h.TryOIDC(t.Context(), change)
	check.Field(t, err, "oidc_client_secret", "Type it again.")
	check.Equal(t, "what came to an issuer of their own", len(at.Asked()), 0)
	h.save(models.SourceOIDC, texts{"oidc_issuer": "https://id.example.net/"}) // which is the same one
	h.save(models.SourceOIDC, texts{"oidc_issuer": at.URL, "oidc_client_secret": clientSecret})
	check.OK(t, third(goThere(h, at)))
}

// Not even whoever can write to the database can have one sent somewhere else.
func TestASecretOpensInNoOtherPlaceAndWithNoOtherKey(t *testing.T) {
	h := start(t)
	theirs := ldapserver.Start(t, company())
	h.save(models.SourceDirectory, directoryAt("ldaps://dc.example.net"))
	h.save(models.SourceOIDC, issuerAt("https://id.example.net"))
	put := func(name, value string) {
		check.OK(t, h.db.Model(&models.Setting{}).Where("name = ?", name).Update("value", value).Error)
		check.OK(t, h.set.Refresh(t.Context()))
	}
	was := h.rows()
	put("directory_url", theirs.Address())
	is := h.Way(models.SourceDirectory)
	check.Equal(t, "how it is", is.State, ways.Failing)
	check.Contains(t, is.Steps.Stopped().Detail, "directory_bind_password: What was saved can’t be used.")
	put("directory_url", was["directory_url"])
	check.Equal(t, "how it is again", h.Way(models.SourceDirectory).State, ways.Waiting)
	put("directory_bind_password", was["oidc_client_secret"])
	check.Equal(t, "with that of the issuer", h.Way(models.SourceDirectory).State, ways.Failing)
	check.Equal(t, "what came to a server of their own", len(theirs.Asked()), 0)
	put("directory_bind_password", was["directory_bind_password"])

	elsewhere := h.again("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", nil)
	for _, source := range []models.Source{models.SourceDirectory, models.SourceOIDC} {
		check.Equal(t, "how it is with another key", elsewhere.Way(source).State, ways.Failing)
	}
	// What is no worse for a change does not keep anybody from making it.
	elsewhere.save(models.SourceDirectory, texts{"directory_attr_email": "mail"})
	elsewhere.save(models.SourceDirectory, texts{"directory_url": theirs.Address(), "directory_bind_password": bindPW})
	elsewhere.AskAll(t.Context())
	check.Equal(t, "once it was typed again", elsewhere.Way(models.SourceDirectory).State, ways.Working)
}

func TestWithoutAKeyToSealWithNothingIsSaved(t *testing.T) {
	h := start(t)
	check.OK(t, os.WriteFile(h.folder+"/auth-encryption.key", []byte("this is no key"), 0o600))
	h = h.again("", nil)
	err := h.Save(t.Context(), models.SourceDirectory, directoryAt("ldaps://dc.example.net"))
	check.Code(t, err, apierr.CodeUnavailable)
	check.Contains(t, err.Error(), h.folder+"/auth-encryption.key")
	check.Equal(t, "what was saved", len(h.rows()), 0)
	h.save(models.SourceDirectory, texts{"directory_enabled": "true", "directory_url": "ldaps://dc.example.net", "directory_base_dn": people}) // which has nothing to seal
	h.save(models.SourceOIDC, with(issuerAt(issuer(t).URL), "oidc_client_secret", ""))
	check.Code(t, third(h.BeginOIDC(t.Context(), ways.Back{})), apierr.CodeUnavailable)
	check.Code(t, h.Save(t.Context(), models.SourceSAML, providerAt("https://id.example.net")), apierr.CodeUnavailable)
}

func TestWhatWouldNotWorkIsRefusedAndWhatIsUnfinishedIsNotWhileItIsOff(t *testing.T) {
	h := start(t)
	metadata := `<EntityDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata" entityID="us"><SPSSODescriptor/></EntityDescriptor>`
	for _, one := range []struct {
		source  models.Source
		changes texts
		wrong   texts // the field, and what is said there
	}{
		{models.SourceDirectory, texts{"directory_enabled": "true"}, texts{"directory_url": "ldaps://dc.example.com", "directory_base_dn": "ou=people"}},
		{models.SourceDirectory, with(directoryAt("https://dc.example.net"), "directory_base_dn", "people"), texts{"directory_url": "ldaps://", "directory_base_dn": "ou=people"}},
		{models.SourceDirectory, with(directoryAt("ldap://dc"), "directory_bind_password", ""), texts{"directory_bind_password": "needs its password"}},
		{models.SourceDirectory, with(directoryAt("ldap://dc"), "directory_user_filter", "(uid=farah)"), texts{"directory_user_filter": "%s"}},
		{models.SourceDirectory, with(directoryAt("ldap://dc"), "directory_user_filter", "(uid=%s"), texts{"directory_user_filter": "not a filter"}},
		{models.SourceDirectory, with(directoryAt("ldap://dc"), "directory_timeout", "1s"), texts{"directory_timeout": "between 2 and 60"}},
		{models.SourceDirectory, with(directoryAt("ldap://dc"), "directory_ca_certificate", "nonsense"), texts{"directory_ca_certificate": "not a certificate"}},
		{models.SourceDirectory, with(directoryAt("ldap://dc"), "directory_group_roles", "netboot-admins=admin"), texts{"directory_group_roles": "“netboot-admins” is not the whole name"}},
		{models.SourceDirectory, texts{"directory_url": "dc.example.net", "directory_group_roles": "cn=a,dc=b=root"}, texts{"directory_url": "ldaps://", "directory_group_roles": "none of the roles"}},
		{models.SourceOIDC, texts{"oidc_enabled": "true"}, texts{"oidc_issuer": "https://", "oidc_client_id": "client ID", "oidc_redirect_url": "https://"}},
		{models.SourceOIDC, with(issuerAt("ftp://id.example.net"), "oidc_redirect_url", "/callback"), texts{"oidc_issuer": "https://", "oidc_redirect_url": "https://"}},
		{models.SourceSAML, texts{"saml_enabled": "true"}, texts{"saml_metadata_url": "metadata is needed", "saml_root_url": "https://"}},
		{models.SourceSAML, with(providerAt("id.example.net"), "saml_root_url", "netboot"), texts{"saml_metadata_url": "https://", "saml_root_url": "https://"}},
		{models.SourceSAML, with(providerAt(""), "saml_metadata_xml", metadata), texts{"saml_metadata_xml": "not the metadata of an identity provider"}},
		{models.SourceSAML, with(providerAt("https://id.example.net"), "saml_metadata_xml", metadata), texts{"saml_metadata_xml": "only one of them"}},
	} {
		err := h.Save(t.Context(), one.source, one.changes)
		check.Equal(t, fmt.Sprint(one.changes, ": how much is wrong: ", err), len(apierr.FieldsOf(err)), len(one.wrong))
		for name, says := range one.wrong {
			check.Field(t, err, name, says)
		}
	}
	check.Equal(t, "what was saved", len(h.rows()), 0)

	h.save(models.SourceDirectory, texts{"directory_url": "ldaps://dc.example.net", "directory_bind_dn": account})
	h.save(models.SourceOIDC, texts{"oidc_client_id": "netboot", "oidc_client_secret": clientSecret})
	h.save(models.SourceSAML, texts{"saml_name": "SAML"})
	check.Equal(t, "which are set up", []bool{h.Way(models.SourceDirectory).SetUp, h.Way(models.SourceOIDC).SetUp, h.Way(models.SourceSAML).SetUp}, []bool{true, true, false})
	check.Field(t, h.Save(t.Context(), models.SourceDirectory, texts{"directory_enabled": "true"}), "directory_base_dn", "ou=people")
	for _, name := range []string{"saml_private_key", "saml_certificate", "directory_url"} { // The first two only this server makes.
		check.Code(t, h.Save(t.Context(), models.SourceSAML, texts{name: "x"}), apierr.CodeBadRequest)
		_, err := h.TrySAML(t.Context(), texts{name: "x"})
		check.Code(t, err, apierr.CodeBadRequest)
	}
}

func TestWhatTheEnvironmentSaysWinsAndIsNeverSaved(t *testing.T) {
	h := start(t)
	at := issuer(t)
	h.save(models.SourceOIDC, issuerAt("https://id.example.net"))
	saved := h.rows()
	set := h.again("", texts{"OIDC_ISSUER": at.URL, "OIDC_CLIENT_SECRET": clientSecret, "OIDC_ENABLED": "true"})
	check.Equal(t, "who signs in", signIn(set, at).Username, "farah")
	check.Field(t, set.Save(t.Context(), models.SourceOIDC, texts{"oidc_client_secret": "typed"}), "oidc_client_secret", "OIDC_CLIENT_SECRET says this")
	_, err := set.TryOIDC(t.Context(), texts{"oidc_client_secret": "typed"})
	check.Field(t, err, "oidc_client_secret", "OIDC_CLIENT_SECRET says this")
	tried := check.Must[*ways.Tried](t)(set.TryOIDC(t.Context(), texts{"oidc_name": "Work"}))
	check.True(t, "it can be tried: "+tried.Says, tried.Good)
	set.save(models.SourceOIDC, texts{"oidc_name": "Work"})
	check.Equal(t, "what is saved", h.again("", nil).rows(), with(saved, "oidc_name", "Work"))
	check.Equal(t, "what counts without it", h.again("", nil).set.Now().OIDC.Issuer, "https://id.example.net")
}

func TestWhoeverSetsAWayUpIsToldWhatIsThereAndNoSecret(t *testing.T) {
	h := start(t)
	where, used := h.EncryptedWith()
	check.Equal(t, "the key before there is anything to encrypt", []any{where, used}, []any{h.folder + "/auth-encryption.key", false})
	h.save(models.SourceDirectory, directoryAt("ldaps://dc.example.net"))
	_, used = h.EncryptedWith()
	check.True(t, "there is a password", used)

	texts, fixed, secrets := h.Settings(models.SourceDirectory)
	check.Equal(t, "the address", texts["directory_url"], "ldaps://dc.example.net")
	check.Equal(t, "what the environment says", len(fixed), 0)
	check.Equal(t, "the secrets", secrets, map[string]bool{"directory_bind_password": true})
	for name := range secrets {
		_, there := texts[name]
		check.True(t, "it is not among the settings", !there)
	}
	_, _, secrets = h.Settings(models.SourceSAML)
	check.Equal(t, "the secrets that somebody types for SAML", len(secrets), 0)

	set := h.again("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", map[string]string{"OIDC_ISSUER": "https://id.example.net", "OIDC_CLIENT_SECRET": clientSecret})
	_, fixed, secrets = set.Settings(models.SourceOIDC)
	check.Equal(t, "what the environment says then", fixed, map[string]string{"oidc_issuer": "OIDC_ISSUER", "oidc_client_secret": "OIDC_CLIENT_SECRET"})
	check.True(t, "there is a secret", secrets["oidc_client_secret"])
	where, _ = set.EncryptedWith()
	check.Equal(t, "where the key is then", where, "AUTH_ENCRYPTION_KEY")
}

func TestAProviderSendsPeopleBackToWhereItWasSetUpFrom(t *testing.T) {
	h := start(t)
	const at, before = "http://10.20.0.5:8080", "https://netboot.example.net"
	for _, one := range []struct {
		source  models.Source
		changes texts
		want    texts
	}{
		{models.SourceOIDC, nil, texts{"oidc_redirect_url": at + "/api/v1/sso/oidc/callback"}},
		{models.SourceOIDC, texts{"oidc_name": "Work", "oidc_redirect_url": " "}, texts{"oidc_name": "Work", "oidc_redirect_url": at + "/api/v1/sso/oidc/callback"}},
		{models.SourceOIDC, texts{"oidc_redirect_url": before}, texts{"oidc_redirect_url": before}},
		{models.SourceSAML, texts{"saml_name": "Work"}, texts{"saml_name": "Work", "saml_root_url": at}},
		{models.SourceDirectory, texts{"directory_url": "ldaps://dc"}, texts{"directory_url": "ldaps://dc"}},
	} {
		check.Equal(t, "what is saved", h.Reached(one.source, one.changes, at), one.want)
	}
	h.save(models.SourceSAML, texts{"saml_root_url": before})
	check.Equal(t, "once somebody has said it", h.Reached(models.SourceSAML, texts{"saml_name": "Work"}, at), texts{"saml_name": "Work"})
	check.Equal(t, "until they take it back", h.Reached(models.SourceSAML, texts{"saml_root_url": ""}, at), texts{"saml_root_url": at})
	set := h.again("", texts{"OIDC_REDIRECT_URL": before + "/api/v1/sso/oidc/callback", "SAML_ROOT_URL": before + "/"})
	check.Equal(t, "or the environment does", set.Reached(models.SourceOIDC, texts{}, at), texts{})

	for _, one := range []struct {
		h        *here
		source   models.Source
		saved    texts
		sentBack string
	}{
		{set, models.SourceOIDC, nil, before},
		{set, models.SourceSAML, nil, before},
		{h, models.SourceOIDC, nil, ""},
		{h, models.SourceDirectory, nil, ""},
		{h, models.SourceOIDC, texts{"oidc_redirect_url": at + "/api/v1/sso/oidc/callback/"}, at},
		{h, models.SourceOIDC, texts{"oidc_redirect_url": before + "/netboot/api/v1/sso/oidc/callback"}, ""}, // Which this server cannot send anybody to.
		{h, models.SourceSAML, texts{"saml_root_url": before + "/netboot"}, ""},
	} {
		if one.saved != nil {
			one.h.save(one.source, one.saved)
		}
		check.Equal(t, "where people come back to", one.h.SentBackTo(one.source), one.sentBack)
	}
}

func signIn(h *here, at *oidcissuer.Issuer) (who person) {
	h.t.Helper()
	who, _, err := goThere(h, at)
	check.OK(h.t, err)
	return who
}
