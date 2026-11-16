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

package drivers

import (
	"cmp"
	"encoding/binary"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/gonetboot/netboot/models"
)

// inf is what a driver says of itself, in the file that Windows installs it by. Its sections are
// by their names in small letters, because Windows makes no difference.
type inf struct {
	sections map[string][]line
	words    map[string]string // for what stands between two signs of percent
}

// line is one of a section: a name if it has one, and what is said of that, between commas.
type line struct {
	key    string
	values []string
}

func (l line) value(n int) string {
	if n < len(l.values) {
		return l.values[n]
	}
	return ""
}

func readINF(raw []byte) *inf {
	f := &inf{sections: map[string][]line{}, words: map[string]string{}}
	section, before := "", ""
	for text := range strings.Lines(plain(raw)) {
		text = strings.TrimSpace(before + strings.TrimSpace(text))
		before = ""
		if strings.HasPrefix(text, "[") {
			name, _, _ := strings.Cut(text[1:], "]")
			section = strings.ToLower(strings.TrimSpace(name))
			continue
		}
		one, goesOn := apart(text)
		if goesOn {
			before = strings.TrimSuffix(text, `\`)
			continue
		}
		if one.key != "" || len(one.values) > 0 {
			f.sections[section] = append(f.sections[section], one)
		}
	}
	// Those in no language count, and after them the English ones.
	for _, name := range []string{"strings.0409", "strings"} {
		for _, one := range f.sections[name] {
			f.words[strings.ToLower(one.key)] = strings.Join(one.values, ", ")
		}
	}
	return f
}

// plain is a text of Windows, which can be UTF-16.
func plain(raw []byte) string {
	order := map[string]binary.ByteOrder{"\xff\xfe": binary.LittleEndian, "\xfe\xff": binary.BigEndian}[string(raw[:min(2, len(raw))])]
	if order == nil {
		return strings.TrimPrefix(strings.ToValidUTF8(string(raw), "?"), "\uFEFF")
	}
	units := make([]uint16, 0, len(raw)/2)
	for at := 2; at+1 < len(raw); at += 2 {
		units = append(units, order.Uint16(raw[at:]))
	}
	return string(utf16.Decode(units))
}

// apart takes a line apart. What is in quotes is as it stands there, and what follows a semicolon
// is for people. One that ends in a backslash goes on in the next.
func apart(text string) (one line, goesOn bool) {
	var word strings.Builder
	quoted, named, last := false, false, rune(0)
	for i, r := range text {
		if quoted {
			if quoted = r != '"'; quoted {
				word.WriteRune(r)
			}
			last = 0
			continue
		}
		switch r {
		case '"':
			if i > 0 && text[i-1] == '"' && word.Len() > 0 {
				word.WriteRune('"') // Two of them are one.
			}
			quoted = true
			continue
		case ';':
			return one.end(&word, named), last == '\\'
		case '=':
			if !named && len(one.values) == 0 {
				one.key, named = strings.TrimSpace(word.String()), true
				word.Reset()
				continue
			}
		case ',':
			one.values = append(one.values, strings.TrimSpace(word.String()))
			word.Reset()
			continue
		}
		if r != ' ' && r != '\t' {
			last = r
		}
		word.WriteRune(r)
	}
	return one.end(&word, named), last == '\\'
}

func (l line) end(word *strings.Builder, named bool) line {
	if rest := strings.TrimSpace(word.String()); rest != "" || len(l.values) > 0 || named {
		l.values = append(l.values, rest)
	}
	return l
}

var word = regexp.MustCompile(`%([^%]+)%`)

// said is a text with the words in it that it only has the names of.
func (f *inf) said(text string) string {
	return strings.TrimSpace(word.ReplaceAllStringFunc(text, func(name string) string {
		return f.words[strings.ToLower(strings.Trim(name, "%"))]
	}))
}

// about is what one line in the section on the driver itself says, such as its class.
func (f *inf) about(key string) line {
	for _, one := range f.sections["version"] {
		if strings.EqualFold(one.key, key) {
			return one
		}
	}
	return line{}
}

// arches are the processors that Netboot installs Windows on, by what they are called in here.
var arches = map[string]models.Arch{"amd64": models.ArchX8664, "arm64": models.ArchAArch64}

func calledHere(arch models.Arch) string {
	for name, is := range arches {
		if is == arch {
			return name
		}
	}
	return ""
}

// target is what a driver is for, such as NTamd64.10.0...16299: a processor, two numbers of
// Windows, a kind of it, what is in it, and its build.
var target = regexp.MustCompile(`(?i)^nt(amd64|arm64)(?:\.(\d*))?(?:\.(\d*))?(?:\.\w*)?(?:\.\w*)?(?:\.(\d*))?$`)

// builds are the first of each Windows from before 10, after which only the build counts.
var builds = map[string]int{"5.1": 2600, "5.2": 3790, "6.0": 6000, "6.1": 7600, "6.2": 9200, "6.3": 9600, "10.0": windows10}

// windows10 is the first build of it.
const windows10 = 10240

// targets is what it is for: the first build of Windows for each processor, and where the devices
// are.
func (f *inf) targets() (since map[models.Arch]int, devices []string) {
	since = map[models.Arch]int{}
	for _, one := range f.sections["manufacturer"] {
		for _, said := range one.values[min(1, len(one.values)):] {
			is := target.FindStringSubmatch(strings.TrimSpace(said))
			if is == nil {
				continue
			}
			from := builds[cmp.Or(is[2], "0")+"."+cmp.Or(is[3], "0")]
			if build, err := strconv.Atoi(is[4]); err == nil {
				from = build
			}
			arch := arches[strings.ToLower(is[1])]
			if first, has := since[arch]; !has || from < first {
				since[arch] = from
			}
			devices = append(devices, strings.ToLower(one.values[0]+"."+strings.TrimSpace(said)))
		}
	}
	return since, devices
}

// hardware is what Windows calls the devices that it is for.
func (f *inf) hardware() map[string]bool {
	is := map[string]bool{}
	_, sections := f.targets()
	for _, section := range sections {
		for _, one := range f.sections[section] {
			for _, id := range one.values[min(1, len(one.values)):] {
				is[strings.ToLower(id)] = true
			}
		}
	}
	return is
}

// title is what it calls itself, or else the first of the devices that it is for.
func (f *inf) title() string {
	if name := f.said(f.about("DriverPackageDisplayName").value(0)); name != "" {
		return name
	}
	_, sections := f.targets()
	for _, section := range sections {
		for _, one := range f.sections[section] {
			if name := f.said(one.key); name != "" {
				return name
			}
		}
	}
	return ""
}

// needed is a file that belongs to a driver, where that says it is, seen from its own folder. Some
// name more than they ever copy, and what only those have is no loss.
type needed struct {
	at   string
	must bool
}

// files are what it needs beside itself for a processor: what it copies, and what it is signed by,
// which can be missing.
func (f *inf) files(arch models.Arch) (all []needed, catalog string) {
	of := func(section string) []line {
		return slices.Concat(f.sections[section+"."+calledHere(arch)], f.sections[section])
	}
	folders := map[string]string{}
	for _, one := range slices.Backward(of("sourcedisksnames")) {
		folders[one.key] = one.value(3)
	}
	copied, had := f.copied(), map[string]bool{}
	for _, one := range of("sourcedisksfiles") {
		if name := strings.ToLower(one.key); name != "" && !had[name] {
			had[name] = true
			all = append(all, needed{inFolder(f.said(folders[one.value(0)]), f.said(one.value(1)), f.said(one.key)), copied[name]})
		}
	}
	for _, key := range []string{"CatalogFile.NT" + calledHere(arch), "CatalogFile.NT", "CatalogFile"} {
		if name := f.said(f.about(key).value(0)); name != "" {
			return all, inFolder(name)
		}
	}
	return all, ""
}

// copied are the files that it does copy, whatever Windows it is for. One is named by itself, or in
// a section of them, with what it is to be called first.
func (f *inf) copied() map[string]bool {
	all := map[string]bool{}
	for _, section := range f.sections {
		for _, one := range section {
			if !strings.EqualFold(one.key, "CopyFiles") {
				continue
			}
			for _, what := range one.values {
				if name, itself := strings.CutPrefix(what, "@"); itself {
					all[strings.ToLower(name)] = true
				}
				for _, file := range f.sections[strings.ToLower(what)] {
					all[strings.ToLower(cmp.Or(file.value(1), file.value(0)))] = true
				}
			}
		}
	}
	return all
}

func inFolder(parts ...string) string {
	return strings.TrimPrefix(path.Join(strings.Split(strings.ReplaceAll(strings.Join(parts, "/"), `\`, "/"), "/")...), "/")
}
