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

package settings_test

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestNobodySignsInFromElsewhereUntilSomebodySaysSo(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), nil)
	check.Equal(t, "the directory", s.Now().Directory, settings.DirectoryWay{})
	check.Equal(t, "the OpenID Connect provider", s.Now().OIDC, settings.OIDCWay{})
	check.Equal(t, "the SAML provider", s.Now().SAML, settings.SAMLWay{})
	for _, section := range []settings.Section{settings.Directory, settings.OIDC, settings.SAML} {
		said, _ := s.Texts(section)
		for name, text := range said {
			check.Equal(t, name, text, map[bool]string{true: "false"}[strings.HasSuffix(name, "_enabled") || name == "directory_start_tls" || name == "directory_insecure_skip_verify"])
		}
	}
}

func TestAWayToSignInIsKeptTheOneWayItIsWritten(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	s := start(t, gdb, nil)
	save := func(section settings.Section, changes texts) {
		t.Helper()
		check.OK(t, s.Save(t.Context(), section, changes))
	}
	save(settings.Directory, texts{
		"directory_enabled": "1", "directory_url": " ldaps://dc.example.net ", "directory_start_tls": "True", "directory_insecure_skip_verify": "true",
		"directory_ca_certificate": `-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----`, "directory_bind_dn": "cn=netboot,dc=example,dc=net",
		"directory_base_dn": "dc=example,dc=net", "directory_user_filter": "(uid=%s)", "directory_attr_username": "uid", "directory_attr_email": "mail",
		"directory_attr_full_name": "cn", "directory_default_role": "Viewer", "directory_timeout": "15",
		"directory_group_roles": " cn=admins, ou=groups,dc=example,dc=net = Admin ;; cn=ops,ou=groups,dc=example,dc=net=operator;",
	})
	want := settings.DirectoryWay{
		On: true, Address: "ldaps://dc.example.net", StartTLS: true, Unchecked: true, Authority: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----",
		BindAccount: "cn=netboot,dc=example,dc=net", Base: "dc=example,dc=net", Filter: "(uid=%s)", Username: "uid", Email: "mail", FullName: "cn", Wait: 15 * time.Second,
		Roles: settings.Roles{Otherwise: models.RoleViewer, ByGroup: []settings.GroupRole{
			{Group: "cn=admins, ou=groups,dc=example,dc=net", Role: models.RoleAdmin}, {Group: "cn=ops,ou=groups,dc=example,dc=net", Role: models.RoleOperator},
		}},
	}
	check.Equal(t, "the directory", s.Now().Directory, want)
	check.Equal(t, "the directory after a restart", start(t, gdb, nil).Now().Directory, want)
	said, _ := s.Texts(settings.Directory)
	check.Equal(t, "the groups as they are written", said["directory_group_roles"], "cn=admins, ou=groups,dc=example,dc=net=admin\ncn=ops,ou=groups,dc=example,dc=net=operator")
	check.Equal(t, "the time as it is written", said["directory_timeout"], "15s")

	save(settings.OIDC, texts{
		"oidc_enabled": "true", "oidc_name": " Sign in with Example ID ", "oidc_issuer": "https://id.example.net/", "oidc_client_id": "netboot",
		"oidc_redirect_url": "https://netboot.example.net/api/v1/sso/oidc/callback", "oidc_scopes": "openid,profile  groups", "oidc_username_claim": "upn",
		"oidc_groups_claim": "roles", "oidc_group_roles": "a;b=c=viewer\nboot=operator", "oidc_default_role": "",
	})
	check.Equal(t, "the OpenID Connect provider", s.Now().OIDC, settings.OIDCWay{
		On: true, Name: "Sign in with Example ID", Issuer: "https://id.example.net/", ClientID: "netboot", Redirect: "https://netboot.example.net/api/v1/sso/oidc/callback",
		Scopes: []string{"openid", "profile", "groups"}, Username: "upn", Groups: "roles",
		Roles: settings.Roles{ByGroup: []settings.GroupRole{{Group: "a;b=c", Role: models.RoleViewer}, {Group: "boot", Role: models.RoleOperator}}},
	})
	said, _ = s.Texts(settings.OIDC)
	check.Equal(t, "the scopes as they are written", said["oidc_scopes"], "openid profile groups")

	save(settings.SAML, texts{
		"saml_enabled": "true", "saml_name": "SAML", "saml_metadata_url": "https://id.example.net/metadata", "saml_metadata_xml": "", "saml_root_url": "https://netboot.example.net",
		"saml_entity_id": "urn:netboot", "saml_attr_username": "uid", "saml_attr_email": "mail", "saml_attr_full_name": "cn", "saml_attr_groups": "groups",
		"saml_group_roles": "boot=admin", "saml_default_role": "operator",
	})
	check.Equal(t, "the SAML provider", s.Now().SAML, settings.SAMLWay{
		On: true, Name: "SAML", MetadataAddress: "https://id.example.net/metadata", Address: "https://netboot.example.net", EntityID: "urn:netboot",
		Username: "uid", Email: "mail", FullName: "cn", Groups: "groups",
		Roles: settings.Roles{ByGroup: []settings.GroupRole{{Group: "boot", Role: models.RoleAdmin}}, Otherwise: models.RoleOperator},
	})
}

