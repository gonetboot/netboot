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
	switch by := s.settings.Fixed(k.secret.section)[k.secret.name]; {
	case to.typed != nil && by != "":
		wrong.Add(k.secret.name, "%s says this where the server starts.", by)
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

// stoppedAt is the step that a trial did not get past.
func stoppedAt(trial signin.Trial) string {
	for _, step := range trial {
		if step.State == signin.Failed {
			return step.Name
		}
	}
	return ""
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
	switch at := stoppedAt(trial); {
	case at == "reach":
		tried.Says = fmt.Sprintf("Is the address right, and may this server reach port %s there?", portOf(to.after.Directory.Address))
	case at == "bind":
		tried.Says = "Are that account and its password right?"
	case at == "person":
		tried.Says = "Is that what they sign in with there, and is that where people are?"
	case at == "password":
		tried.Says = "Everything else is right. Type their password again."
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
	switch stoppedAt(tried.Steps) {
	case "reach":
		tried.Says = fmt.Sprintf("Is the issuer right, and may this server reach port %s there?", portOf(to.after.OIDC.Issuer))
	case "discover":
		tried.Says = "Is that the address that its .well-known/openid-configuration is under?"
	default:
		tried.Good, tried.Says = sentTo("there", to.after.OIDC.Roles)
		if tried.Good && to.known != "" {
			tried.Says += " The client secret is only tried when somebody does."
		}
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
	switch stoppedAt(trial) {
	case "metadata":
		tried.Says = fmt.Sprintf("Is the address right, and may this server reach port %s there?", portOf(to.after.SAML.MetadataAddress))
	case "provider":
		tried.Says = "Is that the metadata of your identity provider?"
	case "certificate":
		tried.Says = "Your identity provider needs a certificate that is good today, and has to say so in its metadata."
	default:
		_, there, _ := strings.Cut(found.SignIn, "://")
		tried.Good, tried.Says = sentTo("to "+there, to.after.SAML.Roles)
	}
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
