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

package signin

// State is how a step of a trial went.
type State string

// The states. A step is not reached when one before it failed.
const (
	NotReached State = "not_reached"
	Passed     State = "passed"
	Failed     State = "failed"
)

// Step is one of the things that a trial goes through.
type Step struct {
	Name  string // for programs, such as "password"
	State State

	// Title says how it went, or what it is about while it is not reached.
	Title string
	// Detail is what was found, or what the other side said.
	Detail string
}

// Trial is what trying a provider comes to, step by step.
type Trial []Step

// NewTrial is one that has all of its steps ahead.
func NewTrial(steps ...Step) Trial {
	for i := range steps {
		steps[i].State = NotReached
	}
	return steps
}

// Of is how a step went. One that is not there was not reached.
func (t Trial) Of(name string) State {
	for _, step := range t {
		if step.Name == name {
			return step.State
		}
	}
	return NotReached
}

// Stopped is the step that it did not get past, or none.
func (t Trial) Stopped() (at Step) {
	for _, step := range t {
		if step.State == Failed {
			return step
		}
	}
	return at
}

// Pass says that the next step went well.
func (t Trial) Pass(title, detail string) { t.next(Passed, title, detail) }

// Fail says that the next step did not, which is where a trial ends.
func (t Trial) Fail(title, detail string) { t.next(Failed, title, detail) }

func (t Trial) next(state State, title, detail string) {
	for i := range t {
		if step := &t[i]; step.State == NotReached {
			step.State, step.Title, step.Detail = state, title, detail
			return
		}
	}
}
