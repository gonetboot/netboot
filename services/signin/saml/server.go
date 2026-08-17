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
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// Where a provider finds this server, under its address.
const (
	// CallbackPath is where people come back to, with a form that is posted there.
	CallbackPath = "/api/v1/sso/saml/callback"
	// MetadataPath is where this server's metadata is, for anybody to read.
	MetadataPath = "/api/v1/sso/saml/metadata"
	// MetadataType is what that is sent as.
	MetadataType = "application/samlmetadata+xml"
)

// Server is this one, as a provider has to know it. It can be told to a provider before
// anything is known of that, since many want it first.
type Server struct {
	entity      string
	callback    *url.URL
	private     crypto.Signer
	certificate *x509.Certificate
}

// ErrNoKey is what is wrong with a server that has not been given a key.
var ErrNoKey = errors.New("this server has nothing to sign with yet")

// NewServer is for this server at the address where people reach it. The entity ID is what it
// calls itself to the provider, and the address of its metadata if there is none. What is wrong
// with the address is said under address.
func NewServer(address, entityID string, key Key) (*Server, error) {
	wrong := apierr.Fields{}
	root := *ask.Address(wrong, "address", address)
	if err := wrong.Err(); err != nil {
		return nil, err
	}
	root.RawQuery = ""
	if key == (Key{}) {
		return nil, ErrNoKey
	}
	pair, err := tls.X509KeyPair([]byte(key.Certificate), []byte(key.Private))
	if err != nil {
		return nil, fmt.Errorf("read this server's key: %w", err)
	}
	s := &Server{
		entity:      strings.TrimSpace(entityID),
		callback:    root.JoinPath(CallbackPath),
		certificate: pair.Leaf,
	}
	s.private, _ = pair.PrivateKey.(crypto.Signer) // as every key of a certificate is
	if s.entity == "" {
		s.entity = root.JoinPath(MetadataPath).String()
	}
	return s, nil
}

// EntityID is what this server calls itself to a provider.
func (s *Server) EntityID() string { return s.entity }

// Callback is where a provider sends people back to.
func (s *Server) Callback() string { return s.callback.String() }

// written is this server's metadata, but for its entity ID, its certificate and its callback. It
// names no key to encrypt to: nothing that is encrypted is read here.
const written = `<?xml version="1.0" encoding="UTF-8"?>
<EntityDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata" entityID="%s">
  <SPSSODescriptor AuthnRequestsSigned="true" WantAssertionsSigned="true" protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol">
    <KeyDescriptor use="signing">
      <KeyInfo xmlns="http://www.w3.org/2000/09/xmldsig#">
        <X509Data>
          <X509Certificate>%s</X509Certificate>
        </X509Data>
      </KeyInfo>
    </KeyDescriptor>
    <NameIDFormat>urn:oasis:names:tc:SAML:1.1:nameid-format:unspecified</NameIDFormat>
    <AssertionConsumerService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" Location="%s" index="0" isDefault="true"/>
  </SPSSODescriptor>
</EntityDescriptor>
`

// Metadata is a document that says all of that to a provider.
func (s *Server) Metadata() []byte {
	certificate := base64.StdEncoding.EncodeToString(s.certificate.Raw)
	return fmt.Appendf(nil, written, escaped(s.entity), certificate, escaped(s.Callback()))
}

func escaped(text string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(text)) // A builder never fails.
	return b.String()
}
