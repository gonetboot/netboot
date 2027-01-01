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

package saml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The namespaces of what is read here.
const (
	inProtocol  = "urn:oasis:names:tc:SAML:2.0:protocol"
	inAssertion = "urn:oasis:names:tc:SAML:2.0:assertion"
	inMetadata  = "urn:oasis:names:tc:SAML:2.0:metadata"
	inSignature = "http://www.w3.org/2000/09/xmldsig#"

	inXML   = "http://www.w3.org/XML/1998/namespace"
	inXMLNS = "http://www.w3.org/2000/xmlns/"
)

// What a document can have at most, which is many times what a real one has. It comes from
// anybody, and there is work that grows with the square of some of this.
const (
	mostElements   = 10_000
	mostAttributes = 64 // of one element
	mostPrefixes   = 64 // that mean something at one place
	deepest        = 32
)

// element is a part of a document, by the namespace that it is in and not by the prefix that
// stands for that.
type element struct {
	name       xml.Name
	attributes []xml.Attr // with their prefixes, as they are written
	text       string
	within     []*element
}

// attribute is what one without a prefix says. All of those that matter here have none, and
// one that has a prefix is something else.
func (e *element) attribute(name string) string {
	for _, a := range e.attributes {
		if a.Name == (xml.Name{Local: name}) {
			return a.Value
		}
	}
	return ""
}

// all are the elements of a name directly within this one.
func (e *element) all(space, local string) (found []*element) {
	for _, one := range e.within {
		if one.name == (xml.Name{Space: space, Local: local}) {
			found = append(found, one)
		}
	}
	return found
}

// document is what was read.
type document struct {
	root *element
	// notes is whether there are comments in it, or instructions to programs. A signature does
	// not cover the first, so anybody can put one into the middle of a name.
	notes bool
}

// reader makes a tree of a document.
type reader struct {
	*xml.Decoder
	prefixes []prefix // that mean something where it is, the innermost at the end
	elements int
	notes    bool
}

type prefix struct{ name, space string }

// read is a document as a tree. The decoder lets much pass that is wrong with namespaces, and
// another reader could make something else of that. So it is refused here.
func read(raw []byte) (*document, error) {
	r := &reader{prefixes: []prefix{{"xml", inXML}, {"xmlns", inXMLNS}}}
	r.Decoder = xml.NewDecoder(bytes.NewReader(raw)) //nolint:gosec // only its tokens are read, and few of them
	top := &element{}
	if err := r.fill(top, xml.Name{}, 0); err != nil {
		return nil, err
	}
	if len(top.within) != 1 || strings.TrimSpace(top.text) != "" {
		return nil, errors.New("it is not one XML document")
	}
	return &document{root: top.within[0], notes: r.notes}, nil
}

// fill reads what is within an element, up to the end tag of that name. A document as a whole
// is within one that has none.
func (r *reader) fill(e *element, end xml.Name, depth int) error {
	var text []byte
	defer func() { e.text = string(text) }()
	for {
		token, err := r.RawToken()
		if errors.Is(err, io.EOF) && end != (xml.Name{}) {
			return io.ErrUnexpectedEOF
		} else if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		switch t := token.(type) {
		case xml.CharData:
			text = append(text, t...)
		case xml.StartElement:
			one, err := r.element(t, depth+1)
			if err != nil {
				return err
			}
			e.within = append(e.within, one)
		case xml.EndElement:
			if t.Name != end {
				return fmt.Errorf("%s ends where %s should", t.Name.Local, end.Local)
			}
			return nil
		case xml.Comment:
			r.notes = true
		case xml.ProcInst: // Only the one at the beginning is a part of XML.
			r.notes = r.notes || t.Target != "xml" || depth > 0 || len(e.within) > 0
		case xml.Directive:
			return errors.New("it brings rules of its own on how to read it")
		}
	}
}

// element reads one of which this is the beginning.
func (r *reader) element(start xml.StartElement, depth int) (*element, error) {
	r.elements++
	if r.elements > mostElements || depth > deepest || len(start.Attr) > mostAttributes {
		return nil, errors.New("there is more in it than any real one has")
	}
	outside := len(r.prefixes)
	defer func() { r.prefixes = r.prefixes[:outside] }()
	for i, a := range start.Attr {
		// With two of one name, whatever is before it, it is up to a reader which one counts.
		if slices.ContainsFunc(start.Attr[:i], func(b xml.Attr) bool { return b.Name.Local == a.Name.Local }) {
			return nil, fmt.Errorf("%s says %s twice", start.Name.Local, a.Name.Local)
		}
		if err := r.declare(a); err != nil {
			return nil, err
		}
	}
	for _, a := range start.Attr {
		if _, err := r.space(a.Name.Space); err != nil {
			return nil, err
		}
	}
	space, err := r.space(start.Name.Space)
	if err != nil {
		return nil, err
	}
	e := &element{name: xml.Name{Space: space, Local: start.Name.Local}, attributes: start.Attr}
	return e, r.fill(e, start.Name, depth)
}

// declare takes note of a prefix, if that is what the attribute is about.
func (r *reader) declare(a xml.Attr) error {
	name := a.Name.Local
	switch {
	case a.Name == (xml.Name{Local: "xmlns"}):
		name = "" // for all that has no prefix
	case a.Name.Space != "xmlns":
		return nil
	case name == "xml" && a.Value == inXML:
		return nil // which it is anyway
	case name == "xml", name == "xmlns", a.Value == "":
		return fmt.Errorf("the prefix %s cannot mean %q", name, a.Value)
	}
	if a.Value == inXML || a.Value == inXMLNS || len(r.prefixes) >= mostPrefixes {
		return fmt.Errorf("the prefix %s cannot mean %q here", name, a.Value)
	}
	r.prefixes = append(r.prefixes, prefix{name, a.Value})
	return nil
}

// space is the namespace that a prefix stands for.
func (r *reader) space(name string) (string, error) {
	for _, known := range slices.Backward(r.prefixes) {
		if known.name == name {
			return known.space, nil
		}
	}
	if name != "" {
		return "", fmt.Errorf("the prefix %s means nothing", name)
	}
	return "", nil
}
