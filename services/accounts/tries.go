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

package accounts

import (
	"net/netip"
	"slices"
	"sync"
	"time"
)

// How many passwords can be tried from one address: several at first, and then one each time
// it has waited. It stops somebody who tries one password on many accounts, which locking an
// account does not. Names that have no account to lock are counted the same way.
const (
	triesAtFirst = 10
	tryEvery     = 30 * time.Second
	// forgetTries is when an address that has not been heard from is as good as a new one.
	forgetTries = triesAtFirst * tryEvery
)

// tries is how many each address has left. It is forgotten when the server stops, which is
// no way in: an account that is locked stays locked.
type tries struct {
	mu     sync.Mutex
	spent  map[string]*spent
	tidied time.Time
}

// spent is when an address will have all of its tries again, and the names it used up those on
// that are not back yet, the oldest first. Each try puts it off by the time one takes to come
// back.
type spent struct {
	until time.Time
	on    []string
}

func newTries() *tries { return &tries{spent: map[string]*spent{}} }

// of is what an address has spent, without what has come back by now.
func (t *tries) of(address string, now time.Time) *spent {
	key := neighbourhood(address)
	s, known := t.spent[key]
	if !known {
		s = &spent{}
		t.spent[key] = s
	}
	if s.until.Before(now) {
		s.until = now
	}
	still := int((s.until.Sub(now) + tryEvery - 1) / tryEvery)
	s.on = s.on[max(len(s.on)-still, 0):]
	return s
}

// take uses one up, on a name. When there is none, it says how long until there is.
func (t *tries) take(address, name string, now time.Time) (wait time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tidy(now)

	s := t.of(address, now)
	if next := s.until.Add(tryEvery); next.Sub(now) > forgetTries {
		return next.Sub(now) - forgetTries
	}
	s.until = s.until.Add(tryEvery)
	s.on = append(s.on, name)
	return 0
}

// giveBack is for somebody who did get in, whose tries before that were their own mistakes. Those
// on other names stay spent, because whoever guesses at those can have an account as well.
func (t *tries) giveBack(address, name string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.of(address, now)
	all := len(s.on)
	s.on = slices.DeleteFunc(s.on, func(on string) bool { return on == name })
	s.until = s.until.Add(-tryEvery * time.Duration(all-len(s.on)))
}

// putBack returns a single one, which was of no use.
func (t *tries) putBack(address, name string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.of(address, now)
	for i, on := range slices.Backward(s.on) {
		if on == name {
			s.on = slices.Delete(s.on, i, i+1)
			s.until = s.until.Add(-tryEvery)
			return
		}
	}
}

// tidy forgets addresses that have all of their tries, now and then.
func (t *tries) tidy(now time.Time) {
	if now.Sub(t.tidied) < forgetTries {
		return
	}
	t.tidied = now
	for key, s := range t.spent {
		if s.until.Before(now) {
			delete(t.spent, key)
		}
	}
}

// neighbourhood is what counts as one address. In IPv6 that is a network of 64 bits, because
// whoever has one address there has all of them.
func neighbourhood(address string) string {
	addr, err := netip.ParseAddr(address)
	if err != nil || addr.Unmap().Is4() {
		return address
	}
	network, _ := addr.WithZone("").Prefix(64) // Every IPv6 address has 64 bits.
	return network.String()
}
