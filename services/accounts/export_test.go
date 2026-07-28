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
	"encoding/base64"
	"sync"
	"time"
)

// A password takes long to try on purpose. In the tests of everything but that, it need not.
func init() { usualCost = cost{memory: 64, passes: 1, threads: 1} }

// SetClock has a service go by another clock.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// busy is held by the test that has the hashes wait, because two would wait for each other.
var busy sync.Mutex

// Busy has as many passwords worked on as may be at once, so that whatever comes next waits
// until the test goes on.
func Busy() (goOn func()) {
	nobodysHash() // It takes one of the places the first time.
	busy.Lock()
	for range cap(hashing) {
		hashing <- struct{}{}
	}
	return func() {
		for range cap(hashing) {
			<-hashing
		}
		busy.Unlock()
	}
}

func encoded(b []byte) string { return base64.RawStdEncoding.EncodeToString(b) }
