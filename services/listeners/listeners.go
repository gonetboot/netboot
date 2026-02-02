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

// Package listeners runs the services that listen on ports of their own, such as TFTP and
// DHCP. Each can be stopped, or started anew with other settings, while the server runs.
//
// One that cannot listen stops nothing else. Its port is one that other programs want too, or
// that not everybody may use, and whoever puts that right needs the pages that say so.
package listeners

import (
	"context"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// Service is something that listens, from when it is made until it is closed.
type Service interface {
	// Addrs is where it listens.
	Addrs() []netip.AddrPort

	// Close lets go of its ports at once. What it has under way goes on.
	Close()

	// Wait closes it, and returns when nothing is under way any more. What still is when ctx is
	// done is cut short. Several can wait at once, each for as long as it likes.
	Wait(ctx context.Context)
}

// Status is what has become of a service.
type Status string

// Every status there is.
const (
	Off       Status = "off" // It is not meant to run.
	Starting  Status = "starting"
	Listening Status = "listening"
	Failed    Status = "failed" // It is meant to run, and does not.
)

// State is how a service is.
type State struct {
	Status Status

	// Since is when that began. It is not set for a service that nobody has started yet.
	Since time.Time

	// Addrs is where it listens, if it does.
	Addrs []netip.AddrPort

	// Why is why it failed, for whoever runs this server: whole sentences, with what to do about
	// it if that is known.
	Why string
}

const (
	// startFor is how long a service can take to start. Whoever started it is waiting.
	startFor = 5 * time.Second
	// finishFor is how long a service that was stopped can take for what it has under way. A
	// machine that is being sent a file has it by then.
	finishFor = time.Minute
)

// Listeners runs services, one under each name.
type Listeners struct {
	log *slog.Logger

	mu        sync.Mutex // is for all that is below, and never held for long
	names     map[string]*listener
	finishing map[Service]bool // were stopped, and have something under way
	closed    bool
}

// listener is a name, and what runs under it.
type listener struct {
	change  sync.Mutex // is held for as long as it takes to start or stop it
	service Service
	state   State
}

// New is a place for services to run in. None does yet.
func New(log *slog.Logger) *Listeners {
	return &Listeners{log: log, names: map[string]*listener{}, finishing: map[Service]bool{}}
}

// Start runs a service under a name, in place of the one that did. open makes it, once the old
// one has let go of its ports. The context that open is given is only for that, and ends soon.
//
// It returns when the service listens or has failed. If ctx ends, that changes nothing for the
// service: whoever has started one can go away.
func (l *Listeners) Start(ctx context.Context, name string, open func(ctx context.Context) (Service, error)) State {
	one := l.named(name)
	one.change.Lock()
	defer one.change.Unlock()
	if state := l.put(one, nil, State{Status: Starting}); state.Status != Starting {
		return state
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), startFor)
	defer cancel()
	service, err := open(ctx)
	if err != nil {
		l.log.Error("not listening", "service", name, "error", err)
		return l.put(one, nil, State{Status: Failed, Why: why(err)})
	}
	addrs := service.Addrs()
	for _, addr := range addrs {
		l.log.Info("listening", "addr", addr, "service", name)
	}
	return l.put(one, service, State{Status: Listening, Addrs: addrs})
}

// Stop stops a service, or gives up on one that has failed. Its ports are free when this
// returns. What it has under way goes on for a while, and is not waited for.
func (l *Listeners) Stop(name string) {
	one := l.named(name)
	one.change.Lock()
	defer one.change.Unlock()
	if l.State(name).Status == Off {
		return
	}
	l.put(one, nil, State{Status: Off})
	l.log.Info("turned off", "service", name)
}

// State is how a service is. It is known at once, also while the service is being started.
func (l *Listeners) State(name string) State {
	one := l.named(name)
	l.mu.Lock()
	defer l.mu.Unlock()
	return one.state
}

// Close stops every service for good: none can be started after it. It returns when nothing is
// under way any more. What still is when ctx is done is cut short.
func (l *Listeners) Close(ctx context.Context) {
	l.mu.Lock()
	for _, one := range l.names {
		l.swap(one, nil, State{Status: Off})
	}
	l.closed = true
	finishing := slices.Collect(maps.Keys(l.finishing))
	l.mu.Unlock()

	var all sync.WaitGroup
	for _, service := range finishing {
		all.Go(func() { service.Wait(ctx) })
	}
	all.Wait()
}

// named is what there is under a name, which is nothing at first.
func (l *Listeners) named(name string) *listener {
	l.mu.Lock()
	defer l.mu.Unlock()
	one := l.names[name]
	if one == nil {
		one = &listener{state: State{Status: Off}}
		l.names[name] = one
	}
	return one
}

// put writes down what runs under a name now, and how that is. When all is closed, a service
// that comes too late is closed as well.
func (l *Listeners) put(one *listener, service Service, state State) State {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		if service != nil {
			service.Close()
		}
		return one.state
	}
	l.swap(one, service, state)
	return one.state
}

// swap puts a service in the place of the one that ran there, which finishes what it has under
// way. A machine that has half a file would have to begin again.
func (l *Listeners) swap(one *listener, service Service, state State) {
	if old := one.service; old != nil {
		old.Close()
		l.finishing[old] = true
		go l.finish(old)
	}
	state.Since = time.Now()
	one.service, one.state = service, state
}

// finish gives a service that is closed the time for what it has under way.
func (l *Listeners) finish(service Service) {
	ctx, cancel := context.WithTimeout(context.Background(), finishFor)
	defer cancel()
	service.Wait(ctx)

	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.finishing, service)
}
