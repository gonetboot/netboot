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

import "time"

// What only this package uses, for its tests.
var (
	RoleOf      = roleOf
	Folded      = folded
	CanonicalDN = canonicalDN
	Hold        = hold[string]
)

// The most that are held.
const (
	MostOfOne = mostOfOne
	MostOfAll = mostOfAll
)

// Put and Take are for a test of what is held.
func (h *held[T]) Put(name, owner string, is T) bool { return h.put(name, owner, is) }

// Take is the other of them.
func (h *held[T]) Take(name string) (T, bool) { return h.take(name) }

// Hurry has a way that does not work asked again all the time, and any of them as soon as
// somebody could not sign in with it.
func (s *Service) Hurry() {
	for _, w := range s.ways {
		w.again, w.unproven = time.Millisecond, 0
	}
}
