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
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/directory"
	"github.com/gonetboot/netboot/services/signin/oidc"
	"github.com/gonetboot/netboot/services/signin/saml"
)

// kind is what tells one way from the others for whoever handles them all alike.
type kind struct {
	source  models.Source
	called  string // at the beginning of a sentence
	section settings.Section

	of     func(settings.Values) any // its own settings, to see whether they have changed
	on     func(settings.Values) bool
	known  func(settings.Values) bool // whether anybody has said anything about it
	button func(settings.Values) string

	// open makes a client of what is in the settings and of the secret, or says what is wrong with
	// which of the settings.
	open func(v settings.Values, known string, log *slog.Logger) (client, error)
	// hint is what to look at when somebody tries it and does not get past a step.
	hint func(at signin.Step, v settings.Values) string

	secret secretKind

	// back is the setting that says where a provider sends people back to, and what comes after
	// the address of this server in it.
	back struct{ name, path string }
}

// client is what a way is asked with.
type client interface {
	// look tries whether it works, without anybody signing in.
	look(ctx context.Context) signin.Trial
}

// kinds is all of them, in the order that they are shown in.
var kinds = []kind{
	{
		source: models.SourceOIDC, called: "The provider", section: settings.OIDC,
		of:     func(v settings.Values) any { return v.OIDC },
		on:     func(v settings.Values) bool { return v.OIDC.On },
		known:  func(v settings.Values) bool { return v.OIDC.Issuer != "" || v.OIDC.ClientID != "" },
		button: func(v settings.Values) string { return cmp.Or(v.OIDC.Name, "Single sign-on") },
		open:   openIssuer,
		hint:   hintIssuer,
		secret: secretKind{
			name: "oidc_client_secret", section: settings.OIDCSecret,
			is: func(v settings.Values) settings.Secret { return v.OIDC.ClientSecret },
			goes: func(v settings.Values) string {
				issuer := fmt.Sprintf("%q", strings.TrimSuffix(v.OIDC.Issuer, "/"))
				if v.OIDC.Authority == "" { // as for all that were saved before there could be one
					return issuer
				}
				return fmt.Sprintf("%s, vouched for by %q", issuer, v.OIDC.Authority)
			},
		},
		back: struct{ name, path string }{"oidc_redirect_url", oidc.CallbackPath},
	},
	{
		source: models.SourceDirectory, called: "The directory", section: settings.Directory,
		of:     func(v settings.Values) any { return v.Directory },
		on:     func(v settings.Values) bool { return v.Directory.On },
		known:  func(v settings.Values) bool { return v.Directory.Address != "" || v.Directory.Base != "" },
		button: func(settings.Values) string { return "" },
		open:   openDirectory,
		hint:   hintDirectory,
		secret: secretKind{
			name: "directory_bind_password", section: settings.DirectoryPassword,
			is: func(v settings.Values) settings.Secret { return v.Directory.BindPassword },
			goes: func(v settings.Values) string {
				if v.Directory.BindAccount == "" {
					return ""
				}
				return fmt.Sprintf("%q at %q, StartTLS %t, unchecked %t, vouched for by %q",
					v.Directory.BindAccount, v.Directory.Address, v.Directory.StartTLS, v.Directory.Unchecked, v.Directory.Authority)
			},
		},
	},
	{
		source: models.SourceSAML, called: "The provider", section: settings.SAML,
		of:     func(v settings.Values) any { return v.SAML },
		on:     func(v settings.Values) bool { return v.SAML.On },
		known:  func(v settings.Values) bool { return v.SAML.MetadataAddress != "" || v.SAML.Metadata != "" },
		button: func(v settings.Values) string { return cmp.Or(v.SAML.Name, "SAML") },
		open:   openProvider,
		hint:   hintProvider,
		secret: secretKind{
			name: "saml_private_key", // which nobody types, so it is in no section
			is:   func(v settings.Values) settings.Secret { return v.SAML.Key },
			goes: func(settings.Values) string { return "nobody" },
		},
		back: struct{ name, path string }{"saml_root_url", ""},
	},
}

