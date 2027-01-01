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
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/saml"
)

// State is whether a way to sign in works.
type State string

// The states.
const (
	Off     State = "off"
	Waiting State = "waiting" // it has not been asked yet
	Working State = "working"
	Failing State = "failing"
)

// Health is how a way does, and what that is known by. Nobody asks a provider all the time, so it
// is as of the last time that it was asked, or that somebody signed in with it.
type Health struct {
	State   State
	AskedAt time.Time
	Since   time.Time // it has been like that
	// Steps is how far one comes with it while it fails, and Says what to look at then.
	Steps signin.Trial
	Says  string
	// Asking is that it is being asked, so that there will be news in a moment.
	Asking bool
}

// way is one of them as it is set up, and how it does.
type way struct {
	kind kind
	log  *slog.Logger

	again    time.Duration // how soon it is asked again while it does not work
	unproven time.Duration // how long it counts as working after it did, if somebody could not sign in with it

	mu     sync.Mutex
	set    *setUp
	health Health
	wake   chan struct{}
}

// setUp is what comes of the settings of a way. It is never changed, only replaced.
type setUp struct {
	values settings.Values
	client client // nothing when it is off, or cannot be used like that
	wrong  error  // why not, when it is on
}

func newWay(k kind, log *slog.Logger) *way {
	return &way{
		kind: k, log: log.With("with", k.source), again: time.Minute, unproven: 15 * time.Second,
		set: &setUp{}, health: Health{State: Off}, wake: make(chan struct{}, 1),
	}
}

func (w *way) now() *setUp {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.set
}

func (w *way) state() Health {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.health
}

// take goes by settings from now on. When they leave this way as it was, it goes on with what its
// client knows of the provider.
func (w *way) take(values settings.Values, open func() (client, error)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if reflect.DeepEqual(w.kind.of(w.set.values), w.kind.of(values)) {
		return
	}
	w.set, w.health = &setUp{values: values}, Health{State: Off}
	if !w.kind.on(values) {
		return
	}
	made, err := open()
	if err != nil {
		w.set.wrong = err
		w.health = Health{State: Failing, Since: time.Now(), Steps: signin.Trial{
			{Name: "settings", State: signin.Failed, Title: "It can’t be used as it is set up", Detail: apierr.Message(err)},
		}}
		// A server that was only told of SAML where it starts makes its key in a moment. If it can't, it says so then.
		if !errors.Is(err, saml.ErrNoKey) {
			w.log.Warn("a way to sign in cannot be used as it is set up", "error", err)
		}
		return
	}
	w.set.client = made
	w.health.State = Waiting
	w.ring()
}

// ring has follow ask.
func (w *way) ring() {
	w.health.Asking = true
	select {
	case w.wake <- struct{}{}:
	default: // It has been told already.
	}
}

// want has a way asked in a moment, unless that was done less than some time ago.
func (w *way) want(less time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.set.client != nil && time.Since(w.health.AskedAt) >= less {
		w.ring()
	}
}

// heard is how a sign-in went, which says as much as asking when somebody got in. When the
// provider could not be asked, it is seen whether that is still so.
func (w *way) heard(set *setUp, err error) {
	switch {
	case err == nil:
		w.found(set, nil)
	case apierr.CodeOf(err) == apierr.CodeUnavailable:
		w.want(w.unproven)
	}
}

// ask asks the provider whether it works, and keeps what comes of that.
func (w *way) ask(ctx context.Context) {
	set := w.now()
	if set.client == nil {
		return
	}
	trial := set.client.look(ctx)
	if ctx.Err() != nil {
		w.want(0) // Whoever wanted to know has gone, which says nothing about the provider.
		return
	}
	w.found(set, trial)
}

// found keeps how a way does, unless it has been set up differently meanwhile.
func (w *way) found(set *setUp, trial signin.Trial) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.set != set {
		return
	}
	is, at := Health{State: Working, AskedAt: time.Now()}, trial.Stopped()
	if at.Name != "" {
		is.State, is.Steps, is.Says = Failing, trial, w.kind.hint(at, set.values)
	}
	was := w.health
	switch is.Since = is.AskedAt; {
	case is.State == was.State:
		is.Since = was.Since
	case is.State == Failing:
		w.log.Warn("a way to sign in does not work", "why", at.Title, "detail", at.Detail)
	case was.State == Failing:
		w.log.Info("a way to sign in works again")
	}
	w.health = is
}

// follow asks when it is told to, and again and again while the way does not work.
func (w *way) follow(ctx context.Context) {
	for {
		var again <-chan time.Time
		if w.now().client != nil && w.state().State == Failing {
			again = time.After(w.again)
		}
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-again:
		}
		w.ask(ctx)
	}
}
