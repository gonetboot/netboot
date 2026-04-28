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

// Package ways is the ways to sign in with an account from elsewhere: a directory, an OpenID
// Connect provider and a SAML provider, one of each. It makes of the settings what can be asked,
// says what somebody's groups make of them here, and knows whether each of them works.
//
// How a provider is spoken to is in services/signin, and who gets an account for it in
// services/accounts.
package ways

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/secret"
)

// Service keeps them.
type Service struct {
	settings *settings.Service
	box      *secret.Box
	log      *slog.Logger
	ways     map[models.Source]*way

	used   *held[struct{}] // sign-ins with OpenID Connect that are over, by their state
	begun  *held[begun]    // sign-ins with SAML that are on their way, by their state
	proven *held[proven]   // and those that came back, by a ticket of ours
}

// New makes the ways that are set up, and makes them again whenever that has changed.
func New(set *settings.Service, box *secret.Box, log *slog.Logger) *Service {
	s := &Service{
		settings: set, box: box, log: log, ways: map[models.Source]*way{},
		used: hold[struct{}](signin.Lasts), begun: hold[begun](signin.Lasts), proven: hold[proven](ticketLasts),
	}
	for _, k := range kinds {
		s.ways[k.source] = newWay(k, log)
	}
	set.Tell(func(values settings.Values) {
		for _, w := range s.ways {
			w.take(values, func() (client, error) {
				known, err := s.reveal(w.kind.secret, values)
				if err != nil {
					return nil, err
				}
				return w.kind.open(values, known, log)
			})
		}
	})
	return s
}

// Way is one of them, for whoever looks after it.
type Way struct {
	Source models.Source
	On     bool
	// SetUp is whether anybody has said anything about it yet.
	SetUp bool
	// Button is what people press for it, where it has one.
	Button string

	Health
}

// All is all of them, in the order that they are shown in.
func (s *Service) All() []Way {
	all := make([]Way, len(kinds))
	for i, k := range kinds {
		all[i] = s.Way(k.source)
	}
	return all
}

// Way is a single one.
func (s *Service) Way(source models.Source) Way {
	w, values := s.ways[source], s.settings.Now()
	return Way{Source: source, On: w.kind.on(values), SetUp: w.kind.known(values), Button: w.kind.button(values), Health: w.state()}
}

// Buttons is those that the sign-in page has a button for.
func (s *Service) Buttons() []Way {
	var buttons []Way
	for _, one := range s.All() {
		if one.On && one.Button != "" {
			buttons = append(buttons, one)
		}
	}
	return buttons
}

// ready is the client of a way, with what it was made from, or why nobody can sign in like that.
func ready[C client](s *Service, source models.Source) (one C, set *setUp, err error) {
	w := s.ways[source]
	set = w.now()
	switch {
	case set.wrong != nil:
		return one, set, signin.Unavailable(w.kind.called, set.wrong)
	case set.client == nil:
		return one, set, signin.Unavailable(w.kind.called, errOff)
	}
	one, _ = set.client.(C) // Each kind makes only one sort of them.
	return one, set, nil
}

var errOff = errors.New("nobody signs in with it here")

// Run asks each way that is on whether it works: once it has been set up, when somebody could
// not sign in with it, and every minute for as long as it does not. It ends with ctx.
func (s *Service) Run(ctx context.Context) {
	if values := s.settings.Now(); values.SAML.On && !values.SAML.Key.There() {
		if err := s.MakeKey(ctx, values.SAML.Address, ""); err != nil && ctx.Err() == nil {
			s.log.Error("could not make the key that this server signs with for SAML", "error", err)
		}
	}
	var all sync.WaitGroup
	for _, w := range s.ways {
		all.Go(func() { w.follow(ctx) })
	}
	all.Wait()
}

// AskAll asks each way that is on whether it works, and waits for what comes of that.
func (s *Service) AskAll(ctx context.Context) {
	var all sync.WaitGroup
	for _, w := range s.ways {
		all.Go(func() { w.ask(ctx) })
	}
	all.Wait()
}

// Look has a way asked that somebody looks at now, unless that was done a moment ago.
func (s *Service) Look(source models.Source) { s.ways[source].want(time.Minute) }
