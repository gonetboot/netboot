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

package samlidp

import (
	"crypto/rand"
	"strings"
	"time"
)

// The namespaces of what is written here.
const (
	inProtocol  = "urn:oasis:names:tc:SAML:2.0:protocol"
	inAssertion = "urn:oasis:names:tc:SAML:2.0:assertion"
	inMetadata  = "urn:oasis:names:tc:SAML:2.0:metadata"
	inSignature = "http://www.w3.org/2000/09/xmldsig#"
)

// Answer is what a provider says when somebody has signed in. All of it can be changed.
type Answer struct {
	Provider string    // who says it
	Service  string    // for whom it is
	Callback string    // where it is taken
	Request  string    // what it answers
	Issued   time.Time // the other times are around this one
	Status   string

	NameID     string // whom it is about
	Format     string // what kind of name that is
	Attributes []Attribute

	// SignsResponse and SignsAssertion are what the signatures are on.
	SignsResponse, SignsAssertion bool

	Key   *Key // that it signs with
	Shows *Key // whose certificate is in the signature
	SHA1  bool

	// Assertion, Response and Info change what is written, before it is signed.
	Assertion, Response, Info func(text string) string
	// Sent changes the whole of it after that, as anybody could on its way.
	Sent func(document string) string
}

// Attribute is something that is said of a person.
type Attribute struct {
	Name, Friendly string
	Values         []string
}

// answer is what Farah gets who signs in to do as was asked. Only the assertion is signed,
// which leaves the most to whoever wants to change something.
func (p *Provider) answer(asked request) *Answer {
	key := p.signs()
	return &Answer{
		Provider: p.URL, Service: asked.Issuer, Callback: asked.Callback, Request: asked.ID, Issued: time.Now(),
		Status: "urn:oasis:names:tc:SAML:2.0:status:Success",
		NameID: "248289761001", Format: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",
		Attributes: []Attribute{
			{Name: "urn:oid:0.9.2342.19200300.100.1.1", Friendly: "uid", Values: []string{"farah"}},
			{Name: "displayName", Values: []string{"Farah Nasser"}},
			{Name: "mail", Values: []string{"farah@example.net"}},
			{Name: "groups", Values: []string{"netboot-operators", "staff"}},
		},
		SignsAssertion: true, Key: key, Shows: key,
	}
}

// write is the answer as a document. What it writes is canonical as it is: attributes in
// their order, no short end tags, and each namespace where it is first used. So a signature is
// over the very text.
func (a *Answer) write() string {
	assertion := changed(a.Assertion, a.assertion())
	if a.SignsAssertion {
		assertion = a.sign(assertion, idOf(assertion))
	}
	id := "r" + rand.Text()
	response := changed(a.Response, `<samlp:Response xmlns:samlp="`+inProtocol+`" Destination="`+value(a.Callback)+`" ID="`+id+
		`" InResponseTo="`+value(a.Request)+`" IssueInstant="`+a.at(0)+`" Version="2.0">`+
		`<saml:Issuer xmlns:saml="`+inAssertion+`">`+text(a.Provider)+`</saml:Issuer>`+
		`<samlp:Status><samlp:StatusCode Value="`+value(a.Status)+`"></samlp:StatusCode></samlp:Status>`+assertion+`</samlp:Response>`)
	if a.SignsResponse {
		response = a.sign(response, idOf(response))
	}
	return changed(a.Sent, response)
}

// changed is what was written with a change made to it, if there is one.
func changed(change func(string) string, written string) string {
	if change == nil {
		return written
	}
	return change(written)
}

func (a *Answer) assertion() string {
	var said strings.Builder
	for _, one := range a.Attributes {
		said.WriteString(`<saml:Attribute`)
		if one.Friendly != "" {
			said.WriteString(` FriendlyName="` + value(one.Friendly) + `"`)
		}
		said.WriteString(` Name="` + value(one.Name) + `">`)
		for _, each := range one.Values {
			said.WriteString(`<saml:AttributeValue>` + text(each) + `</saml:AttributeValue>`)
		}
		said.WriteString(`</saml:Attribute>`)
	}
	return `<saml:Assertion xmlns:saml="` + inAssertion + `" ID="a` + rand.Text() + `" IssueInstant="` + a.at(0) + `" Version="2.0">` +
		`<saml:Issuer>` + text(a.Provider) + `</saml:Issuer>` +
		`<saml:Subject><saml:NameID Format="` + value(a.Format) + `">` + text(a.NameID) + `</saml:NameID>` +
		`<saml:SubjectConfirmation Method="urn:oasis:names:tc:SAML:2.0:cm:bearer">` +
		`<saml:SubjectConfirmationData InResponseTo="` + value(a.Request) + `" NotOnOrAfter="` + a.at(5*time.Minute) +
		`" Recipient="` + value(a.Callback) + `"></saml:SubjectConfirmationData></saml:SubjectConfirmation></saml:Subject>` +
		`<saml:Conditions NotBefore="` + a.at(-time.Minute) + `" NotOnOrAfter="` + a.at(5*time.Minute) + `">` +
		`<saml:AudienceRestriction><saml:Audience>` + text(a.Service) + `</saml:Audience></saml:AudienceRestriction></saml:Conditions>` +
		`<saml:AuthnStatement AuthnInstant="` + a.at(0) + `"><saml:AuthnContext><saml:AuthnContextClassRef>` +
		`urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport</saml:AuthnContextClassRef></saml:AuthnContext></saml:AuthnStatement>` +
		`<saml:AttributeStatement>` + said.String() + `</saml:AttributeStatement></saml:Assertion>`
}

func (a *Answer) at(later time.Duration) string {
	return a.Issued.Add(later).UTC().Format("2006-01-02T15:04:05.000Z")
}

// text and value are what is between two tags, and in an attribute, as canonical XML has it.
func text(plain string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#xD;").Replace(plain)
}

func value(plain string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", `"`, "&quot;", "\t", "&#x9;", "\n", "&#xA;", "\r", "&#xD;").Replace(plain)
}

func idOf(element string) string {
	_, id, _ := strings.Cut(element, ` ID="`)
	id, _, _ = strings.Cut(id, `"`)
	return id
}
