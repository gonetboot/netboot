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

package directives

import (
	"cmp"
	"regexp"
)

// Field is a question to whoever puts in a directive, or begins a file.
type Field struct {
	Name, Label, Help string

	// Empty is what it means when nothing is in it, and Unit what a number in it counts.
	Empty, Unit string

	Type     string // text, boolean, choice, words, arguments or snippets
	Default  string
	Optional bool              // whether it can be left empty, as one without a default always can
	Options  []string          // of a choice
	Names    map[string]string // what an option is called that does not say so by itself
	Says     map[string]string // what there is to say about an option

	// Own is what it has where each machine can have its own. The default is that mostly, and then
	// it is not named.
	Own string

	// When is the answers to others with which this one is asked at all.
	When map[string]string

	// Shared is whether it is one answer with that of the same name in other directives.
	Shared bool
}

// CanBeEmpty is whether nothing is an answer too. Otherwise it is the default.
func (f *Field) CanBeEmpty() bool { return f.Optional || f.Default == "" }

// listed is whether a field is for the names of a list, and list is those of an answer. In a list of
// arguments a comma is a part of one, as in console=ttyS0,115200n8.
func (f *Field) listed() bool { return f.Type == "words" || f.Type == "arguments" }

func (f *Field) list(answer string) []string { return split(answer, f.Type == "words") }

// Own is how a value says that each machine has its own of it: the variable, and what is before and
// after that which the machines get that have none. Alone is one that has nothing for those.
type Own struct {
	Variable, Before, Otherwise, After string

	Alone bool
}

var (
	ofMachine = regexp.MustCompile(`^\{\{[\s(]*(\w+)[^{}]*\}\}$`)
	ofOthers  = regexp.MustCompile(`(?:\bdefault\(|\belse )"([^"]*)"`)
)

// ByMachine is how a field says so, or nil if a machine cannot have its own.
func (f *Field) ByMachine() *Own {
	text := cmp.Or(f.Own, f.Default)
	by := ofMachine.FindStringSubmatch(text)
	if by == nil {
		return nil
	}
	at := ofOthers.FindStringSubmatchIndex(text)
	if at == nil {
		return &Own{Variable: by[1], Before: text, Alone: true}
	}
	return &Own{Variable: by[1], Before: text[:at[2]], Otherwise: text[at[2]:at[3]], After: text[at[3]:]}
}
