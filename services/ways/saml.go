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
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net/url"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/saml"
)

// begun is a sign-in with SAML that is on its way. It stays on this server, because an answer to
// it is as good the second time.
type begun struct {
	saml.Pending

	back    Back
	browser string         // what the one that began it shows
	with    *saml.Provider // there may be another by the time that it is back
}

// proven is somebody whom the provider has vouched for, until their own browser comes for them.
type proven struct {
	who     accounts.Outsider
	back    Back
	browser string
}

// ticketLasts is how long that may take, which is one more request.
const ticketLasts = time.Minute

// BeginSAML is where to send somebody. The browser is what theirs shows and no other can.
func (s *Service) BeginSAML(ctx context.Context, browser, from string, back Back) (address string, err error) {
	one, set, err := ready[provider](s, models.SourceSAML)
	if err != nil {
		return "", err
	}
	address, pending, err := one.Begin(ctx)
	if err != nil {
		s.ways[models.SourceSAML].heard(set, err)
		return "", err
	}
	s.begun.put(pending.State, accounts.Neighbourhood(from), begun{Pending: pending, back: back, browser: browser, with: one.Provider})
	return address, nil
}

// AnswerSAML takes the form that a browser posted from the provider's page. It does not say who
// came back, only by what ticket they can be had from FinishSAML: a browser shows nothing of this
// server with a form from elsewhere, so nobody can tell yet whether it is the one that set out.
func (s *Service) AnswerSAML(ctx context.Context, from string, form url.Values) (ticket string, back Back, err error) {
	one, set, err := ready[provider](s, models.SourceSAML)
	if err != nil {
		return "", back, err
	}
	was, open := s.begun.take(form.Get("RelayState"))
	if !open || was.with != one.Provider {
		return "", was.back, signin.NotOpen()
	}
	person, err := one.Finish(ctx, was.Pending, form)
	s.ways[models.SourceSAML].heard(set, err)
	if err != nil {
		return "", was.back, err
	}
	ticket = rand.Text()
	s.proven.put(ticket, accounts.Neighbourhood(from), proven{
		who: s.outsider(models.SourceSAML, person, set.values.SAML.Roles), back: was.back, browser: was.browser,
	})
	return ticket, was.back, nil
}

// FinishSAML is who came back, for the browser that set out.
func (s *Service) FinishSAML(ticket, browser string) (who accounts.Outsider, back Back, err error) {
	is, open := s.proven.take(ticket)
	if !open || is.browser == "" || subtle.ConstantTimeCompare([]byte(is.browser), []byte(browser)) != 1 {
		return who, Back{}, signin.NotOpen()
	}
	return is.who, is.back, nil
}

// Metadata is what a provider has to know of this server, for anybody to read while people sign
// in with SAML.
func (s *Service) Metadata() ([]byte, error) {
	one, _, err := ready[provider](s, models.SourceSAML)
	if errors.Is(err, errOff) {
		return nil, apierr.NotFound("Nobody signs in with SAML here.")
	}
	if err != nil {
		return nil, err
	}
	return one.server.Metadata(), nil
}

// MetadataFor is that for another address and another name than the settings have, or for before
// there are any: many providers want it first.
func (s *Service) MetadataFor(address, entityID string) ([]byte, error) {
	v := s.settings.Now()
	if !v.SAML.Key.There() {
		return nil, apierr.NotFound("This server has nothing to sign with yet, which is a part of that. Make a key first.")
	}
	private, err := s.reveal(kindOf(models.SourceSAML).secret, v)
	if err != nil {
		return nil, apierr.Unavailable("This server’s own key can’t be used. Make a new one first.").Because(err)
	}
	server, err := saml.NewServer(address, entityID, saml.Key{Private: private, Certificate: v.SAML.Certificate})
	if err != nil {
		return nil, named(apierr.Fields{}, err, samlNames)
	}
	return server.Metadata(), nil
}

// Certificate is what goes with the key that this server signs with, or nothing while it has none.
func (s *Service) Certificate() (*saml.Certificate, error) {
	is := s.settings.Now().SAML.Certificate
	if is == "" {
		return nil, nil
	}
	about, err := saml.Key{Certificate: is}.About()
	return &about, err
}

// MakeKey makes what this server signs with, for its address. When it has a key already, there
// is a new one only for whoever names the certificate of that by its digest: they have seen what
// they replace, and nobody replaces what somebody else has just made.
func (s *Service) MakeKey(ctx context.Context, address, replaces string) error {
	there := s.settings.Now().SAML.Key.There()
	if there && replaces == "" {
		return nil
	}
	if there {
		if is, err := s.Certificate(); err != nil || is == nil || is.SHA256 != replaces {
			return apierr.Conflict("This server has another key by now. Look at it before you make a new one.").Because(err)
		}
	}
	key, err := s.newKey(address)
	if err != nil {
		return err
	}
	if there {
		return s.settings.Save(ctx, settings.SAMLKey, key)
	}
	return s.settings.SaveFirst(ctx, settings.SAMLKey, key)
}

// newKey is something new to sign with, as it is saved.
func (s *Service) newKey(address string) (map[string]string, error) {
	name := "Netboot"
	if at, err := url.Parse(address); err == nil && at.Hostname() != "" {
		name = at.Hostname()
	}
	key, err := saml.NewKey(name)
	if err != nil {
		return nil, err
	}
	sealed, err := s.seal(kindOf(models.SourceSAML).secret, settings.Values{}, key.Private)
	if err != nil {
		return nil, err
	}
	return map[string]string{"saml_private_key": sealed, "saml_certificate": key.Certificate}, nil
}
