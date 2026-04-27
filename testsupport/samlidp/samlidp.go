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

// Package samlidp is a SAML identity provider for tests. It writes and signs its answers by
// hand, so that they can be wrong in every way, and so that it does not share the mistakes of
// the libraries that it is there to test.
package samlidp

import (
	"bytes"
	"cmp"
	"compress/flate"
	"encoding/base64"
	"encoding/pem"
	"encoding/xml"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Config is what a provider is like.
type Config struct {
	Encrypted bool   // whether it shows its metadata only to whoever talks TLS to it
	Query     string // that the address has which people are sent to, such as ?for=netboot
	Host      string // what it calls itself in place of 127.0.0.1

	// Says changes its metadata.
	Says func(document string) string
	// Instead answers whoever asks for its metadata in its place, if it says so.
	Instead func(w http.ResponseWriter, r *http.Request) bool
}

// Provider is one with its metadata on 127.0.0.1.
type Provider struct {
	URL string // of its metadata, which is also what it is called

	config  Config
	server  *httptest.Server
	service service // that it signs people in for

	mu    sync.Mutex
	key   *Key
	asked int
}

// service is what the provider knows of whoever sends people to it. It goes by namespaces, as
// a careful provider does.
type service struct {
	XMLName xml.Name `xml:"urn:oasis:names:tc:SAML:2.0:metadata EntityDescriptor"`
	Entity  string   `xml:"entityID,attr"`
	Role    struct {
		Key struct {
			Use  string `xml:"use,attr"`
			Info struct {
				Data struct {
					Certificate string `xml:"http://www.w3.org/2000/09/xmldsig# X509Certificate"`
				} `xml:"http://www.w3.org/2000/09/xmldsig# X509Data"`
			} `xml:"http://www.w3.org/2000/09/xmldsig# KeyInfo"`
		} `xml:"urn:oasis:names:tc:SAML:2.0:metadata KeyDescriptor"`
		Callback struct {
			Binding  string `xml:"Binding,attr"`
			Location string `xml:"Location,attr"`
		} `xml:"urn:oasis:names:tc:SAML:2.0:metadata AssertionConsumerService"`
	} `xml:"urn:oasis:names:tc:SAML:2.0:metadata SPSSODescriptor"`
}

// Start has a provider answer until the test is over.
func Start(t testing.TB, config Config) *Provider {
	t.Helper()
	p := &Provider{config: config, key: NewKey(t, time.Now().AddDate(1, 0, 0))}
	p.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.asked++
		p.mu.Unlock()
		if config.Instead == nil || !config.Instead(w, r) {
			_, _ = io.WriteString(w, p.Metadata())
		}
	}))
	p.server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	if config.Encrypted {
		p.server.StartTLS()
	} else {
		p.server.Start()
	}
	t.Cleanup(p.server.Close)
	p.server.URL = strings.Replace(p.server.URL, "127.0.0.1", cmp.Or(config.Host, "127.0.0.1"), 1)
	p.URL = p.server.URL + "/metadata"
	return p
}

// Authority is the certificate that vouches for the address of the metadata, in PEM.
func (p *Provider) Authority() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.server.Certificate().Raw}))
}

// Asked is how often somebody has asked for the metadata.
func (p *Provider) Asked() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.asked
}

// Use has the provider sign with another key from now on, and forget the one before.
func (p *Provider) Use(key *Key) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.key = key
}

func (p *Provider) signs() *Key {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.key
}

// signIn is where people are sent.
func (p *Provider) signIn() string { return p.server.URL + "/sso" + p.config.Query }

