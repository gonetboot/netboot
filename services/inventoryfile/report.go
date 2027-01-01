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
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/names"
)

// Did is what was done to something.
type Did int

// What can be done.
const (
	Added Did = iota
	Changed
	Removed
)

// Change is something that is another way since a file was applied.
type Change struct {
	Did  Did
	Kind string // such as boot entry
	Name string // which the install defaults have none of
	Was  string // what it was called, if that is something else

	// What is the parts that are different, by where the file has them. What they say is left
	// out, because it can be a password.
	What []string
}

// Report is what came of applying a file, or what would.
type Report struct {
	DryRun  bool
	Changes []Change
	Same    int // how many were already as the file has them

	// Left is what is here and not in the file, where nobody asked to have it removed, and
	// Starters the starter files among it that somebody has changed, which stay in any case.
	Left     []Change
	Starters []string

	// Installs is the machines that install the next time they boot, and would not have. OwnDisk
	// is those that were added with something to boot and go to their own disks first.
	Installs []string
	OwnDisk  []string

	// Missing is what boot entries in the file load that is not on this server.
	Missing []media.Missing
}

// kinds is what there is in a file, in the order that it has them.
var kinds = []string{"network", "snippet", "template", "boot entry", "group", "machine", "install defaults"}

// sort puts what was done in the order of the file. It was done in another one, so that nothing
// was in the way of something else.
func (r *Report) sort() {
	slices.SortStableFunc(r.Changes, func(a, b Change) int {
		return cmp.Or(cmp.Compare(slices.Index(kinds, a.Kind), slices.Index(kinds, b.Kind)), cmp.Compare(a.Did, b.Did), names.Compare(a.Name, b.Name))
	})
}

// String is the report as somebody reads it.
func (r *Report) String() string {
	did, counted, one, several := []string{"added", "changed", "removed"}, "%d %s", "was", "were"
	if r.DryRun {
		did, counted, one, several = []string{"add", "change", "remove"}, "%d to %s", "is", "are"
	}
	var lines, counts []string
	for _, change := range r.Changes {
		lines = append(lines, did[change.Did]+" "+change.String())
	}
	for i, word := range did {
		if n := r.count(Did(i)); n > 0 {
			counts = append(counts, fmt.Sprintf(counted, n, word))
		}
	}
	sum := "Nothing to change."
	if counts != nil {
		sum = listed(counts) + "."
	}
	switch {
	case r.Same == 1:
		sum += " 1 " + one + " as the file has it already."
	case r.Same > 1:
		sum += fmt.Sprintf(" %d %s as the file has them already.", r.Same, several)
	}
	if r.DryRun && counts != nil {
		sum += " Nothing has been changed."
	}

	parts := []string{sum}
	if lines != nil {
		parts = []string{strings.Join(lines, "\n"), sum}
	}
	if r.Installs != nil {
		parts = append(parts, "Installing the next time they boot, which wipes their disks: "+listed(r.Installs)+".")
	}
	if r.OwnDisk != nil {
		parts = append(parts, "New machines boot from their own disks, so that none of them installs anything: "+listed(r.OwnDisk)+
			". With --install they boot what they are set to.")
	}
	for _, one := range r.Missing {
		parts = append(parts, missing(one))
	}
	if r.Left != nil {
		parts = append(parts, "Here and not in the file, and left as they are. With --prune they are removed:"+r.left())
	}
	if r.Starters != nil {
		parts = append(parts, "Starter files that somebody has changed here, and that are not in the file, stay as they are: "+listed(r.Starters)+".")
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func (r *Report) count(did Did) (n int) {
	for _, change := range r.Changes {
		if change.Did == did {
			n++
		}
	}
	return n
}

func (r *Report) left() (lines string) {
	for _, kind := range kinds {
		var those []string
		for _, one := range r.Left {
			if one.Kind == kind {
				those = append(those, one.Name)
			}
		}
		if those != nil {
			lines += "\n  " + kind + ": " + listed(those)
		}
	}
	return lines
}

// String is what it was done to, and which parts of that.
func (c Change) String() string {
	text := strings.TrimSpace(c.Kind + " " + c.Name)
	if c.Was != "" {
		text += ", which was " + c.Was
	}
	if c.What != nil {
		text += ": " + strings.Join(c.What, ", ")
	}
	return text
}

func missing(one media.Missing) string {
	who, get := "Boot entry "+listed(one.Entries)+" boots", "Get "+one.Label+" under Media."
	if len(one.Entries) > 1 {
		who = "Boot entries " + listed(one.Entries) + " boot"
	}
	if one.Label == "" {
		get = "Get that system under Media, where its name, version and architecture make the path."
	}
	return who + " from /media/" + one.Slug + ", which this server does not have. " + get
}

// listed is some names in a sentence. Of more than fill a screen nobody reads each, so the rest
// of them are a number.
func listed(all []string) string {
	const most = 20
	if more := len(all) - most; more > 0 {
		all = append(slices.Clone(all[:most]), fmt.Sprintf("%d more", more))
	}
	last := len(all) - 1
	if last < 1 {
		return strings.Join(all, "")
	}
	return strings.Join(all[:last], ", ") + " and " + all[last]
}

// plain is a name for a terminal, which would do some of what somebody can put into one.
func plain(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(name)
	}
	return name
}

// differences is what is not the same in two of a kind, by where a file has it: variables.disk,
// or interfaces.eth0.address. Of a card or a variable that only one of them has there is no more
// than its name.
func differences(at string, a, b reflect.Value) (all []string) {
	inside := func(name string) string { return strings.TrimPrefix(at+"."+plain(name), ".") }
	if a.Kind() == reflect.Struct {
		for field, value := range a.Fields() {
			all = append(all, differences(inside(field.Tag.Get("yaml")), value, b.FieldByIndex(field.Index))...)
		}
		return all
	}
	was, is := named(a), named(b)
	if was == nil {
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			all = append(all, at)
		}
		return all
	}
	either := maps.Clone(was)
	maps.Copy(either, is)
	for _, name := range slices.SortedFunc(maps.Keys(either), names.Compare) {
		x, had := was[name]
		y, has := is[name]
		if had && has {
			all = append(all, differences(inside(name), x, y)...)
		} else {
			all = append(all, inside(name))
		}
	}
	return all
}

// named is what is in variables or in a list of cards by its name, and nil for anything else.
func named(value reflect.Value) map[string]reflect.Value {
	all := map[string]reflect.Value{}
	switch {
	case value.Kind() == reflect.Map:
		for name, one := range value.Seq2() {
			all[name.String()] = one
		}
	case value.Kind() == reflect.Slice && value.Type().Elem().Kind() == reflect.Struct:
		for _, one := range value.Seq2() {
			all[one.FieldByName("Name").String()] = one
		}
	default:
		return nil
	}
	return all
}
