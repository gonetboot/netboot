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

import (
	"slices"
	"time"
)

// Progress is how far something is that is on its way.
type Progress struct {
	Came, All int64 // in bytes. All is 0 as long as nobody knows.
	// Unpacking is set once an image is all here, and its files are taken out of it. That is
	// what the two numbers are about then.
	Unpacking bool
	// Left is about how long that still takes, and 0 as long as nobody can tell.
	Left time.Duration
	// WaitingFor is the machines that still install from what is here. Until they are done, what
	// came does not take its place.
	WaitingFor []string
}

const (
	// lately is how far back it counts how fast something came. What it did before says little
	// of what it will do.
	lately = 30 * time.Second
	// soonest is how long something has to have come for anybody to say how fast it does.
	soonest = 3 * time.Second
)

// pace is how fast something comes.
type pace struct{ marks []mark }

// mark is how much had come at a time.
type mark struct {
	at   time.Time
	came int64
}

// add keeps how much has come by now. Once a second is often enough.
func (p *pace) add(now time.Time, came int64) {
	if last := len(p.marks) - 1; last >= 0 && now.Sub(p.marks[last].at) < time.Second {
		return
	}
	old := 0
	for old+1 < len(p.marks) && now.Sub(p.marks[old+1].at) >= lately {
		old++
	}
	p.marks = append(slices.Delete(p.marks, 0, old), mark{now, came})
}

// left is how long the rest takes if it goes on like this.
func (p *pace) left(now time.Time, came, all int64) time.Duration {
	if len(p.marks) == 0 || came >= all {
		return 0
	}
	first := p.marks[0]
	took, got := now.Sub(first.at), came-first.came
	if took < soonest || got <= 0 {
		return 0
	}
	return time.Duration(float64(took) / float64(got) * float64(all-came))
}