func TestWhatNoWayToSignInCouldBeIsRefused(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), nil)
	for _, one := range []struct {
		section    settings.Section
		name, text string
		says       string
	}{
		{settings.Directory, "directory_enabled", "yes", "true or false"},
		{settings.Directory, "directory_url", "ldaps://dc\x00", "cannot be seen"},
		{settings.Directory, "directory_base_dn", strings.Repeat("a", 1001), "1000 characters at most"},
		{settings.Directory, "directory_ca_certificate", strings.Repeat("a", 60<<10+1), "60 KB at most"},
		{settings.Directory, "directory_ca_certificate", "-----BEGIN\x00", "cannot be seen"},
		{settings.Directory, "directory_timeout", "a while", "such as 10s"},
		{settings.Directory, "directory_group_roles", "cn=admins,dc=example,dc=net", "“cn=admins,dc=example,dc=net” ends in none of the roles"},
		{settings.Directory, "directory_group_roles", "admins", "“admins” ends in none of the roles"},
		{settings.Directory, "directory_group_roles", "admins=root", "“admins=root” ends in none of the roles"},
		{settings.Directory, "directory_group_roles", " =admin", "needs the group"},
		{settings.Directory, "directory_group_roles", "ops=viewer;admins=admin;OPS=operator", "OPS is there twice"},
		{settings.Directory, "directory_group_roles", strings.Repeat("a", 60<<10) + "=admin", "60 KB at most"},
		{settings.Directory, "directory_group_roles", "a\x00b=admin", "cannot be seen"},
		{settings.Directory, "directory_default_role", "root", "viewer, operator or admin"},
		{settings.OIDC, "oidc_name", strings.Repeat("a", 61), "60 characters at most"},
		{settings.OIDC, "oidc_scopes", "openid\x07", "cannot be seen"},
		{settings.SAML, "saml_metadata_xml", strings.Repeat("a", 60<<10+1), "60 KB at most"},
		{settings.SAMLKey, "saml_private_key", "-----BEGIN PRIVATE KEY-----", "nothing that was sealed"},
	} {
		err := s.Save(t.Context(), one.section, texts{one.name: one.text})
		check.Field(t, err, one.name, one.says)
	}
}

func TestASecretIsAmongNoSettingsOfAPage(t *testing.T) {
	t.Parallel()
	const typed = "hunter2 and more"
	environment := texts{
		"DIRECTORY_BIND_PASSWORD": typed, "DIRECTORY_URL": "ldaps://dc.example.net", "DIRECTORY_BIND_DN": "cn=netboot",
		"OIDC_CLIENT_SECRET": typed, "OIDC_ISSUER": "https://id.example.net",
		"SAML_PRIVATE_KEY": `-----BEGIN PRIVATE KEY-----\nMIIE\n-----END PRIVATE KEY-----`, "SAML_CERTIFICATE": "-----BEGIN CERTIFICATE-----",
	}
	s := start(t, testsupport.OpenDB(t), environment)
	for _, section := range []settings.Section{settings.General, settings.NetworkBoot, settings.Directory, settings.OIDC, settings.SAML} {
		said, _ := s.Texts(section)
		check.Lacks(t, fmt.Sprint(said), typed)
		check.Lacks(t, fmt.Sprint(said), "PRIVATE KEY")
	}
	now := s.Now()
	for _, format := range []string{"%v", "%+v", "%s"} { // As somebody would who looks for a mistake.
		check.Lacks(t, fmt.Sprintf(format, now), typed)
		check.Lacks(t, fmt.Sprintf(format, now), "MIIE")
	}
	never := func(string) (string, error) { t.Error("nothing here is sealed"); return "", nil }
	check.Equal(t, "the bind password", check.Must[string](t)(now.Directory.BindPassword.Open(never)), typed)
	check.Equal(t, "the client secret", check.Must[string](t)(now.OIDC.ClientSecret.Open(never)), typed)
	check.Equal(t, "the private key", check.Must[string](t)(now.SAML.Key.Open(never)), "-----BEGIN PRIVATE KEY-----\nMIIE\n-----END PRIVATE KEY-----")
	check.Equal(t, "which variables say so", s.Fixed(settings.DirectoryPassword), texts{"directory_bind_password": "DIRECTORY_BIND_PASSWORD"})
	check.Field(t, s.Save(t.Context(), settings.OIDCSecret, texts{"oidc_client_secret": ""}), "oidc_client_secret", "OIDC_CLIENT_SECRET says this")
}

