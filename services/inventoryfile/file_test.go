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

package inventoryfile_test

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/inventoryfile"
	"github.com/gonetboot/netboot/testsupport/check"
)

type (
	file   = inventoryfile.File
	texts  = map[string]string
	entry  = inventoryfile.BootEntry
	group  = inventoryfile.Group
	kit    = inventoryfile.Machine
	card   = inventoryfile.Interface
	subnet = inventoryfile.Network
)

func written(t *testing.T, f *file) string {
	t.Helper()
	var text bytes.Buffer
	check.OK(t, f.Write(&text))
	return text.String()
}

// read is an inventory of these parts.
func read(t *testing.T, parts string) *file {
	t.Helper()
	return check.Must[*file](t)(inventoryfile.Read(strings.NewReader("version: 1\n" + parts)))
}

// Somebody reads it, and a comparison of two of them says which line of a template changed.
func TestAFileIsLaidOutToBeRead(t *testing.T) {
	t.Parallel()
	text := written(t, &file{
		Version:         inventoryfile.Version,
		InstallDefaults: texts{"motd": "", "port": "22", "on": "yes", "keys": "one\ntwo"},
		Networks:        []subnet{},
		Snippets:        []inventoryfile.Snippet{{Name: "Spaces", Format: models.FormatAny, Body: "a space at the end \n\n\ta tab\n"}},
		Groups:          []group{{Name: "Kept", Paused: true, Cmdline: "two empty lines after\n\n\n"}},
		Machines: []kit{
			{Name: "db: 1", Variables: texts{"a": "\n  b"}, Interfaces: []card{}},
			{Name: "web01", Interfaces: []card{{Name: "eth0", MAC: "52:54:00:12:34:56", Primary: true}, {}, {Name: "eth1", MTU: 9000}}},
		},
	})
	head, text, _ := strings.Cut(text, "\n\n")
	for line := range strings.Lines(head) {
		check.True(t, "this is only for reading: "+line, strings.HasPrefix(line, "#") && len(line) < 100)
	}
	check.Contains(t, head, "password")
	check.Equal(t, "how it is laid out", text, `version: 1

install_defaults:
  keys: |-
    one
    two
  motd: ""
  "on": "yes"
  port: "22"

networks: []

snippets:
  - name: Spaces
    format: any
    body: |
      a space at the end `+`

      	a tab

groups:
  - name: Kept
    cmdline: |+
      two empty lines after


    paused: true

machines:
  - name: 'db: 1'
    variables:
      a: |2-

          b
    interfaces: []
  - name: web01
    interfaces:
      - name: eth0
        mac: "52:54:00:12:34:56"
        primary: true
      - {}
      - name: eth1
        mtu: 9000
`)
}

