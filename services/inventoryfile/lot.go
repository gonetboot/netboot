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

package inventoryfile

import (
	"reflect"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/names"
)

// lot is all there is of one kind, in the file and here.
type lot[T thing] struct {
	*applying
	kind string // such as boot entry
	file []T    // nil when the file says nothing about this kind

	look func() ([]has[T], error)
	// draft is what one that is here would be, and save has it be that. Without an ID save adds
	// one.
	draft  func(id uint64, to T) (T, error)
	save   func(id uint64, to T) error
	remove func(id uint64) error
	// keep has one stay as it is here where the file does not say.
	keep func(to *T, is T)
	// aside takes from one that is here what another one can be waiting for: the addresses of a
	// network, and what a boot entry is in a path. Both are the third of its keys.
	aside func(was *has[T], to T) error

	is      []*has[T] // what each in the file is here, and nil for a new one
	gone    []has[T]  // what is here and to be removed
	refused []string  // what is in the file and could not be put in
	known   [3]map[string][]uint64
}

// read finds what is here of a kind, and which of it the file has.
func (l *lot[T]) read() error {
	if l.file == nil {
		return nil
	}
	here, err := l.look()
	if err != nil {
		return err
	}
	is, taken := match(l.file, here)
	l.file, l.is = slices.Clone(l.file), is
	for i, was := range l.is {
		if was != nil && l.keep != nil {
			l.keep(&l.file[i], was.is)
		}
	}
	for j := range here {
		switch one := &here[j]; {
		case taken[one] || one.asItCame:
		case one.starter:
			l.report.Starters = append(l.report.Starters, l.kind+" "+one.is.called())
		case l.options.Prune:
			l.gone = append(l.gone, *one)
		default:
			l.report.Left = append(l.report.Left, Change{Kind: l.kind, Name: one.is.called()})
		}
	}
	return nil
}

// match says what each thing in a file is here: the one with its name, or else the one that has
// another key of it, if it is the only one and nothing else in the file has that. Which of two
// is meant is not guessed.
func match[T thing](file []T, here []has[T]) (is []*has[T], taken map[*has[T]]bool) {
	is, taken = make([]*has[T], len(file)), map[*has[T]]bool{}
	var none T
	for n := range none.keys() {
		there, wants := map[string][]*has[T]{}, map[string][]int{}
		for j := range here {
			if key := here[j].is.keys()[n]; !taken[&here[j]] {
				there[key] = append(there[key], &here[j])
			}
		}
		for i, one := range file {
			if key := one.keys()[n]; is[i] == nil && key != "" {
				wants[key] = append(wants[key], i)
			}
		}
		for key, some := range wants {
			if those := there[key]; len(some) == 1 && len(those) == 1 {
				is[some[0]], taken[those[0]] = those[0], true
			}
		}
	}
	return is, taken
}

// put has what is in the file be here as it is there.
func (l *lot[T]) put() error {
	if err := l.makeWay(); err != nil {
		return err
	}
	var steps []step
	for i, to := range l.file {
		was := l.is[i]
		if was != nil && reflect.DeepEqual(was.is, to) {
			l.report.Same++
			continue
		}
		steps = append(steps, step{name: to.called(), do: func() error {
			if was == nil {
				err := l.save(0, to)
				if err == nil {
					l.did(Change{Did: Added, Kind: l.kind, Name: to.called()})
				}
				return err
			}
			is, err := l.draft(was.id, to)
			if err == nil && !reflect.DeepEqual(was.is, is) {
				err = l.save(was.id, to)
			}
			if err == nil {
				l.became(was.is, is)
			}
			return err
		}})
	}
	return l.do(steps)
}

// makeWay puts aside what is to be removed or to be somewhere else, so that two can change
// places. What cannot make way cannot be where the file has it either, and that is said then.
func (l *lot[T]) makeWay() error {
	if l.aside == nil || len(l.file) == 0 {
		return nil
	}
	for i, was := range l.is {
		if was != nil && was.is.keys()[2] != l.file[i].keys()[2] {
			if err := l.aside(was, l.file[i]); isFault(err) {
				return err
			}
		}
	}
	for i := range l.gone {
		var nowhere T
		if err := l.aside(&l.gone[i], nowhere); isFault(err) {
			return err
		}
	}
	return nil
}

// became writes down what is not the same any more about something. That is nothing when the file
// only has other words for it.
func (l *lot[T]) became(was, is T) {
	what := differences("", reflect.ValueOf(was), reflect.ValueOf(is))
	if what == nil {
		l.report.Same++
		return
	}
	one := Change{Did: Changed, Kind: l.kind, Name: is.called(), What: what}
	if was.called() != is.called() {
		one.Was = was.called()
	}
	l.did(one)
}

// prune removes what is here and not in the file.
func (l *lot[T]) prune() error {
	var steps []step
	for _, one := range l.gone {
		steps = append(steps, step{name: one.is.called(), do: func() error {
			err := l.remove(one.id)
			if err == nil {
				l.did(Change{Did: Removed, Kind: l.kind, Name: one.is.called()})
			}
			return err
		}})
	}
	l.gone = nil
	return l.do(steps)
}

// step is something to do to one of a kind.
type step struct {
	name string
	do   func() error
	why  error // it could not be done
}

// do does all of some steps in whatever order that can be done, because one can be in the way of
// another. What is left in the end is wrong with the file.
func (l *lot[T]) do(steps []step) error {
	for {
		var refused []step
		for _, one := range steps {
			if one.why = one.do(); isFault(one.why) {
				return one.why
			}
			if one.why != nil {
				refused = append(refused, one)
			}
		}
		if len(refused) == len(steps) {
			for _, one := range refused {
				l.refused = append(l.refused, one.name)
				l.refuse(the(l.kind, one.name), one.why)
			}
			return nil
		}
		steps = refused
	}
}

// isFault is whether something went wrong here, and is not wrong with the file.
func isFault(err error) bool { return err != nil && apierr.CodeOf(err) == "" }

// learn has a kind know what everything of it is called by now, for what else in the file goes
// by that.
func (l *lot[T]) learn(table string) func() error {
	return func() error {
		var rows []struct {
			ID   uint64
			Name string
		}
		for n := range l.known {
			l.known[n] = map[string][]uint64{}
		}
		err := l.tx.Table(table).Select("id", "name").Find(&rows).Error
		for _, row := range rows {
			for n, key := range keysOf(row.Name) {
				l.known[n][key] = append(l.known[n][key], row.ID)
			}
		}
		return err
	}
}

// refer is the one that something else in the file means by a name, in a field of its own.
// Nothing more is said about one that is in the file and could not be put in.
func (l *lot[T]) refer(from, field, to string) *uint64 {
	to = strings.TrimSpace(to)
	if to == "" {
		return nil
	}
	for n, key := range keysOf(to) {
		if those := l.known[n][key]; key != "" && len(those) == 1 {
			return &those[0]
		}
	}
	if !slices.ContainsFunc(l.refused, func(other string) bool { return other == to || names.Slug(other) == names.Slug(to) }) {
		wrong := apierr.Fields{}
		wrong.Add(field, "There is no %s called %s.", l.kind, plain(to))
		l.refuse(from, wrong.Err())
	}
	return nil
}
