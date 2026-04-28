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

package settings

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

// The ways to sign in with an account from elsewhere, one of each kind. A setting is read here
// as far as it can be on its own. Whether they make a way that works, services/ways says.

// DirectoryWay is the directory that people have their password in, over LDAP.
type DirectoryWay struct {
	On        bool
	Address   string // such as ldaps://dc.example.net
	StartTLS  bool
	Authority string // whoever vouches for its certificate, in PEM
	Unchecked bool   // whether any certificate will do

	BindAccount  string // whoever looks people up
	BindPassword Secret

	Base                      string // where people are
	Filter                    string
	Username, Email, FullName string // the attributes to read, if not the usual ones
	Roles                     Roles
	Wait                      time.Duration
}

// OIDCWay is the OpenID Connect provider that a button sends people to.
type OIDCWay struct {
	On               bool
	Name             string // what the button says
	Issuer           string
	ClientID         string
	ClientSecret     Secret
	Redirect         string // the address here that it sends people back to
	Scopes           []string
	Username, Groups string // the claims to read, if not the usual ones
	Roles            Roles
}

// SAMLWay is the SAML provider that a button sends people to.
type SAMLWay struct {
	On                                bool
	Name                              string // what the button says
	MetadataAddress                   string
	Metadata                          string // when it is at no address
	Address                           string // of this server
	EntityID                          string // of this server, if it is not worked out from that
	Key                               Secret // which this server signs with
	Certificate                       string // which goes with it
	Username, Email, FullName, Groups string // the attributes to read, if not the usual ones
	Roles                             Roles
}

// Roles is who of them gets in, and as what.
type Roles struct {
	ByGroup []GroupRole
	// Otherwise is for whoever is in none of those groups. It is none when they can't sign in.
	Otherwise models.Role
}

// GroupRole is what the people of a group are here.
type GroupRole struct {
	Group string
	Role  models.Role
}

// The settings of each. What is secret is apart from them, so that no page can be sent it.
var (
	Directory = Section{
		turned("directory_enabled", func(v *Values) *bool { return &v.Directory.On }),
		line("directory_url", func(v *Values) *string { return &v.Directory.Address }),
		turned("directory_start_tls", func(v *Values) *bool { return &v.Directory.StartTLS }),
		turned("directory_insecure_skip_verify", func(v *Values) *bool { return &v.Directory.Unchecked }),
		block("directory_ca_certificate", func(v *Values) *string { return &v.Directory.Authority }),
		line("directory_bind_dn", func(v *Values) *string { return &v.Directory.BindAccount }),
		line("directory_base_dn", func(v *Values) *string { return &v.Directory.Base }),
		line("directory_user_filter", func(v *Values) *string { return &v.Directory.Filter }),
		line("directory_attr_username", func(v *Values) *string { return &v.Directory.Username }),
		line("directory_attr_email", func(v *Values) *string { return &v.Directory.Email }),
		line("directory_attr_full_name", func(v *Values) *string { return &v.Directory.FullName }),
		byGroup("directory_group_roles", func(v *Values) *Roles { return &v.Directory.Roles }),
		otherwise("directory_default_role", func(v *Values) *Roles { return &v.Directory.Roles }),
		{
			"directory_timeout", "DIRECTORY_TIMEOUT",
			func(v *Values, text string) (err error) { v.Directory.Wait, err = readWait(text); return err },
			func(v Values) string { return writeWait(v.Directory.Wait) },
		},
	}
	DirectoryPassword = Section{secretly("directory_bind_password", func(v *Values) *Secret { return &v.Directory.BindPassword })}

	OIDC = Section{
		turned("oidc_enabled", func(v *Values) *bool { return &v.OIDC.On }),
		label("oidc_name", func(v *Values) *string { return &v.OIDC.Name }),
		line("oidc_issuer", func(v *Values) *string { return &v.OIDC.Issuer }),
		line("oidc_client_id", func(v *Values) *string { return &v.OIDC.ClientID }),
		line("oidc_redirect_url", func(v *Values) *string { return &v.OIDC.Redirect }),
		{
			"oidc_scopes", "OIDC_SCOPES",
			func(v *Values, text string) (err error) { v.OIDC.Scopes, err = readScopes(text); return err },
			func(v Values) string { return strings.Join(v.OIDC.Scopes, " ") },
		},
		line("oidc_username_claim", func(v *Values) *string { return &v.OIDC.Username }),
		line("oidc_groups_claim", func(v *Values) *string { return &v.OIDC.Groups }),
		byGroup("oidc_group_roles", func(v *Values) *Roles { return &v.OIDC.Roles }),
		otherwise("oidc_default_role", func(v *Values) *Roles { return &v.OIDC.Roles }),
	}
	OIDCSecret = Section{secretly("oidc_client_secret", func(v *Values) *Secret { return &v.OIDC.ClientSecret })}

	SAML = Section{
		turned("saml_enabled", func(v *Values) *bool { return &v.SAML.On }),
		label("saml_name", func(v *Values) *string { return &v.SAML.Name }),
		line("saml_metadata_url", func(v *Values) *string { return &v.SAML.MetadataAddress }),
		block("saml_metadata_xml", func(v *Values) *string { return &v.SAML.Metadata }),
		line("saml_root_url", func(v *Values) *string { return &v.SAML.Address }),
		line("saml_entity_id", func(v *Values) *string { return &v.SAML.EntityID }),
		line("saml_attr_username", func(v *Values) *string { return &v.SAML.Username }),
		line("saml_attr_email", func(v *Values) *string { return &v.SAML.Email }),
		line("saml_attr_full_name", func(v *Values) *string { return &v.SAML.FullName }),
		line("saml_attr_groups", func(v *Values) *string { return &v.SAML.Groups }),
		byGroup("saml_group_roles", func(v *Values) *Roles { return &v.SAML.Roles }),
		otherwise("saml_default_role", func(v *Values) *Roles { return &v.SAML.Roles }),
	}
	// SAMLKey is made by the server, both parts of it at once.
	SAMLKey = Section{
		secretly("saml_private_key", func(v *Values) *Secret { return &v.SAML.Key }),
		block("saml_certificate", func(v *Values) *string { return &v.SAML.Certificate }),
	}
)