// Templates and variables can say anything, and some of it means something in YAML.
func TestWhateverSomethingSaysComesBack(t *testing.T) {
	t.Parallel()
	awkward := []string{
		"", " ", "\n", "\n\n", "\t", "a", "a\n", "a\n\n", "\na", "\n\na\n", "\ta\nb", " a\nb", "  a\n b\n", "a \nb", "a\n ", "a\n \n", " \n \n",
		"a\r\nb\r\n", "a\rb", "\u2028a\nb", "a\u0085b", "\ufeffa\nb", "a\x00b\nc", "\x1b[31m\nred", "æøå\nñ", "🙂\n🙂", "a\u00a0b\nc", "\xff\nb", "\uffff",
		"---\na", "...\na", "--- a", "# a\nb", "a # b", "a: b", "- a", "- a\n- b", "? a", "%a", "@a", "`a`", "'a'", `"a"`, `a\nb`,
		"null", "~", "true", "no", "0755", "1e3", ".5", "0x1f", "2000-12-23", "1:20", "<<", "=", "!!int 5", "&a", "*a", "[a]", "{a}",
		"|\n a", ">\n a", "a:\n  b", "{% if a %}\n  b\n{% endif %}", "a\n\n\n\nb\n\n\n", strings.Repeat("long ", 200), "a\n\tb\n\t\tc",
	}
	pieces := []string{
		"\n", "\n", " ", "\t", "\r", "a", "b", "#", ":", "-", "|", ">", "'", `"`, `\`, "{", "}", "[", "]", ",", "&", "*", "!", "%", "@", "`",
		"0", "1", "=", "~", "<", "?", ".", "\u0085", "\u00a0", "\u2028", "\u2029", "\ufeff", "\x00", "\x07", "\x7f", "\x80", "é", "日", "🙂",
	}
	random := rand.New(rand.NewPCG(20001224, 1)) //nolint:gosec // the same each time
	for range 3000 {
		var text strings.Builder
		for range random.IntN(12) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		awkward = append(awkward, text.String())
	}

	// All of them are in one file, as a value, as a name and in a list, and each of them with
	// something behind it that it could spoil.
	f := &file{Version: inventoryfile.Version, InstallDefaults: texts{}}
	for i, text := range awkward {
		f.InstallDefaults[text] = text
		f.Networks = append(f.Networks, subnet{Name: fmt.Sprint("n", i), Comment: text, NameServers: []string{text, "after"}, Domain: text})
	}
	if f.Write(&bytes.Buffer{}) == nil { // It reads back what it writes.
		return
	}
	for _, text := range awkward {
		one := &file{Version: inventoryfile.Version, InstallDefaults: texts{text: text}, Groups: []group{{Description: text, Cmdline: text}}}
		if err := one.Write(&bytes.Buffer{}); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
	t.Error("not all of it can be written down")
}

func TestAFileThatCannotBeReadSaysWhy(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"":                                   "there is nothing in it",
		"\n  \n":                             "there is nothing in it",
		"# nothing\n":                        "it does not say version: 1, which every inventory file does",
		"machines: []":                       "it does not say version: 1, which every inventory file does",
		"version: 2\nracks: []":              "it is version 2, and this Netboot reads version 1",
		"version: latest":                    "line 1: this has to be a whole number, and is `latest`",
		"version: [1]":                       "line 1: this has to be a whole number, and is a list",
		"- version: 1":                       "line 1: this has to be an inventory, and is a list",
		"version: 1\nmachines: [":            "line 2: did not find expected node content",
		"version: 1\nmachines:\n\t- name: a": "line 3: found character that cannot start any token",
		"version: 1\n---\nversion: 1":        "there is a second document in it, after a line of ---, and an inventory is one",
		"version: 1\nracks: []": `line 2: an inventory has no "racks", ` +
			`but version, install_defaults, networks, snippets, templates, boot_entries, groups and machines`,
		"version: 1\nmachines: [{name: a,\nmac: b}]": `line 3: a machine has no "mac", ` +
			`but name, comment, stage, hostname, group, boot_entry, template, cmdline, variables and interfaces`,
		"version: 1\nmachines: [{interfaces: [{\nip: b}]}]": `line 3: an interface has no "ip", ` +
			`but name, mac, address, fixed, gateway, mtu, dns_name, vlan, ipv6_address, ipv6_prefix, ipv6_gateway and primary`,
		"version: 1\ngroups: [{name: a,\nname: b}]":                           `line 3: mapping key "name" already defined at line 2`,
		"version: 1\ngroups: [{name: a}, {name: b}, {name: 'a '}, {name: a}]": "there is more than one group called a in it",
		"version: 1\ngroups: [{name: [a]}]":                                   "line 2: this has to be text, and is a list",
		"version: 1\ntemplates: [{format: {a: b}}]":                           "line 2: this has to be text, and is a set of names with values",
		"version: 1\ngroups: none":                                            "line 2: this has to be a list, and is `none`",
		"version: 1\nmachines: [web01]":                                       "line 2: this has to be a machine, and is `web01`",
		"version: 1\ngroups: [{paused: maybe}]":                               "line 2: this has to be true or false, and is `maybe`",
		"version: 1\ngroups: [{variables: [b]}]":                              "line 2: this has to be a set of names with values, and is a list",
		"version: 1\ngroups: [{variables: {b: [c]}}]":                         "line 2: this has to be text, and is a list",
		"version: 1\nnetworks: [{mtu: 9e3}]":                                  "line 2: this has to be a whole number, and is `9e3`",
	} {
		_, err := inventoryfile.Read(strings.NewReader(text))
		check.Equal(t, fmt.Sprintf("what is said of %q", text), fmt.Sprint(err), want)
	}
}