func TestASealedSecretIsOpenedByWhoeverHasTheKey(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	s := start(t, gdb, nil)
	check.OK(t, s.Save(t.Context(), settings.DirectoryPassword, texts{"directory_bind_password": settings.Sealed("wxyz")}))
	is := start(t, gdb, nil).Now().Directory.BindPassword
	check.True(t, "there is one", is.There())
	opened := check.Must[string](t)(is.Open(func(text string) (string, error) { return "opened " + text, nil }))
	check.Equal(t, "what it is", opened, "opened wxyz")
	check.OK(t, s.Save(t.Context(), settings.DirectoryPassword, texts{"directory_bind_password": ""}))
	check.True(t, "there is none", !s.Now().Directory.BindPassword.There())

	// One that is not sealed was not put there by this server.
	book := &logbook.Book{}
	check.OK(t, gdb.Create(&models.Setting{Name: "oidc_client_secret", Value: "hunter2"}).Error)
	broken := check.Must[*settings.Service](t)(settings.New(t.Context(), gdb, nil, slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))))
	check.True(t, "it is not taken", !broken.Now().OIDC.ClientSecret.There())
	lines, _ := book.Lines(logbook.Look{Search: "cannot be read", Limit: 9})
	check.Equal(t, "how often that is said", len(lines), 1)
	check.Lacks(t, lines[0].Details, "hunter2")
}

// Whoever can change a page would have the secret sent to themself.
func TestASecretOfTheEnvironmentGoesOnlyWhereTheEnvironmentSays(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), texts{
		"DIRECTORY_BIND_PASSWORD": "hunter2", "DIRECTORY_URL": "ldaps://dc.example.net", "DIRECTORY_BIND_DN": "cn=netboot",
		"OIDC_CLIENT_SECRET": "hunter2", "OIDC_ISSUER": "https://id.example.net",
	})
	fixed := texts{
		"directory_url": "DIRECTORY_URL", "directory_bind_dn": "DIRECTORY_BIND_DN", "directory_start_tls": "DIRECTORY_BIND_PASSWORD",
		"directory_insecure_skip_verify": "DIRECTORY_BIND_PASSWORD", "directory_ca_certificate": "DIRECTORY_BIND_PASSWORD",
	}
	attacks := texts{
		"directory_url": "ldap://192.0.2.66", "directory_bind_dn": "cn=mallory", "directory_start_tls": "true",
		"directory_insecure_skip_verify": "true", "directory_ca_certificate": "-----BEGIN CERTIFICATE-----",
	}
	for name, attack := range attacks {
		check.Field(t, s.Save(t.Context(), settings.Directory, texts{name: attack}), name, fixed[name]+" says this where the server starts.")
		_, err := s.With(settings.Directory, texts{name: attack})
		check.Field(t, err, name, fixed[name]+" says this")
	}
	check.Field(t, s.Save(t.Context(), settings.OIDC, texts{"oidc_issuer": "https://192.0.2.66"}), "oidc_issuer", "OIDC_ISSUER says this")
	check.OK(t, s.Save(t.Context(), settings.Directory, texts{"directory_base_dn": "dc=example,dc=net"}))
	_, locked := s.Texts(settings.Directory)
	check.Equal(t, "what the page shows locked", locked, fixed)

	for _, one := range []struct {
		environment texts
		says        []string
	}{
		{texts{"DIRECTORY_BIND_PASSWORD": "hunter2"}, []string{"DIRECTORY_BIND_PASSWORD", "DIRECTORY_URL and DIRECTORY_BIND_DN"}},
		{texts{"DIRECTORY_BIND_PASSWORD": "hunter2", "DIRECTORY_URL": "ldaps://dc.example.net"}, []string{"set DIRECTORY_BIND_DN as well"}},
		{texts{"OIDC_CLIENT_SECRET": "hunter2"}, []string{"set OIDC_ISSUER as well"}},
		{texts{"SAML_PRIVATE_KEY": "hunter2"}, []string{"set SAML_CERTIFICATE as well"}},
		{texts{"SAML_CERTIFICATE": "hunter2"}, []string{"set SAML_PRIVATE_KEY as well"}},
		{texts{"SAML_METADATA_URL": "a", "SAML_METADATA_XML": "b"}, []string{"set one of them"}},
	} {
		err := settings.Check(one.environment)
		check.Fails(t, err, one.says...)
		check.Lacks(t, err.Error(), "hunter2")
	}
}

