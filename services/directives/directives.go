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

// Package directives is what an installation file of each format can say, and the one way
// such a file is read: what it says and on which lines, where something more goes, and what
// is wrong with it.
//
// Each format is a file in formats/, which is a list of directives: a question that its
// installer asks, such as the time zone, with the text that answers it. The order of the list
// is the order a file is kept in, so a directive goes in beside those listed next to it.
//
// A file is a Jinja template too. Its tags are blanked before it is read as the format, and
// an edit goes round them.
package directives

import (
	"bytes"
	"embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
)

//go:embed formats/*.yaml skeletons/*.j2
var shipped embed.FS

// Catalogue is every format there is.
type Catalogue struct{ Formats []*Format }

// Format is what a file in one format can say.
type Format struct {
	ID       models.Format
	Sections []*Section // in the order of a file

	// Choices are what a new file is made from. A format without any may still have a starter,
	// which is one of the library's by its name.
	Choices []Field `yaml:"-"`
	Starter string  `yaml:"-"`

	// Placed are the snippets that a directive puts in as a part of itself, whatever the format, such
	// as the one that finds the disk. Each has its place there, and is not to be offered for another.
	Placed []string `yaml:"-"`

	rules      `yaml:",inline"`
	directives []*Directive
	skeleton   string // the template of a new file
	starter    string // the text of the starter

	// tags are those that directives have round what they put in, such as {% if ntp_server %}, with
	// the names of what is in them.
	tags map[string][]string
}

// Section is a part of a file, such as the network.
type Section struct {
	ID, Label  string
	Directives []*Directive `yaml:"-"`
}

// Directive is one thing that a file can say.
type Directive struct {
	ID, Label, Description string

	// Question is what a directive and its alternative are two answers to, by their labels. Hint is
	// what is as good as said by choosing it, or by leaving it as it is.
	Question, Hint string

	Section string // the ID of the part it belongs to

	// Required is one that an installer stops without, or stops to ask about, unless the file says
	// something else that makes up for it.
	Required bool
	Unless   *regexp.Regexp

	// Repeatable is one that a file can have several of. Each time, another one is added.
	Repeatable bool

	// InsteadOf is the directive that this one is the alternative to. A file has one or the
	// other, so putting one in takes the other out.
	InsteadOf string `yaml:"instead_of"`

	Fields []Field // what somebody is asked who puts it in

	// Without anything to insert it is only known where a file has it, and is not offered to others.
	place `yaml:",inline"`
	Also  []place  // more that it says, in other places
	Ways  []way    // how else a file says it, after its own insert
	With  []string // the names of more lines that belong to it where a file has them

	tags    map[string]bool // those that it puts in
	once    sync.Once
	shapes  []*shape
	several bool // whether it says one thing several times, such as a partition
	flaw    error
}

// place is where a directive goes, and what it says there.
type place struct {
	// Path is what it goes into, from the outside in. The lines of a preseed and a kickstart
	// are in nothing.
	Path string

	// AlsoIn are other paths where its installer reads it.
	AlsoIn []string `yaml:"also_in"`

	Insert string

	// Match tells it from others with the same name, or with none. Without one it is known by
	// the name of what it puts in.
	Match *regexp.Regexp

	// Stays is whether it is still wanted when the directive is taken out.
	Stays bool

	name string
}

// rules are what there is to know about a format as a whole.
type rules struct {
	Syntax   string            // debconf, kickstart, yaml, xml or json
	Prologue string            // what an empty file begins with
	Elements map[string]string // the attributes that an element is made with
	Order    []string          // what is kept in this order, whatever is in it
	Several  []string          // commands that a file may well have more than one of
	Known    []known
	Refused  []refused

	// NoOldZones is whether newer installers know a time zone only by the name that it has now.
	NoOldZones bool `yaml:"no_old_zones"`

	Skeleton struct {
		File       string
		Fields     []Field
		Directives []string
	}
}

// known is where an installer takes some names and no others.
type known struct {
	Where, Message, Detail string
	Names                  []string
}

// refused is something that a newer installer stops at. It is put right by taking it out if it is
// needless, and by giving its directive the usual answers again if that is what resets it.
type refused struct {
	Match           *regexp.Regexp
	Message, Detail string
	Needless, Reset bool
}

// Load reads the formats. A new file of some of them begins as a file of the library.
func Load(files *library.Library) (*Catalogue, error) {
	all := &Catalogue{}
	for _, id := range models.Formats {
		if id == models.FormatOther {
			continue
		}
		source, err := shipped.ReadFile("formats/" + string(id) + ".yaml")
		if err != nil {
			return nil, err
		}
		f, err := parse(source)
		if err != nil {
			return nil, fmt.Errorf("the format %s: %w", id, err)
		}
		if f.Skeleton.File != "" {
			text, err := shipped.ReadFile("skeletons/" + f.Skeleton.File)
			if err != nil {
				return nil, err
			}
			f.skeleton = string(text)
		}
		for _, file := range files.Starters {
			if file.Format == id && f.skeleton == "" {
				f.Starter, f.starter = file.Name, file.Text
			}
		}
		all.Formats = append(all.Formats, f)
	}
	placed := all.placed()
	for _, f := range all.Formats {
		f.Placed = placed
	}
	return all, nil
}