// Secret is what this server has to know and shows nobody.
type Secret struct{ text string }

// What a secret begins with says where it is from, so that neither is taken for the other.
const (
	given  = "given:"  // the environment, as it is
	sealed = "sealed:" // the database, where nobody can read it
)

// Sealed is what is saved of a secret that services/signin/secret has sealed.
func Sealed(text string) string { return sealed + text }

// There reports whether there is one.
func (s Secret) There() bool { return s.text != "" }

// Saved reports whether there is one that was sealed and saved.
func (s Secret) Saved() bool { return strings.HasPrefix(s.text, sealed) }

// Open is the secret itself. One that was saved is opened by whoever has the key.
func (s Secret) Open(open func(sealed string) (string, error)) (string, error) {
	if text, is := strings.CutPrefix(s.text, sealed); is {
		return open(text)
	}
	return strings.TrimPrefix(s.text, given), nil
}

// String is for whoever prints settings to look for a mistake.
func (s Secret) String() string {
	if s.There() {
		return "a secret"
	}
	return "none"
}

// settles is what the environment settles by something else that it says. Where it has a secret,
// that is where the secret is sent: otherwise whoever can change a page could have it sent to
// themself. Where it has a provider's metadata, that is the other place to have it from.
var settles = map[string][]string{
	"directory_bind_password": {"directory_url", "directory_bind_dn", "directory_start_tls", "directory_insecure_skip_verify", "directory_ca_certificate"},
	"oidc_client_secret":      {"oidc_issuer"},
	"saml_metadata_url":       {"saml_metadata_xml"},
	"saml_metadata_xml":       {"saml_metadata_url"},
}

// together is which variables are of no use without which others.
var together = []struct {
	variable string
	needs    []string
}{
	{"DIRECTORY_BIND_PASSWORD", []string{"DIRECTORY_URL", "DIRECTORY_BIND_DN"}},
	{"OIDC_CLIENT_SECRET", []string{"OIDC_ISSUER"}},
	{"SAML_PRIVATE_KEY", []string{"SAML_CERTIFICATE"}},
	{"SAML_CERTIFICATE", []string{"SAML_PRIVATE_KEY"}},
}

func secretly(name string, where func(*Values) *Secret) setting {
	return setting{
		name, strings.ToUpper(name),
		func(v *Values, text string) error {
			if text != "" && !strings.HasPrefix(text, given) && !strings.HasPrefix(text, sealed) {
				return apierr.Invalid("This is nothing that was sealed.")
			}
			*where(v) = Secret{text}
			return nil
		},
		func(v Values) string { return where(&v).text },
	}
}

// What a text can be long. A block is as much as the smallest of the databases holds.
const (
	longestLabel = 60
	longestLine  = 1000
	largestBlock = 60 << 10
)

func line(name string, where func(*Values) *string) setting {
	return written(name, where, func(text string) error { return checkLine(text, longestLine) })
}

// label is what a button says.
func label(name string, where func(*Values) *string) setting {
	return written(name, where, func(text string) error { return checkLine(text, longestLabel) })
}

func block(name string, where func(*Values) *string) setting {
	return written(name, where, checkBlock)
}

