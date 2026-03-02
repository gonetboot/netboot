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
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/crewjam/saml"
)

// What an answer can say that is no attempt to get in as somebody else.
var (
	errDeclined  = errors.New("it did not sign them in")
	errEncrypted = errors.New("it is encrypted, and this server has no key for that")
)

// place is where in an answer an element can stand.
type place struct {
	space string
	in    []string // the elements that it can be in
	once  bool     // in each of them
}

// places are those of all that decides who somebody is. What is signed is right only where it
// belongs. So an answer with one of these anywhere else, or from another namespace, is not
// looked at any further: it may have been put together to have something else read.
var places = map[string]place{
	"Response":   {space: inProtocol},
	"Status":     {inProtocol, []string{"Response"}, true},
	"StatusCode": {inProtocol, []string{"Status", "StatusCode"}, true},

	"Assertion":               {inAssertion, []string{"Response"}, true},
	"Issuer":                  {inAssertion, []string{"Response", "Assertion"}, true},
	"Subject":                 {inAssertion, []string{"Assertion"}, true},
	"NameID":                  {inAssertion, []string{"Subject", "SubjectConfirmation", "AttributeValue"}, true},
	"SubjectConfirmation":     {inAssertion, []string{"Subject"}, false},
	"SubjectConfirmationData": {inAssertion, []string{"SubjectConfirmation"}, true},
	"Conditions":              {inAssertion, []string{"Assertion"}, true},
	"AudienceRestriction":     {inAssertion, []string{"Conditions"}, false},
	"Audience":                {inAssertion, []string{"AudienceRestriction", "ProxyRestriction"}, false},
	"AuthnStatement":          {inAssertion, []string{"Assertion"}, false},
	"AttributeStatement":      {inAssertion, []string{"Assertion"}, false},
	"Attribute":               {inAssertion, []string{"AttributeStatement"}, false},
	"AttributeValue":          {inAssertion, []string{"Attribute"}, false},

	"Signature":              {inSignature, []string{"Response", "Assertion"}, true},
	"SignedInfo":             {inSignature, []string{"Signature"}, true},
	"CanonicalizationMethod": {inSignature, []string{"SignedInfo"}, true},
	"SignatureMethod":        {inSignature, []string{"SignedInfo"}, true},
	"Reference":              {inSignature, []string{"SignedInfo"}, true},
	"Transforms":             {inSignature, []string{"Reference"}, true},
	"DigestMethod":           {inSignature, []string{"Reference"}, true},
	"DigestValue":            {inSignature, []string{"Reference"}, true},
	"SignatureValue":         {inSignature, []string{"Signature"}, true},
}

// inspect looks at an answer before anything else does. It says nothing about who signed it,
// only that whoever reads it from here on can read it in one way.
func inspect(raw []byte) error {
	doc, err := read(raw)
	if err != nil {
		return err
	}
	response := doc.root
	switch {
	case doc.notes:
		return errors.New("it has comments in it, which no signature covers")
	case response.name != (xml.Name{Space: inProtocol, Local: "Response"}):
		return fmt.Errorf("it is not a response, but begins with %q", response.name.Local)
	}
	if err := response.inPlace(); err != nil {
		return err
	}
	if err := response.succeeded(); err != nil {
		return err
	}

	assertions := response.all(inAssertion, "Assertion")
	if len(assertions) == 0 {
		return errors.New("it has no assertion")
	}
	assertion := assertions[0]
	if all, part := response.attribute("ID"), assertion.attribute("ID"); all == "" || part == "" || all == part {
		return errors.New("a signature names what it is for by its ID, and the answer and its assertion do not have one each")
	}
	for _, needed := range []string{"Issuer", "Subject", "Conditions"} {
		if len(assertion.all(inAssertion, needed)) == 0 {
			return fmt.Errorf("its assertion has no %s", needed)
		}
	}
	names := assertion.all(inAssertion, "Subject")[0].all(inAssertion, "NameID")
	if len(names) == 0 || strings.TrimSpace(names[0].text) == "" {
		return errors.New("its assertion does not say whom it is about")
	}
	return nil
}

// inPlace makes sure that everything within an element is where it can be.
func (e *element) inPlace() error {
	seen := map[string]bool{}
	for _, one := range e.within {
		name := one.name.Local
		if one.name.Space == inAssertion && strings.HasPrefix(name, "Encrypted") {
			return errEncrypted
		}
		if can, decides := places[name]; decides {
			if one.name.Space != can.space || !slices.Contains(can.in, e.name.Local) || can.once && seen[name] {
				return fmt.Errorf("%s has %s in it where there should be none", e.name.Local, name)
			}
			seen[name] = true
		}
		if err := one.inPlace(); err != nil {
			return err
		}
	}
	return nil
}

// succeeded says why the provider did not sign somebody in, if it did not. That is not signed
// by every provider, and does not have to be: nobody gets in by it.
func (e *element) succeeded() error {
	var codes []string
	message := ""
	for _, status := range e.all(inProtocol, "Status") {
		for _, one := range status.all(inProtocol, "StatusMessage") {
			message = one.text
		}
		for code := status.all(inProtocol, "StatusCode"); len(code) > 0; code = code[0].all(inProtocol, "StatusCode") {
			codes = append(codes, code[0].attribute("Value"))
		}
	}
	if len(codes) > 0 && codes[0] == saml.StatusSuccess {
		return nil
	}
	return fmt.Errorf("%w: %q %q", errDeclined, codes, message)
}
