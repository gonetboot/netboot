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
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/crewjam/saml"

	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// longestAddress is what a browser can be sent to for certain, with a request added to it.
const longestAddress = 2000

// description is what a provider says of itself in its metadata.
type description struct {
	entity       string // what it is called
	signIn       string // where people are sent
	certificates []*x509.Certificate
}

// open reads metadata, without going into what it says.
func open(raw []byte) (*document, error) {
	doc, err := read(bytes.TrimPrefix(raw, []byte("\ufeff"))) // Some have a mark at the beginning.
	if err != nil {
		return nil, err
	}
	if name := doc.root.name; name.Space != inMetadata {
		return nil, fmt.Errorf("it begins with %q, and metadata with an EntityDescriptor", name.Local)
	}
	return doc, nil
}

// describe is what metadata says of the one identity provider in it.
func (d *document) describe() (*description, error) {
	providers := d.root.providers()
	switch {
	case len(providers) == 0:
		return nil, ask.Odd("nobody can sign in at what it describes. The metadata of this server is for the provider, and here goes the provider’s")
	case len(providers) > 1:
		return nil, ask.Odd("it describes %d identity providers, and only one can be used", len(providers))
	}
	p := &description{entity: strings.TrimSpace(providers[0].attribute("entityID"))}
	if p.entity == "" {
		return nil, ask.Odd("it does not say what the provider is called")
	}
	for _, role := range providers[0].all(inMetadata, "IDPSSODescriptor") {
		for _, service := range role.all(inMetadata, "SingleSignOnService") {
			if p.signIn == "" && service.attribute("Binding") == saml.HTTPRedirectBinding {
				p.signIn = strings.TrimSpace(service.attribute("Location"))
			}
		}
		for _, key := range role.all(inMetadata, "KeyDescriptor") {
			if err := p.trust(key); err != nil {
				return nil, err
			}
		}
	}
	if _, ok := ask.OnTheWeb(p.signIn); !ok || len(p.signIn) > longestAddress {
		return nil, ask.Odd("it has no address that a browser can be sent to with a request (HTTP-Redirect)")
	}
	return p, nil
}

// providers are the identity providers that metadata describes, which can be in groups.
func (e *element) providers() (found []*element) {
	switch e.name {
	case xml.Name{Space: inMetadata, Local: "EntityDescriptor"}:
		if len(e.all(inMetadata, "IDPSSODescriptor")) > 0 {
			found = append(found, e)
		}
	case xml.Name{Space: inMetadata, Local: "EntitiesDescriptor"}:
		for _, one := range e.within {
			found = append(found, one.providers()...)
		}
	}
	return found
}

// trust adds the certificates of a key, unless the key is only for encrypting something to
// the provider.
func (p *description) trust(key *element) error {
	if use := key.attribute("use"); use != "" && use != "signing" {
		return nil
	}
	for _, info := range key.all(inSignature, "KeyInfo") {
		for _, data := range info.all(inSignature, "X509Data") {
			for _, one := range data.all(inSignature, "X509Certificate") {
				raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(one.text), ""))
				if err != nil {
					return ask.Odd("a certificate in it is not to be read: %v", err)
				}
				certificate, err := x509.ParseCertificate(raw)
				if err != nil {
					return ask.Odd("a certificate in it is not to be read: %v", err)
				}
				p.certificates = append(p.certificates, certificate)
			}
		}
	}
	return nil
}

// good are the certificates that an answer from today can be signed with.
func (p *description) good() (good []*x509.Certificate, err error) {
	now := time.Now()
	why := "it has no certificate to sign with"
	for _, one := range p.certificates {
		switch {
		case now.After(one.NotAfter):
			why = "its certificate was good until " + day(one.NotAfter)
		case now.Before(one.NotBefore):
			why = "its certificate is good from " + day(one.NotBefore) + " on"
		case one.PublicKeyAlgorithm != x509.RSA:
			why = "its key is one for " + one.PublicKeyAlgorithm.String() + ", and only what is signed with RSA can be checked"
		default:
			good = append(good, one)
		}
	}
	if len(good) == 0 {
		return nil, ask.Odd("%s", why)
	}
	return good, nil
}

// day is a date the way people here write one.
func day(at time.Time) string { return at.UTC().Format("January 2, 2006") }
