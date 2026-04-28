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

// Package oidc signs people in at an OpenID Connect issuer, such as Entra ID, Okta or Keycloak.
// Their browser is sent there and comes back with a code, which is good for one token about
// them. A token counts when the issuer signed it, for this server, to finish the sign-in that
// this very browser began. What it leaves out, such as their groups, the issuer is asked for.
package oidc

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// CallbackPath is where the issuer sends people back to, under this server's address.
const CallbackPath = "/api/v1/sso/oidc/callback"

// Settings are what the issuer gave to whoever registered this server there. What is wrong
// with them is said under issuer, client_id, redirect_uri and certificate_authority.
type Settings struct {
	Issuer       string
	ClientID     string
	ClientSecret string // nothing for a public client
	Redirect     string // the address of CallbackPath, as it is registered at the issuer

	Scopes []string // openid, profile and email if there are none
	// The claims to read instead of preferred_username and groups.
	Username, Groups string
	// RolesByGroup is whether a role here follows from the groups. The issuer is asked for
	// them only then, and nobody signs in while it cannot say them.
	RolesByGroup bool

	Authority string // whoever vouches for its certificate, in PEM
	Unchecked bool   // whether to take any certificate
}

// Issuer is one to send people to. Nothing is asked of it before somebody signs in.
type Issuer struct {
	address  *url.URL
	oauth    oauth2.Config
	username string
	groups   string
	needs    []string // the claims that nobody signs in without

	client *http.Client
	says   *ask.Kept[*discovery]
	log    *slog.Logger
}

// New checks settings, without asking the issuer.
func New(s Settings, log *slog.Logger) (*Issuer, error) {
	wrong := apierr.Fields{}
	ask.Address(wrong, "redirect_uri", s.Redirect)
	i := &Issuer{
		address: ask.Address(wrong, "issuer", s.Issuer),
		oauth: oauth2.Config{
			ClientID:     strings.TrimSpace(s.ClientID),
			ClientSecret: s.ClientSecret,
			RedirectURL:  strings.TrimSpace(s.Redirect),
			Scopes:       s.Scopes,
		},
		username: cmp.Or(strings.TrimSpace(s.Username), "preferred_username"),
		groups:   cmp.Or(strings.TrimSpace(s.Groups), "groups"),
		client:   ask.Client(ask.Trust(wrong, s.Authority, s.Unchecked)),
	}
	i.needs = []string{i.username}
	if s.RolesByGroup {
		i.needs = append(i.needs, i.groups)
	}
	if i.oauth.ClientID == "" {
		wrong.Add("client_id", "The issuer has a client ID for this server, and it is needed here.")
	}
	if len(i.oauth.Scopes) == 0 {
		i.oauth.Scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	} else if !slices.Contains(i.oauth.Scopes, oidc.ScopeOpenID) { // without which there is no token
		i.oauth.Scopes = append([]string{oidc.ScopeOpenID}, i.oauth.Scopes...)
	}
	i.log = log.With("issuer", i.address.Redacted())
	i.says = ask.Keep(i.log, i.discover)
	return i, wrong.Err()
}

// Pending is a sign-in that was begun. It belongs to the browser that began it and is to be
// kept where no other can put it, such as in a sealed cookie, and thrown away when that
// browser comes back.
type Pending struct {
	State    string
	Nonce    string
	Verifier string
	Begun    time.Time
}

// Begin is where to send somebody, and what to keep until they are back.
func (i *Issuer) Begin(ctx context.Context) (address string, pending Pending, err error) {
	says, err := i.says.Get(ctx)
	if err != nil {
		return "", Pending{}, i.unavailable("ask how people sign in", err)
	}
	pending = Pending{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(), Begun: time.Now()}
	return says.oauth.AuthCodeURL(pending.State, oidc.Nonce(pending.Nonce), oauth2.S256ChallengeOption(pending.Verifier)), pending, nil
}

// Finish is who came back, with what the issuer gave their browser along.
func (i *Issuer) Finish(ctx context.Context, pending Pending, answer url.Values) (signin.Person, error) {
	if !same(answer.Get("state"), pending.State) || time.Since(pending.Begun) > signin.Lasts {
		return signin.Person{}, signin.NotOpen()
	}
	if refused := answer.Get("error"); refused != "" {
		return signin.Person{}, signin.Declined(i.address.Host, fmt.Errorf("%q: %q", refused, answer.Get("error_description")))
	}

	says, err := i.says.Get(ctx)
	if err != nil {
		return signin.Person{}, i.unavailable("ask how people sign in", err)
	}
	token, access, err := i.exchange(ctx, says.oauth, answer.Get("code"), pending.Verifier)
	err = ask.Without(err, answer.Get("code"), pending.Verifier, i.oauth.ClientSecret, i.inHeader())
	if refused, _ := errors.AsType[*oauth2.RetrieveError](err); refused != nil && refused.ErrorCode == "invalid_grant" {
		// The code is made up, or used, or was for another browser.
		return signin.Person{}, signin.Unproven(i.address.Host, err)
	}
	if err != nil {
		return signin.Person{}, i.unavailable("exchange the code", err)
	}
	said, err := says.verify(ctx, token, pending.Nonce)
	if errors.Is(err, errNoKeys) {
		return signin.Person{}, i.unavailable("read the keys that it signs with", err)
	}
	if err != nil {
		return signin.Person{}, signin.Unproven(i.address.Host, err)
	}
	if err := i.complete(ctx, said, says.userinfo, access); err != nil {
		return signin.Person{}, err
	}
	person := i.person(said)
	person.Provider = says.issuer
	return person, nil
}

// same compares what somebody could try to guess. Nothing at all is never the same.
func same(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (i *Issuer) unavailable(what string, err error) error {
	return signin.Unavailable(i.address.Host, fmt.Errorf("%s: %w", what, err))
}
