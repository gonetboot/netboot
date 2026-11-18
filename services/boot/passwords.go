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

package boot

import (
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"slices"
	"strings"
	"unicode/utf16"
)

// swap is something else in the place of a stretch of a text.
type swap struct {
	from, to int
	by       string
}

// element is one of an answer file that Windows reads.
type element struct {
	from, to int    // what is in it
	text     string // as it is meant, without what is in other elements
	in       map[string]element
	name     string
}

// passwords is what hides those in an answer file that Windows reads. It takes no hash of one, as the
// others do. It wants the password, as it is or the way that its own tools hide one: with the name of
// its element behind it, in UTF-16 and Base64. Anybody can turn that back, so whoever gets hold of
// the file has the password. But nobody reads it in passing, on a page here or in a copy of the file.
//
// The password to join a domain with has no such way, and stays as it is.
func passwords(file string) []swap {
	var all []swap
	open := []element{{in: map[string]element{}}}
	read := xml.NewDecoder(strings.NewReader(file))
	for {
		at := int(read.InputOffset())
		token, err := read.Token()
		if err != nil { // the end, or something that Windows cannot read either
			slices.SortFunc(all, func(a, b swap) int { return cmp.Compare(a.from, b.from) })
			return all
		}
		last := &open[len(open)-1]
		switch token := token.(type) {
		case xml.StartElement:
			open = append(open, element{name: token.Name.Local, from: int(read.InputOffset()), in: map[string]element{}})
		case xml.CharData:
			last.text += string(token)
		case xml.EndElement:
			last.to = at
			value, plain := last.in["Value"], last.in["PlainText"]
			if value.text != "" && strings.EqualFold(strings.TrimSpace(plain.text), "true") {
				all = append(all, swap{value.from, value.to, hidden(value.text, last.name)}, swap{plain.from, plain.to, "false"})
			}
			open = open[:len(open)-1]
			open[len(open)-1].in[last.name] = *last
		}
	}
}

// hidden is a password as Windows hides it in an element of this name.
func hidden(password, name string) string {
	var raw []byte
	for _, unit := range utf16.Encode([]rune(password + name)) {
		raw = binary.LittleEndian.AppendUint16(raw, unit)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// swapped is a text with all of them in it, which are in order.
func swapped(text string, all []swap) string {
	var out strings.Builder
	done := 0
	for _, s := range all {
		out.WriteString(text[done:s.from])
		out.WriteString(s.by)
		done = s.to
	}
	return out.String() + text[done:]
}

// stretch is where one of the text is after that. One that begins or ends in the middle of a swap has
// all of that in it.
func stretch(from, to int, all []swap) (int, int) {
	first, last := from, to
	for _, s := range all {
		more := len(s.by) - (s.to - s.from)
		switch {
		case s.to <= from:
			first += more
		case s.from < from:
			first += s.from - from
		}
		switch {
		case s.to <= to:
			last += more
		case s.from < to:
			last += more + s.to - to
		}
	}
	return first, last
}
