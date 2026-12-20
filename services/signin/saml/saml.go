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

// Package saml signs people in at a SAML 2.0 identity provider. Their browser is sent there
// with a request and comes back with an answer, a signed document that says who they are. It
// counts when the provider signed it, for this server, a moment ago, to answer the request
// that this very browser was sent with.
//
// A signature covers a part of a document. What goes wrong with SAML is mostly that another
// part is read, so an answer has to be plain before anything looks at its signature: one
// assertion, in its place, and nothing that two readers could take for two things.
package saml

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/crewjam/saml"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// largestAnswer is what somebody's browser can post, as it is encoded for that.
const largestAnswer = 512 << 10

// Settings are what is known of a provider. What is wrong with them is said under
// metadata_address, metadata and certificate_authority.
type Settings struct {
	// Its metadata is at an address, where a new certificate of its is found by itself, or was
	// copied from there. The address counts if there are both.
	MetadataAddress string
	Metadata        string

	// The attributes to read instead of those that providers mostly have.
	Username, Email, FullName, Groups string

	Authority string // whoever vouches for the certificate at that address, in PEM
	Unchecked bool   // whether to take any certificate there
}

// Provider is one to send people to. Nothing is asked of it before somebody signs in.
type Provider struct {
	server *Server
	host   string // what people know it by
	from   string // where its metadata is, if it is anywhere

	client                            *http.Client
	username, email, fullName, groups string

	pasted []byte
	says   *ask.Kept[*description]
}

// New checks settings, without asking the provider.
func New(server *Server, s Settings, log *slog.Logger) (*Provider, error) {
	wrong := apierr.Fields{}
	p := &Provider{
		server: server, username: s.Username, email: s.Email, fullName: s.FullName, groups: s.Groups,
		client: ask.Client(ask.Trust(wrong, s.Authority, s.Unchecked)),
		from:   strings.TrimSpace(s.MetadataAddress),
		pasted: []byte(s.Metadata),
	}
	switch {
	case p.from != "":
		p.host = ask.Address(wrong, "metadata_address", p.from).Host
	case strings.TrimSpace(s.Metadata) == "":
		wrong.Add("metadata_address", "The provider’s metadata is needed, or the address where it is.")
	default:
		says, err := p.discover(context.Background())
		if err != nil {
			wrong.Add("metadata", "This is not the metadata of an identity provider: %s.", ask.Why(err))
			break
		}
		address, _ := url.Parse(says.signIn) // It was one when it was read.
		p.host = address.Host
	}
	p.says = ask.Keep(log.With("provider", p.host), p.discover)
	return p, wrong.Err()
}

// discover is what the provider says of itself.
func (p *Provider) discover(ctx context.Context) (*description, error) {
	raw, err := p.metadata(ctx)
	if err != nil {
		return nil, err
	}
	doc, err := open(raw)
	if err != nil {
		return nil, err
	}
	return doc.describe()
}

func (p *Provider) metadata(ctx context.Context) ([]byte, error) {
	if p.from == "" {
		return p.pasted, nil
	}
	return ask.Get(ctx, p.client, p.from)
}

// Pending is a sign-in that was begun. An answer to it is as good the second time, so it is to
// be kept on this server by its State, and to be gone from there when that comes back.
//
// It belongs to the browser that began it, which has to be known by something else than its
// State. The browser comes back with a form that is posted from the provider's page, and with
// that it sends no cookie that is SameSite=Lax or Strict.
type Pending struct {
	State   string
	Request string
	Begun   time.Time
}

// Begin is where to send somebody, and what to keep until they are back.
func (p *Provider) Begin(ctx context.Context) (address string, pending Pending, err error) {
	library, err := p.current(ctx)
	if err != nil {
		return "", Pending{}, p.unavailable(err)
	}
	there := library.GetSSOBindingLocation(saml.HTTPRedirectBinding)
	request, err := library.MakeAuthenticationRequest(there, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return "", Pending{}, fmt.Errorf("make a request: %w", err)
	}
	pending = Pending{State: rand.Text(), Request: request.ID, Begun: time.Now()}
	to, err := request.Redirect(pending.State, library)
	if err != nil {
		return "", Pending{}, fmt.Errorf("sign a request: %w", err)
	}
	return to.String(), pending, nil
}

