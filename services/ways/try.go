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
	"fmt"
	"maps"
	"net/url"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/directory"
)

// Tried is what came of trying a way out: how far it went, and what that comes to.
type Tried struct {
	Steps signin.Trial
	Good  bool // people would get in, or whoever was asked about
	Says  string
}

// People is what this server would make of somebody.
type People interface {
	// KeptHere reports whether a name is that of an account whose password is here.
	KeptHere(ctx context.Context, name string) (bool, error)
	WouldBe(ctx context.Context, who accounts.Outsider) (*models.User, error)
}

// trying is a client for a way as some changes would have it. Nothing else comes of them. What
// keeps it from being made is said at its field. A secret that is not among them is the one that
// was saved, which also like this goes only where it was typed for.
func trying[C client](s *Service, source models.Source, changes map[string]string) (one C, to change, err error) {
	k := kindOf(source)
	to, err = s.with(k, changes)
	if err != nil {
		return one, to, err
	}
	wrong := apierr.Fields{}
	maps.Copy(wrong, to.unread)
	switch {
	case to.typed != nil:
		to.known = *to.typed
	case k.secret.goes(to.after) != "":
		to.known, err = s.reveal(k.secret, to.after)
		maps.Copy(wrong, apierr.FieldsOf(err))
	}
	made, err := k.open(to.after, to.known, s.log)
	for name, says := range apierr.FieldsOf(err) {
		wrong.Add(name, "%s", says)
	}
	one, _ = made.(C)
	return one, to, wrong.Err()
}

// hintTrust is what to look at when it is the certificate that stops somebody, which the port and
// the address have nothing to do with.
func hintTrust(at signin.Step) string {
	if !strings.HasSuffix(at.Title, signin.Untrusted) {
		return ""
	}
	return "Is its certificate from an authority of your own? Then paste that of the authority under Seldom needed."
}

func hintDirectory(at signin.Step, v settings.Values) string {
	if at.Title == directory.OnlyEncrypted {
		return "Turn on StartTLS, or give an address that begins with ldaps://."
	}
	return cmp.Or(hintTrust(at), map[string]string{
		"reach":    fmt.Sprintf("Is the address right, and may this server reach port %s there?", portOf(v.Directory.Address)),
		"bind":     "Are that account and its password right?",
		"person":   "Is that what they sign in with there, and is that where people are?",
		"password": "Everything else is right. Type their password again.",
	}[at.Name])
}

func hintIssuer(at signin.Step, v settings.Values) string {
	return cmp.Or(hintTrust(at), map[string]string{
		"reach":    fmt.Sprintf("Is the issuer right, and may this server reach port %s there?", portOf(v.OIDC.Issuer)),
		"discover": "Is that the address that its .well-known/openid-configuration is under?",
	}[at.Name])
}

func hintProvider(at signin.Step, v settings.Values) string {
	return cmp.Or(hintTrust(at), map[string]string{
		"metadata":    fmt.Sprintf("Is the address right, and may this server reach port %s there?", portOf(v.SAML.MetadataAddress)),
		"provider":    "Is that the metadata of your identity provider?",
		"certificate": "Your identity provider needs a certificate that is good today, and has to say so in its metadata.",
	}[at.Name])
}

// a is a role in a sentence about somebody.
var a = map[models.Role]string{models.RoleViewer: "a viewer", models.RoleOperator: "an operator", models.RoleAdmin: "an admin"}

// TryDirectory goes the way of signing in, with as much as is known of somebody, and says whom
// that would let in and as what.
func (s *Service) TryDirectory(ctx context.Context, changes map[string]string, name, password string, people People) (*Tried, error) {
	one, to, err := trying[directoryClient](s, models.SourceDirectory, changes)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	asks, here := name, false
	if name != "" {
		if here, err = people.KeptHere(ctx, name); err != nil {
			return nil, err
		}
	}
	if here { // Their password is nothing for a directory to see.
		asks, password = "", ""
	}
	trial, person := one.Try(ctx, asks, password)
	tried := &Tried{Steps: trial}
	switch at := trial.Stopped(); {
	case at.Name != "":
		tried.Says = hintDirectory(at, to.after)
	case name == "":
		tried.Good, tried.Says = true, "It works so far. With somebody’s name, it says whether they would get in."
	case here:
		tried.Says = fmt.Sprintf("%s has an account whose password is kept here, so the directory is never asked about that name.", name)
	default:
		with := ""
		if password == "" {
			with = ", with the right password"
		}
		tried.Good, tried.Says, err = wouldBe(ctx, people, with, s.outsider(models.SourceDirectory, person, to.after.Directory.Roles))
	}
	return tried, err
}

// wouldBe is what would come of somebody whom the directory knows.
func wouldBe(ctx context.Context, people People, with string, who accounts.Outsider) (good bool, says string, err error) {
	user, err := people.WouldBe(ctx, who)
	if apierr.CodeOf(err) != "" {
		return false, fmt.Sprintf("They would not get in, but be told: “%s”", apierr.Message(err)), nil
	}
	if err != nil {
		return false, "", err
	}
	return true, fmt.Sprintf("%s would sign in as %s%s.", user.Username, a[user.Role], with), nil
}

// TryOIDC asks the provider whether it is there and how people are sent to it. Nobody is signed
// in.
func (s *Service) TryOIDC(ctx context.Context, changes map[string]string) (*Tried, error) {
	one, to, err := trying[issuer](s, models.SourceOIDC, changes)
	if err != nil {
		return nil, err
	}
	tried := &Tried{Steps: one.Try(ctx)}
	if at := tried.Steps.Stopped(); at.Name != "" {
		tried.Says = hintIssuer(at, to.after)
		return tried, nil
	}
	tried.Good, tried.Says = sentTo("there", to.after.OIDC.Roles)
	if tried.Good && to.known != "" {
		tried.Says += " The client secret is only tried when somebody does."
	}
	return tried, nil
}

// TrySAML reads the provider's metadata and says what is in it. Nobody is signed in.
func (s *Service) TrySAML(ctx context.Context, changes map[string]string) (*Tried, error) {
	one, to, err := trying[provider](s, models.SourceSAML, changes)
	if err != nil {
		return nil, err
	}
	trial, found := one.Try(ctx)
	tried := &Tried{Steps: trial}
	if at := trial.Stopped(); at.Name != "" {
		tried.Says = hintProvider(at, to.after)
		return tried, nil
	}
	_, there, _ := strings.Cut(found.SignIn, "://")
	tried.Good, tried.Says = sentTo("to "+there, to.after.SAML.Roles)
	return tried, nil
}

// sentTo is what would come of a provider that works. That nobody has a role is easily missed.
func sentTo(where string, roles settings.Roles) (good bool, says string) {
	if len(roles.ByGroup) == 0 && !roles.Otherwise.Valid() {
		return false, fmt.Sprintf("People would be sent %s, and nobody would get in: no group has a role yet.", where)
	}
	return true, fmt.Sprintf("People would be sent %s, and come back signed in.", where)
}

// portOf is where a server listens that has an address.
func portOf(address string) string {
	at, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return cmp.Or(at.Port(), map[string]string{"ldaps": "636", "ldap": "389", "https": "443", "http": "80"}[at.Scheme])
}