func written(name string, where func(*Values) *string, check func(string) error) setting {
	return setting{
		name, strings.ToUpper(name),
		func(v *Values, text string) error {
			text = unfolded(strings.TrimSpace(text))
			if err := check(text); err != nil {
				return err
			}
			*where(v) = text
			return nil
		},
		func(v Values) string { return *where(&v) },
	}
}

// unfolded is PEM with the line breaks that it needs. Not every place that sets a variable can
// hold one.
func unfolded(text string) string {
	if !strings.HasPrefix(text, "-----BEGIN ") {
		return text
	}
	return strings.ReplaceAll(text, `\n`, "\n")
}

func checkLine(text string, longest int) error {
	switch {
	case utf8.RuneCountInString(text) > longest:
		return apierr.Invalid("This may have %d characters at most.", longest)
	case strings.ContainsFunc(text, unicode.IsControl):
		return apierr.Invalid("This has a character in it that cannot be seen.")
	}
	return nil
}

func checkBlock(text string) error {
	switch {
	case len(text) > largestBlock:
		return apierr.Invalid("This may have %d KB at most.", largestBlock>>10)
	case strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && !unicode.IsSpace(r) }):
		return apierr.Invalid("This has a character in it that cannot be seen.")
	}
	return nil
}

func turned(name string, where func(*Values) *bool) setting {
	return setting{
		name, strings.ToUpper(name),
		func(v *Values, text string) (err error) { *where(v), err = readSwitch(text, false); return err },
		func(v Values) string { return strconv.FormatBool(*where(&v)) },
	}
}

func byGroup(name string, where func(*Values) *Roles) setting {
	return setting{
		name, strings.ToUpper(name),
		func(v *Values, text string) (err error) { where(v).ByGroup, err = readGroups(text); return err },
		func(v Values) string { return writeGroups(where(&v).ByGroup) },
	}
}

func otherwise(name string, where func(*Values) *Roles) setting {
	return setting{
		name, strings.ToUpper(name),
		func(v *Values, text string) error {
			role := readRole(text)
			if strings.TrimSpace(text) != "" && !role.Valid() {
				return apierr.Invalid("It is viewer, operator or admin, or nothing for whoever can’t sign in.")
			}
			where(v).Otherwise = role
			return nil
		},
		func(v Values) string { return where(&v).Otherwise.String() },
	}
}

func readRole(text string) (role models.Role) {
	_ = role.UnmarshalText([]byte(strings.ToLower(strings.TrimSpace(text)))) // What names none is none.
	return role
}

// readGroups takes a role for each group, such as netboot-admins=admin. The name of a group in
// a directory has commas and equals signs of its own. So there is one on each line, or a
// semicolon between them, and the role is what stands behind the last sign.
func readGroups(text string) ([]GroupRole, error) {
	if err := checkBlock(text); err != nil {
		return nil, err
	}
	between := ";"
	if strings.Contains(strings.TrimSpace(text), "\n") {
		between = "\n"
	}
	var groups []GroupRole
	for one := range strings.SplitSeq(text, between) {
		if one = strings.TrimSpace(one); one == "" {
			continue
		}
		at := max(strings.LastIndex(one, "="), 0)
		group, role := strings.TrimSpace(one[:at]), readRole(strings.TrimPrefix(one[at:], "="))
		switch {
		case !role.Valid():
			return nil, apierr.Invalid("“%s” ends in none of the roles, as in netboot-admins=admin: viewer, operator or admin.", one)
		case group == "":
			return nil, apierr.Invalid("A role needs the group that gets it.")
		case slices.ContainsFunc(groups, func(other GroupRole) bool { return strings.EqualFold(other.Group, group) }):
			return nil, apierr.Invalid("%s is there twice.", group)
		}
		groups = append(groups, GroupRole{group, role})
	}
	return groups, nil
}

func writeGroups(groups []GroupRole) string {
	lines := make([]string, len(groups))
	for i, one := range groups {
		lines[i] = one.Group + "=" + one.Role.String()
	}
	return strings.Join(lines, "\n")
}

func readScopes(text string) ([]string, error) {
	if err := checkLine(strings.TrimSpace(text), longestLine); err != nil {
		return nil, err
	}
	scopes := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	if len(scopes) == 0 {
		return nil, nil
	}
	return scopes, nil
}

func readWait(text string) (time.Duration, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	if seconds, err := strconv.ParseUint(text, 10, 16); err == nil {
		return time.Duration(seconds) * time.Second, nil
	}
	wait, err := time.ParseDuration(text)
	if err != nil {
		return 0, apierr.Invalid("Write how long, such as 10s.")
	}
	return wait, nil
}

func writeWait(wait time.Duration) string {
	if wait == 0 {
		return ""
	}
	return wait.String()
}