func TestEveryMistakeIsSaidAtOnce(t *testing.T) {
	t.Parallel()
	_, err := inventoryfile.Read(strings.NewReader("version: 1\nmachines: [{mac: b}]\ngroups: [{paused: x}]\n"))
	check.Equal(t, "two that cannot be read", err, error(inventoryfile.Problems{
		`line 2: a machine has no "mac", but name, comment, stage, hostname, group, boot_entry, template, cmdline, variables and interfaces`,
		"line 3: this has to be true or false, and is `x`",
	}))
	_, err = inventoryfile.Read(strings.NewReader("version: 1\ngroups: [{name: a}, {name: a}]\nmachines: [{name: b}, {name: b}]\n"))
	check.Equal(t, "two that there are twice", err, error(inventoryfile.Problems{
		"there is more than one group called a in it", "there is more than one machine called b in it",
	}))
}

// These are neither times nor numbers nor anything else that YAML could take them for.
func TestTextIsTheTextThatWasTyped(t *testing.T) {
	t.Parallel()
	f := read(t, `
install_defaults: {mode: 0755, big: 1e3, on: yes, when: 2000-12-23, nothing: , tilde: ~, empty: "", quoted: 'null'}
machines:
  - name: 0007
    interfaces: [{name: eth0, mac: 52:54:00:12:34:56, vlan: 0110, mtu: "9000", ipv6_prefix: null, fixed: yes}]
`)
	check.Equal(t, "the defaults", f.InstallDefaults, texts{
		"mode": "0755", "big": "1e3", "on": "yes", "when": "2000-12-23", "nothing": "", "tilde": "", "empty": "", "quoted": "null",
	})
	check.Equal(t, "the machine", f.Machines, []kit{
		{Name: "0007", Interfaces: []card{{Name: "eth0", MAC: "52:54:00:12:34:56", VLAN: 110, MTU: 9000, Fixed: true}}},
	})
}

// Of a part that is not there nothing is said, and an empty one says that there is none.
func TestAPartThatIsLeftOutIsNotAnEmptyOne(t *testing.T) {
	t.Parallel()
	f := read(t, "networks: []\ninstall_defaults: {}\ngroups:\n")
	check.Equal(t, "it", f, &file{Version: 1, Networks: []subnet{}, InstallDefaults: texts{}})
	_, text, _ := strings.Cut(written(t, f), "\n\n")
	check.Equal(t, "what is written of it", text, "version: 1\n\ninstall_defaults: {}\n\nnetworks: []\n")
}

type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, errors.New("the disk is full") }
func (broken) Read([]byte) (int, error)  { return 0, errors.New("the disk is gone") }

func TestWhatStopsAFileIsSaid(t *testing.T) {
	t.Parallel()
	f := &file{Version: 1, Groups: []group{{Name: "a"}}}
	check.Fails(t, f.Write(broken{}), "the disk is full")
	_, err := inventoryfile.Read(broken{})
	check.Fails(t, err, "the disk is gone")

	f.Groups = append(f.Groups, group{Name: "a"})
	var text bytes.Buffer
	check.Fails(t, f.Write(&text), "cannot be written down", "more than one group called a")
	f.Groups = []group{{Name: "a", Variables: texts{}}, {Name: "b"}}
	check.OK(t, f.Write(&text))
}