var includes = regexp.MustCompile(`\{%[-+]?\s*include\s+"([^"]+)"`)

func (c *Catalogue) placed() []string {
	var names []string
	for _, f := range c.Formats {
		for _, d := range f.directives {
			for _, p := range d.places() {
				for _, found := range includes.FindAllStringSubmatch(p.Insert, -1) {
					names = append(names, found[1])
				}
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func parse(source []byte) (*Format, error) {
	var file struct {
		Format     `yaml:",inline"`
		Directives []*Directive
	}
	in := yaml.NewDecoder(bytes.NewReader(source))
	in.KnownFields(true)
	if err := in.Decode(&file); err != nil {
		return nil, err
	}
	f := &file.Format
	f.directives, f.Choices, f.tags = file.Directives, f.Skeleton.Fields, map[string][]string{}

	fields := [][]Field{f.Choices}
	sections := map[string]*Section{}
	for _, s := range f.Sections {
		sections[s.ID] = s
		curl(&s.Label)
	}
	for _, d := range f.directives {
		s := sections[d.Section]
		if s == nil {
			return nil, fmt.Errorf("%s is in %q, which is no section", d.ID, d.Section)
		}
		s.Directives = append(s.Directives, d)
		for i := range d.Ways {
			if w := &d.Ways[i]; w.Called != nil {
				var words []string
				for ours, theirs := range w.Called {
					words = append(words, ours, theirs)
				}
				as := strings.NewReplacer(words...)
				w.Insert = as.Replace(d.Insert)
				for _, p := range d.Also {
					w.Also = append(w.Also, as.Replace(p.Insert))
				}
			}
		}
		// One that needs something else in the file is what a file means that has it.
		own := slices.IndexFunc(append(d.Ways, way{}), func(w way) bool { return w.Needs == "" })
		d.Ways = slices.Insert(d.Ways, own, way{Insert: d.Insert})
		curl(&d.Label, &d.Description, &d.Question, &d.Hint)
		fields = append(fields, d.Fields)
		d.tags = map[string]bool{}
		for _, p := range d.places() {
			if said := f.said(p.Insert); len(said) > 0 {
				p.name = said[0]
			}
			t := f.sample(p.Insert)
			for _, b := range t.blocks {
				tag := t.tag(b)
				d.tags[tag] = true
				if slices.ContainsFunc(t.root.kids, func(n *node) bool { return n.start >= b.start && n.start < b.end }) {
					f.tags[tag] = append(f.tags[tag], t.held(b)...)
				}
			}
		}
	}
	for i := range f.Known {
		curl(&f.Known[i].Message, &f.Known[i].Detail)
	}
	for i := range f.Refused {
		curl(&f.Refused[i].Message, &f.Refused[i].Detail)
	}
	for _, some := range fields {
		for i := range some {
			curl(&some[i].Label, &some[i].Help, &some[i].Empty)
			for _, names := range []map[string]string{some[i].Names, some[i].Says} {
				for option, name := range names {
					curl(&name)
					names[option] = name
				}
			}
		}
	}
	return f, nil
}

// curl gives sentences the apostrophes that a page shows.
func curl(sentences ...*string) {
	for _, s := range sentences {
		*s = strings.ReplaceAll(strings.TrimSpace(*s), "'", "’")
	}
}

// Format is one of them.
func (c *Catalogue) Format(id models.Format) (*Format, error) {
	for _, f := range c.Formats {
		if f.ID == id {
			return f, nil
		}
	}
	return nil, apierr.NotFound("There are no directives for a file in this format.")
}

// places are everywhere that a directive says something, the main one first.
func (d *Directive) places() []*place {
	all := []*place{&d.place}
	for i := range d.Also {
		all = append(all, &d.Also[i])
	}
	return all
}

var ownTags = regexp.MustCompile(`(?s)<<.*?>>|<%.*?%>|<#.*?#>`)

// sample is what a directive can put in, whatever its fields are.
func (f *Format) sample(insert string) *text {
	insert = ownTags.ReplaceAllString(insert, "")
	if f.Syntax == "json" {
		insert = "{" + insert + "}"
	}
	return read(f.Syntax, insert)
}

// said is the names of that.
func (f *Format) said(insert string) []string {
	var names []string
	for _, n := range f.sample(insert).root.kids {
		names = append(names, n.key)
	}
	return names
}