func TestMetadataOfTheEnvironmentIsNotMadeUpForByWhatWasSaved(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	check.OK(t, start(t, gdb, nil).Save(t.Context(), settings.SAML, texts{"saml_metadata_url": "https://id.example.net/metadata"}))
	s := start(t, gdb, texts{"SAML_METADATA_XML": "<EntityDescriptor/>"})
	check.Equal(t, "where it is from", []string{s.Now().SAML.MetadataAddress, s.Now().SAML.Metadata}, []string{"", "<EntityDescriptor/>"})
	check.Field(t, s.Save(t.Context(), settings.SAML, texts{"saml_metadata_url": "https://192.0.2.66"}), "saml_metadata_url", "SAML_METADATA_XML says this")
}

func TestWhatIsWrongWithAVariableIsSaidWithoutAllThatIsInIt(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 60<<10+1)
	err := settings.Check(texts{"SAML_METADATA_XML": long, "DIRECTORY_GROUP_ROLES": "admins=root", "OIDC_ENABLED": "of"})
	check.Fails(t, err, "SAML_METADATA_XML is not to be read. This may have 60 KB at most.", `DIRECTORY_GROUP_ROLES is "admins=root"`, `OIDC_ENABLED is "of"`)
	check.True(t, "it is for a person to read", len(err.Error()) < 1000)
}

func TestWhatAChangeWouldComeToIsSaidWithoutMakingIt(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), nil)
	would := check.Must[settings.Values](t)(s.With(settings.OIDC, texts{"oidc_issuer": "https://id.example.net"}))
	check.Equal(t, "what the issuer would be", would.OIDC.Issuer, "https://id.example.net")
	check.Equal(t, "what it is", s.Now().OIDC.Issuer, "")
	_, err := s.With(settings.OIDC, texts{"saml_name": "SAML"})
	check.Code(t, err, apierr.CodeBadRequest)
}

func TestOnlyTheFirstOfTwoServersMakesAKey(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	here, there := start(t, gdb, nil), start(t, gdb, nil)
	mine := func(s *settings.Service, name string) error {
		return s.SaveFirst(t.Context(), settings.SAMLKey, texts{"saml_private_key": settings.Sealed(name), "saml_certificate": name})
	}
	check.OK(t, mine(here, "here"))
	check.OK(t, mine(there, "there"))
	for _, s := range []*settings.Service{here, there} {
		check.Equal(t, "whose it is", s.Now().SAML.Certificate, "here")
	}
	faults := testsupport.FaultsIn(t, gdb)
	check.OK(t, here.Save(t.Context(), settings.SAMLKey, texts{"saml_private_key": "", "saml_certificate": ""}))
	faults.Each(t, func() error { return mine(there, "there") })
	check.Equal(t, "whose it is then", there.Now().SAML.Certificate, "there")

	fixed := start(t, gdb, texts{"SAML_PRIVATE_KEY": "a", "SAML_CERTIFICATE": "b"})
	check.Field(t, mine(fixed, "here"), "saml_certificate", "SAML_CERTIFICATE says this")
}