// Metadata is what the provider says of itself.
func (p *Provider) Metadata() string {
	document := `<?xml version="1.0"?>
<!-- as Shibboleth has them -->
<md:EntityDescriptor xmlns:md="` + inMetadata + `" xmlns:ds="` + inSignature + `" entityID="` + p.URL + `">
	<md:IDPSSODescriptor protocolSupportEnumeration="` + inProtocol + `">
		<md:KeyDescriptor use="signing"><ds:KeyInfo><ds:X509Data><ds:X509Certificate>
			` + p.signs().encoded() + `
		</ds:X509Certificate></ds:X509Data></ds:KeyInfo></md:KeyDescriptor>
		<md:SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" Location="` + p.server.URL + `/post"/>
		<md:SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect" Location="` + value(p.signIn()) + `"/>
	</md:IDPSSODescriptor>
</md:EntityDescriptor>
`
	if p.config.Says != nil {
		return p.config.Says(document)
	}
	return document
}

// Know has the provider sign people in for whoever this metadata is of. Otherwise it knows
// nobody.
func (p *Provider) Know(t testing.TB, metadata []byte) {
	t.Helper()
	if err := xml.Unmarshal(metadata, &p.service); err != nil {
		t.Fatalf("read the metadata of the service: %v", err)
	}
	if to := p.service.Role.Callback; to.Binding != "urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" || to.Location == "" {
		t.Fatalf("the service does not say where to post to: %+v", p.service)
	}
}

// request is what a browser brings along.
type request struct {
	XMLName     xml.Name `xml:"urn:oasis:names:tc:SAML:2.0:protocol AuthnRequest"`
	ID          string   `xml:"ID,attr"`
	Destination string   `xml:"Destination,attr"`
	Callback    string   `xml:"AssertionConsumerServiceURL,attr"`
	Binding     string   `xml:"ProtocolBinding,attr"`
	Issuer      string   `xml:"urn:oasis:names:tc:SAML:2.0:assertion Issuer"`
	Name        struct {
		Format *string `xml:"Format,attr"`
	} `xml:"urn:oasis:names:tc:SAML:2.0:protocol NameIDPolicy"`
}

// Visit is a browser that goes where it was sent, and signs in there. It says what it posts
// when it comes back. The changes are for that answer alone.
func (p *Provider) Visit(t testing.TB, address string, changes ...func(*Answer)) url.Values {
	t.Helper()
	at, err := url.Parse(address)
	if err != nil {
		t.Fatalf("go to the provider: %v", err)
	}
	answer := p.answer(p.read(t, address, at.Query()))
	for _, change := range changes {
		change(answer)
	}
	return url.Values{
		"SAMLResponse": {base64.StdEncoding.EncodeToString([]byte(answer.write()))},
		"RelayState":   {at.Query().Get("RelayState")},
	}
}

// read is the request of somebody whom the provider knows. It has to be signed, which only
// covers what was added to the address.
func (p *Provider) read(t testing.TB, address string, query url.Values) request {
	t.Helper()
	at := strings.Index(address, "SAMLRequest=")
	if at < 1 || address[:at-1] != p.signIn() {
		t.Fatalf("somebody is sent to %s, and not to %s with a request", address, p.signIn())
	}
	signed, _, _ := strings.Cut(address[at:], "&Signature=")
	if query.Get("SigAlg") != rsaSHA256 || !verified(p.service.Role.Key.Info.Data.Certificate, signed, query.Get("Signature")) {
		t.Fatalf("the request is not signed by whom the provider knows: %s", address)
	}
	packed, err := base64.StdEncoding.DecodeString(query.Get("SAMLRequest"))
	if err != nil {
		t.Fatalf("read the request: %v", err)
	}
	raw, err := io.ReadAll(flate.NewReader(bytes.NewReader(packed)))
	if err != nil {
		t.Fatalf("read the request: %v", err)
	}
	var asked request
	if err := xml.Unmarshal(raw, &asked); err != nil {
		t.Fatalf("read the request: %v", err)
	}
	if asked.Issuer != p.service.Entity || asked.Callback != p.service.Role.Callback.Location ||
		asked.Binding != p.service.Role.Callback.Binding || asked.Destination != p.signIn() {
		t.Fatalf("this is no request for this provider from whom it knows: %s", raw)
	}
	if asked.Name.Format != nil {
		t.Fatalf("a certain kind of name is asked for: %s", raw)
	}
	return asked
}
