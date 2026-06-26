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

// Package variables is what answer files are told that Netboot cannot know: who can log in,
// which time zone, what else to install. Each has a name and a value. They can be set for this
// server, for a boot entry, a group and a machine, where whatever is nearer to the machine has
// the last word, one name at a time.
//
// What a mistake in one of them costs is an install, and what was on the disk with it. So the
// ones that Netboot knows are looked at when they are saved, and not when a machine boots.
package variables

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gonetboot/netboot/apierr"
)

// Source is who says something.
type Source string

// The sources, the nearest to the machine last.
const (
	FromServer    Source = "server"
	FromBootEntry Source = "boot_entry"
	FromGroup     Source = "group"
	FromMachine   Source = "machine"
)

// Level is what one of them says.
type Level struct {
	From   Source
	Values map[string]string
}

// Value is what holds for a machine in the end, and who says so.
type Value struct {
	Value string
	From  Source
}

// Merge puts levels together, of which a later one has the last word. A value that is empty
// is one too: a machine can do without what its group has.
//
// Whoever says where to look for the disk has the last word about which one it is, too. What is
// on the disk that a group names would be lost otherwise, on a machine that is set to be
// installed onto its only NVMe disk.
func Merge(levels ...Level) map[string]Value {
	all := map[string]Value{}
	for _, level := range levels {
		if _, looks := level.Values["disk_type"]; looks {
			delete(all, "disk")
			delete(all, "windows_disk")
		}
		for name, value := range level.Values {
			all[name] = Value{value, level.From}
		}
	}
	return all
}

const (
	longestName = 64
	// room is what the column holds, of all of them together as JSON.
	room = 1<<16 - 1
)

var nameShape = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// Filled is what Netboot tells every answer file by itself, about the machine that reads it.
var Filled = []string{
	"arch", "autoinstall_url", "base_url", "boot_entry", "comment", "debian_network_args", "disk_name", "disk_patterns",
	"disk_search", "display_name", "fqdn", "gateway", "group", "hostname", "interface_names", "interfaces", "name",
	"name_servers", "partition_suffix", "primary", "primary_interface", "report_failed_url", "report_url", "stage", "uefi",
	"variables", "windows_sources",
}

// words mean something else in a template, whatever is made of them.
var words = []string{
	"False", "None", "True", "and", "cycler", "dict", "else", "false", "gettext", "gonja", "if", "in", "is", "joiner",
	"lipsum", "loop", "namespace", "ngettext", "none", "not", "or", "range", "self", "true",
}

// Clean is variables as they are kept, and says what is wrong with them. A form has one place
// for all of them, so that is the first one by its name that something is wrong with.
func Clean(wrong apierr.Fields, field string, values map[string]string) map[string]string {
	kept := make(map[string]string, len(values))
	for _, name := range slices.Sorted(maps.Keys(values)) {
		kept[name] = One(wrong, field, name, values[name])
	}
	Fit(wrong, field, kept)
	return kept
}

// One is a single variable as it is kept, for a form with a place for each.
func One(wrong apierr.Fields, field, name, value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	checkName(wrong, field, name)
	if !utf8.ValidString(value) || strings.ContainsFunc(value, unseen) {
		wrong.Add(field, "%s has a character in it that cannot be seen.", name)
	}
	if read := known[name]; read != nil && value != "" {
		var why string
		if value, why = read(value); why != "" {
			wrong.Add(field, "%s %s", name, why)
		}
	}
	return value
}

// Fit says when there are more of them than there is room for.
func Fit(wrong apierr.Fields, field string, kept map[string]string) {
	if text, err := json.Marshal(kept); err != nil || len(text) > room {
		wrong.Add(field, "All of them together are too long. There is room for %d KB.", (room+1)>>10)
	}
}

func checkName(wrong apierr.Fields, field, name string) {
	switch {
	case name == "":
		wrong.Add(field, "Each of them needs a name.")
	case len(name) > longestName:
		wrong.Add(field, "The name of a variable may have %d characters at most.", longestName)
	case !nameShape.MatchString(name):
		wrong.Add(field, "“%s” can’t be the name of a variable. It takes letters, digits and underscores, and a letter first.", name)
	case slices.Contains(Filled, name):
		wrong.Add(field, "%s is what Netboot tells each machine by itself. Choose another name.", name)
	case slices.Contains(words, name):
		wrong.Add(field, "%s means something else in an answer file. Choose another name.", name)
	}
}

func unseen(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }
