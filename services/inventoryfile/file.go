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

// Package inventoryfile is all that somebody has set up as one file: to keep beside everything
// else, to give to another server, and for a bad day.
//
// What is in it goes in and out by way of the services that look after each kind of thing. So
// nothing comes in that a page would have refused, and what is wrong is said in the same words.
package inventoryfile

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

// Version is of the format. Every file says which one it is in.
const Version = 1

// File is an inventory as it is written down. Its names are those that the API has, and where
// that has an ID there is a name. A part that is nil is one that the file says nothing about,
// which is something else than that there is none of it.
type File struct {
	Version         number            `yaml:"version"`
	InstallDefaults map[string]string `yaml:"install_defaults"`
	Networks        []Network         `yaml:"networks"`
	Snippets        []Snippet         `yaml:"snippets"`
	Templates       []Template        `yaml:"templates"`
	BootEntries     []BootEntry       `yaml:"boot_entries"`
	Groups          []Group           `yaml:"groups"`
	Machines        []Machine         `yaml:"machines"`
}

// Network is a network in a file.
type Network struct {
	Name        string   `yaml:"name"`
	Comment     string   `yaml:"comment"`
	Subnet      string   `yaml:"subnet"`
	Gateway     string   `yaml:"gateway"`
	NameServers []string `yaml:"name_servers"`
	Domain      string   `yaml:"domain"`
	MTU         number   `yaml:"mtu"`
	RangeFrom   string   `yaml:"range_from"`
	RangeTo     string   `yaml:"range_to"`
}

// Template is an answer file in a file.
type Template struct {
	Name    string        `yaml:"name"`
	Comment string        `yaml:"comment"`
	Format  models.Format `yaml:"format"`
	Body    string        `yaml:"body"`
}

// Snippet is a snippet in a file.
type Snippet Template

// BootEntry is a boot entry in a file.
type BootEntry struct {
	Name        string            `yaml:"name"`
	Slug        string            `yaml:"slug"`
	Description string            `yaml:"description"`
	Icon        string            `yaml:"icon"`
	Arch        models.Arch       `yaml:"arch"`
	Method      models.Method     `yaml:"method"`
	Kernel      string            `yaml:"kernel"`
	Initrds     []string          `yaml:"initrds"`
	Shim        string            `yaml:"shim"`
	Cmdline     string            `yaml:"cmdline"`
	Files       map[string]string `yaml:"files"`
	WimbootArgs string            `yaml:"wimboot_args"`
	Image       string            `yaml:"image"`
	Script      string            `yaml:"script"`
	Template    string            `yaml:"template"`
	Variables   map[string]string `yaml:"variables"`
}

// Group is a group in a file.
type Group struct {
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	BootEntry   string            `yaml:"boot_entry"`
	Template    string            `yaml:"template"`
	Cmdline     string            `yaml:"cmdline"`
	Variables   map[string]string `yaml:"variables"`
	Paused      bool              `yaml:"paused"`
}

// Machine is a machine in a file. It does not say what the machine boots next, because the
// server changes that after each install and a file would always be out of date about it.
type Machine struct {
	Name       string            `yaml:"name"`
	Comment    string            `yaml:"comment"`
	Stage      models.Stage      `yaml:"stage"`
	Hostname   string            `yaml:"hostname"`
	Group      string            `yaml:"group"`
	BootEntry  string            `yaml:"boot_entry"`
	Template   string            `yaml:"template"`
	Cmdline    string            `yaml:"cmdline"`
	Variables  map[string]string `yaml:"variables"`
	Interfaces []Interface       `yaml:"interfaces"`
}

// Interface is a network card of a machine in a file. Which network it is on follows from its
// address.
type Interface struct {
	Name        string `yaml:"name"`
	MAC         string `yaml:"mac"`
	Address     string `yaml:"address"`
	Fixed       bool   `yaml:"fixed"`
	Gateway     string `yaml:"gateway"`
	MTU         number `yaml:"mtu"`
	DNSName     string `yaml:"dns_name"`
	VLAN        number `yaml:"vlan"`
	IPv6Address string `yaml:"ipv6_address"`
	IPv6Prefix  number `yaml:"ipv6_prefix"`
	IPv6Gateway string `yaml:"ipv6_gateway"`
	Primary     bool   `yaml:"primary"`
}

// thing is any of these that there are several of.
type thing interface {
	called() string
	// keys is what one is known by, that before all else which comes first: its name, the same in
	// small letters, and what that is in a path. An empty one is none.
	keys() []string
}

func (n Network) called() string   { return strings.TrimSpace(n.Name) }
func (t Template) called() string  { return strings.TrimSpace(t.Name) }
func (s Snippet) called() string   { return strings.TrimSpace(s.Name) }
func (e BootEntry) called() string { return strings.TrimSpace(e.Name) }
func (g Group) called() string     { return strings.TrimSpace(g.Name) }
func (m Machine) called() string   { return strings.TrimSpace(m.Name) }

func (t Template) keys() []string { return keysOf(t.called()) }
func (s Snippet) keys() []string  { return keysOf(s.called()) }
func (g Group) keys() []string    { return keysOf(g.called()) }
func (m Machine) keys() []string  { return keysOf(m.called()) }

func (e BootEntry) keys() []string {
	keys := keysOf(e.called())
	keys[2] = cmp.Or(strings.TrimSpace(e.Slug), keys[2])
	return keys
}

// keys of a network has its addresses before what its name is in a path. Whoever gives it
// another name means the same one.
func (n Network) keys() []string {
	keys := slices.Insert(keysOf(n.called()), 2, "")
	if subnet := n.subnet(); subnet.IsValid() {
		keys[2] = subnet.String()
	}
	return keys
}

// subnet is its addresses, and has none where they cannot be read.
func (n Network) subnet() netip.Prefix {
	subnet, err := netip.ParsePrefix(strings.TrimSpace(n.Subnet))
	if err != nil {
		return netip.Prefix{}
	}
	return subnet.Masked()
}

func keysOf(name string) []string { return []string{name, strings.ToLower(name), names.Slug(name)} }

// number is a whole number that is read as people write one: 0110 is a hundred and ten.
type number int

// UnmarshalYAML reads one.
func (n *number) UnmarshalYAML(node *yaml.Node) error {
	value, err := strconv.Atoi(node.Value)
	if err != nil {
		return &yaml.TypeError{Errors: []string{
			fmt.Sprintf("line %d: cannot unmarshal %s `%s` into inventoryfile.number", node.Line, node.ShortTag(), node.Value),
		}}
	}
	*n = number(value)
	return nil
}

// Problems is all that is wrong with a file, a line for each.
type Problems []string

func (p Problems) Error() string { return strings.Join(p, "\n") }

// Read reads an inventory. What is wrong with one that cannot be read is Problems, all of it.
func Read(from io.Reader) (*File, error) {
	text, err := io.ReadAll(from)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(text)) == 0 {
		return nil, Problems{"there is nothing in it"}
	}
	// Which version it is in comes before the rest, which can mean something else in another one.
	var of header
	if err := yaml.Unmarshal(text, &of); err != nil {
		return nil, inWords(err)
	}
	switch of.Version {
	case Version:
	case 0:
		return nil, Problems{fmt.Sprintf("it does not say version: %d, which every inventory file does", Version)}
	default:
		return nil, Problems{fmt.Sprintf("it is version %d, and this Netboot reads version %d", of.Version, Version)}
	}

	var f File
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	if err := decoder.Decode(&f); err != nil {
		return nil, inWords(err)
	}
	if err := decoder.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return nil, Problems{"there is a second document in it, after a line of ---, and an inventory is one"}
	}
	if twice := slices.Concat(
		twice("network", f.Networks), twice("snippet", f.Snippets), twice("template", f.Templates),
		twice("boot entry", f.BootEntries), twice("group", f.Groups), twice("machine", f.Machines),
	); twice != nil {
		return nil, Problems(twice)
	}
	return &f, nil
}

// header is what a file says of itself.
type header struct {
	Version number `yaml:"version"`
}

// twice says which of a kind have a name that another one of them has.
func twice[T thing](kind string, all []T) (wrong []string) {
	seen := map[string]int{}
	for _, one := range all {
		name := one.called()
		if seen[name]++; seen[name] == 2 && name != "" {
			wrong = append(wrong, fmt.Sprintf("there is more than one %s called %s in it", kind, plain(name)))
		}
	}
	return wrong
}

var (
	wrongKind     = regexp.MustCompile(`(?s)^(line \d+): cannot unmarshal !!(\w+) ?(.*) into (.+)$`)
	wrongName     = regexp.MustCompile(`(?s)^(line \d+): field (.*) not found in type inventoryfile\.(\w+)$`)
	whatThatIs    = map[string]string{"seq": "a list", "map": "a set of names with values"}
	whatItHasToBe = map[string]string{
		"File": "an inventory", "header": "an inventory", "Network": "a network", "Snippet": "a snippet", "Template": "a template",
		"BootEntry": "a boot entry", "Group": "a group", "Machine": "a machine", "Interface": "an interface",
		"number": "a whole number", "bool": "true or false",
	}
	whatItCanHave = namesIn(File{}, Network{}, Snippet{}, Template{}, BootEntry{}, Group{}, Machine{}, Interface{})
)

// namesIn is the names that there can be in things of some kinds, in the order that a file has
// them in, by what each kind is called here.
func namesIn(things ...any) map[string]string {
	all := map[string]string{}
	for _, one := range things {
		kind := reflect.TypeOf(one)
		var names []string
		for field := range kind.Fields() {
			names = append(names, field.Tag.Get("yaml"))
		}
		last := len(names) - 1
		all[kind.Name()] = strings.Join(names[:last], ", ") + " and " + names[last]
	}
	return all
}

// inWords is why something could not be read, for whoever wrote it. The library says it for
// whoever wrote this.
func inWords(err error) Problems {
	typed, ok := errors.AsType[*yaml.TypeError](err)
	if !ok {
		return Problems{strings.TrimPrefix(err.Error(), "yaml: ")}
	}
	all := make(Problems, len(typed.Errors))
	for i, said := range typed.Errors {
		all[i] = said
		if m := wrongName.FindStringSubmatch(said); m != nil {
			all[i] = fmt.Sprintf("%s: %s has no %q, but %s", m[1], whatItHasToBe[m[3]], m[2], whatItCanHave[m[3]])
		} else if m := wrongKind.FindStringSubmatch(said); m != nil {
			all[i] = fmt.Sprintf("%s: this has to be %s, and is %s", m[1], kindOf(m[4]), cmp.Or(whatThatIs[m[2]], m[3]))
		}
	}
	return all
}

// kindOf is a type of this program as somebody would call it who writes a file.
func kindOf(goes string) string {
	switch {
	case strings.HasPrefix(goes, "[]"):
		return whatThatIs["seq"]
	case strings.HasPrefix(goes, "map["):
		return whatThatIs["map"]
	default:
		return cmp.Or(whatItHasToBe[strings.TrimPrefix(goes, "inventoryfile.")], "text")
	}
}