// Finish is who came back, with the form that their browser posted. An answer is for one request,
// so whoever calls this gives up what was pending first, and nobody gets in twice with the same.
func (p *Provider) Finish(ctx context.Context, pending Pending, form url.Values) (signin.Person, error) {
	if !same(form.Get("RelayState"), pending.State) || time.Since(pending.Begun) > signin.Lasts {
		return signin.Person{}, signin.NotOpen()
	}
	answer, err := decode(form.Get("SAMLResponse"))
	if err != nil {
		return signin.Person{}, signin.Unproven(p.host, err)
	}
	switch err := inspect(answer); {
	case errors.Is(err, errDeclined):
		return signin.Person{}, signin.Declined(p.host, err)
	case errors.Is(err, errEncrypted):
		return signin.Person{}, apierr.Unavailable("%s encrypts what it says about you, and this server does not read that. "+
			"It has to be turned off there.", p.host).Because(err)
	case err != nil:
		return signin.Person{}, signin.Unproven(p.host, err)
	}

	library, err := p.current(ctx)
	if err != nil {
		return signin.Person{}, p.unavailable(err)
	}
	assertion, err := verify(library, answer, pending.Request)
	if errors.Is(err, saml.ErrInvalidSignature) {
		// The provider may have a new certificate since it was asked.
		if library, err = p.renewed(ctx); err != nil {
			return signin.Person{}, p.unavailable(err)
		}
		assertion, err = verify(library, answer, pending.Request)
	}
	if err != nil {
		return signin.Person{}, signin.Unproven(p.host, err)
	}
	person, err := p.person(assertion)
	if err != nil {
		return signin.Person{}, err
	}
	person.Provider = library.IDPMetadata.EntityID
	return person, nil
}

// same compares what somebody could try to guess. Nothing at all is never the same.
func same(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func decode(answer string) ([]byte, error) {
	if len(answer) > largestAnswer {
		return nil, errors.New("it is longer than any real answer")
	}
	return base64.StdEncoding.DecodeString(answer)
}

// current is the library with what is known of the provider. That is asked for again when the
// certificates in it have run out, since by then the provider has another.
func (p *Provider) current(ctx context.Context) (*saml.ServiceProvider, error) {
	says, err := p.says.Get(ctx)
	if err != nil {
		return nil, err
	}
	if library, out := p.library(says); out == nil {
		return library, nil
	}
	return p.renewed(ctx)
}

func (p *Provider) renewed(ctx context.Context) (*saml.ServiceProvider, error) {
	says, err := p.says.Renewed(ctx)
	if err != nil {
		return nil, err
	}
	return p.library(says)
}

func (p *Provider) unavailable(err error) error {
	return signin.Unavailable(p.host, fmt.Errorf("read its metadata: %w", err))
}

// library is what makes requests and checks what a signature covers. It is told no more of the
// provider than it needs, in a document of our own.
func (p *Provider) library(says *description) (*saml.ServiceProvider, error) {
	good, err := says.good()
	if err != nil {
		return nil, err
	}
	var certificates []saml.X509Certificate
	for _, one := range good {
		certificates = append(certificates, saml.X509Certificate{Data: base64.StdEncoding.EncodeToString(one.Raw)})
	}
	key := saml.KeyDescriptor{KeyInfo: saml.KeyInfo{X509Data: saml.X509Data{X509Certificates: certificates}}}
	return &saml.ServiceProvider{
		EntityID:    p.server.entity,
		AcsURL:      *p.server.callback,
		Key:         p.server.private,
		Certificate: p.server.certificate,
		IDPMetadata: &saml.EntityDescriptor{
			EntityID: says.entity,
			IDPSSODescriptors: []saml.IDPSSODescriptor{{
				KeyDescriptors:       []saml.KeyDescriptor{key},
				SingleSignOnServices: []saml.Endpoint{{Binding: saml.HTTPRedirectBinding, Location: says.signIn}},
			}},
		},
		SignatureMethod: "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256",
		// Asked for a certain kind of name, some providers refuse what they are not set up for.
		AuthnNameIDFormat:       saml.UnspecifiedNameIDFormat,
		RejectSHA1Signatures:    true, // Two documents can be made that share one.
		RejectUnknownConditions: true,
		ReplayCache:             once{},
	}, nil
}

// once tells the library that no answer has been here before. It need not remember any: see Finish.
type once struct{}

func (once) Consume(string, time.Time) error { return nil }

// verify is the assertion of an answer that is signed by the provider, in time, for this
// server, and for that request. An answer that makes the library stop is no answer either.
func verify(library *saml.ServiceProvider, answer []byte, request string) (assertion *saml.Assertion, err error) {
	defer func() {
		if trouble := recover(); trouble != nil {
			assertion, err = nil, fmt.Errorf("it could not be read: %v", trouble)
		}
	}()
	assertion, err = library.ParseXMLResponse(answer, []string{request}, library.AcsURL)
	if refused, _ := errors.AsType[*saml.InvalidResponseError](err); refused != nil {
		return nil, refused.PrivateErr // The other one does not say why.
	}
	return assertion, err
}
