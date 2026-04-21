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
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/oidc"
)

// Back is what somebody wanted when they set out for a provider.
type Back struct {
	Next     string `json:"next"`     // the page of this server that they are to come back to
	Remember bool   `json:"remember"` // whether to stay signed in
}

// away is a sign-in with OpenID Connect that is on its way. The browser itself keeps it, sealed,
// so that any server with the same key can finish it.
type away struct {
	Pending oidc.Pending `json:"pending"`
	Back    Back         `json:"back"`
}

// awayLabel ties it to the provider that it was begun at. There may be another by the time that
// the browser is back.
func awayLabel(v settings.Values) string {
	return fmt.Sprintf("sign-in at %q as %q", v.OIDC.Issuer, v.OIDC.ClientID)
}

// BeginOIDC is where to send somebody, and what their browser has to bring back from there.
func (s *Service) BeginOIDC(ctx context.Context, back Back) (address, keeps string, err error) {
	one, set, err := ready[issuer](s, models.SourceOIDC)
	if err != nil {
		return "", "", err
	}
	address, pending, err := one.Begin(ctx)
	if err != nil {
		s.ways[models.SourceOIDC].heard(set, err)
		return "", "", err
	}
	raw, err := json.Marshal(away{Pending: pending, Back: back})
	if err != nil {
		return "", "", fmt.Errorf("keep a sign-in: %w", err)
	}
	keeps, err = s.box.Seal(awayLabel(set.values), string(raw))
	if err != nil {
		return "", "", apierr.Unavailable("Nothing can be encrypted here, which it takes to sign in like this. Ask whoever looks after Netboot.").Because(err)
	}
	return address, keeps, nil
}

// FinishOIDC is who came back with what the provider gave them along, and where they wanted to
// go. That is said as well when it does not work out, as far as it is known.
func (s *Service) FinishOIDC(ctx context.Context, keeps, from string, answer url.Values) (who accounts.Outsider, back Back, err error) {
	one, set, err := ready[issuer](s, models.SourceOIDC)
	if err != nil {
		return who, back, err
	}
	var was away
	raw, err := s.box.Open(awayLabel(set.values), keeps)
	if err != nil || json.Unmarshal([]byte(raw), &was) != nil {
		return who, back, signin.NotOpen()
	}
	// An answer to another sign-in is no reason to end this one.
	if answer.Get("state") != was.Pending.State || !s.used.put(was.Pending.State, accounts.Neighbourhood(from), struct{}{}) {
		return who, was.Back, signin.NotOpen()
	}
	person, err := one.Finish(ctx, was.Pending, answer)
	s.ways[models.SourceOIDC].heard(set, err)
	if err != nil {
		return who, was.Back, err
	}
	return s.outsider(models.SourceOIDC, person, set.values.OIDC.Roles), was.Back, nil
}
