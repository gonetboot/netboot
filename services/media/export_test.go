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

package media

import "time"

// Wait returns once nothing is done for a system any more.
func (s *Service) Wait(id uint64) {
	if j := s.allJobs()[id]; j != nil {
		<-j.ended
	}
}

// Patience is how long it waits for an upload, and before it asks the database again.
func (s *Service) Patience(silence, pause time.Duration) { s.silence, s.pause = silence, pause }

// Room has a store be on a disk with so much room.
func (s *Store) Room(room func(folder string) (free, all int64, err error)) { s.room = room }

// Flush has a store be on a disk that writes down what is in a folder like this.
func (s *Store) Flush(flush func(folder string) error) { s.flush = flush }

// Amount is bytes in words, and Reason is what somebody is told of an error. InMemory is how
// many gigabytes it takes to install what is that large. WriteDown is what every disk does.
var (
	Amount    = amount
	Reason    = reason
	InMemory  = inMemory
	WriteDown = flush
)

// Pace is how fast something comes.
type Pace = pace

// Add keeps how much has come by now.
func (p *pace) Add(now time.Time, came int64) { p.add(now, came) }

// Left is how long the rest takes.
func (p *pace) Left(now time.Time, came, all int64) time.Duration { return p.left(now, came, all) }