func kindOf(source models.Source) kind {
	return kinds[slices.IndexFunc(kinds, func(k kind) bool { return k.source == source })]
}

// The three sorts of clients.
type (
	directoryClient struct{ *directory.Directory }
	issuer          struct{ *oidc.Issuer }
	provider        struct {
		*saml.Provider

		server *saml.Server // this one, as the provider has to know it
	}
)

func (d directoryClient) look(ctx context.Context) signin.Trial {
	trial, _ := d.Try(ctx, "", "")
	return trial
}

func (i issuer) look(ctx context.Context) signin.Trial { return i.Try(ctx) }

func (p provider) look(ctx context.Context) signin.Trial {
	trial, _ := p.Try(ctx)
	return trial
}

func openDirectory(v settings.Values, password string, _ *slog.Logger) (client, error) {
	is, wrong := v.Directory, apierr.Fields{}
	for _, one := range is.Roles.ByGroup {
		if canonicalDN(one.Group) == "" {
			wrong.Add("directory_group_roles", "“%s” is not the whole name of a group, such as cn=netboot-admins,ou=groups,dc=example,dc=com.", one.Group)
		}
	}
	d, err := directory.New(directory.Settings{
		Address: is.Address, StartTLS: is.StartTLS, Authority: is.Authority, Unchecked: is.Unchecked,
		Base: is.Base, BindAccount: is.BindAccount, BindPassword: password, Filter: is.Filter,
		Username: is.Username, Email: is.Email, FullName: is.FullName, Wait: is.Wait,
	})
	return directoryClient{d}, named(wrong, err, map[string]string{
		"address": "directory_url", "certificate_authority": "directory_ca_certificate", "base": "directory_base_dn",
		"bind_password": "directory_bind_password", "filter": "directory_user_filter", "wait": "directory_timeout",
	})
}

func openIssuer(v settings.Values, password string, log *slog.Logger) (client, error) {
	is := v.OIDC
	i, err := oidc.New(oidc.Settings{
		Issuer: is.Issuer, Authority: is.Authority, ClientID: is.ClientID, ClientSecret: password, Redirect: is.Redirect,
		Scopes: is.Scopes, Username: is.Username, Groups: is.Groups, RolesByGroup: len(is.Roles.ByGroup) > 0,
	}, log)
	return issuer{i}, named(apierr.Fields{}, err, map[string]string{
		"issuer": "oidc_issuer", "client_id": "oidc_client_id", "redirect_uri": "oidc_redirect_url", "certificate_authority": "oidc_ca_certificate",
	})
}

func openProvider(v settings.Values, private string, log *slog.Logger) (client, error) {
	is, wrong := v.SAML, apierr.Fields{}
	if is.MetadataAddress != "" && is.Metadata != "" {
		wrong.Add("saml_metadata_xml", "There is an address as well, and only one of them can count.")
	}
	server, noServer := saml.NewServer(is.Address, is.EntityID, saml.Key{Private: private, Certificate: is.Certificate})
	p, err := saml.New(server, saml.Settings{
		MetadataAddress: is.MetadataAddress, Metadata: is.Metadata, Authority: is.Authority,
		Username: is.Username, Email: is.Email, FullName: is.FullName, Groups: is.Groups,
	}, log)
	err = named(wrong, err, samlNames)
	if noServer != nil {
		err = named(wrong, noServer, samlNames)
	}
	return provider{p, server}, err
}

// samlNames is which setting each field of services/signin/saml is.
var samlNames = map[string]string{
	"address": "saml_root_url", "metadata_address": "saml_metadata_url", "metadata": "saml_metadata_xml", "certificate_authority": "saml_ca_certificate",
}

// named is what is wrong with settings, by the names that they have on a page. Anything else that
// is wrong comes after that, for it may be a consequence.
func named(wrong apierr.Fields, err error, names map[string]string) error {
	if said, ok := errors.AsType[*apierr.Error](err); ok {
		for name, says := range said.Fields {
			wrong.Add(names[name], "%s", says)
		}
	}
	return cmp.Or(wrong.Err(), err)
}
