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

package saml_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin/saml"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

// certificate is one of a kind and for a time, as metadata has it.
func certificate(t *testing.T, name string, from, until time.Time) string {
	t.Helper()
	private := check.Must[*ecdsa.PrivateKey](t)(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	about := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{Organization: []string{name}}, NotBefore: from, NotAfter: until}
	raw := check.Must[[]byte](t)(x509.CreateCertificate(rand.Reader, about, about, private.Public(), private))
	return "<ds:X509Certificate>" + base64.StdEncoding.EncodeToString(raw) + "</ds:X509Certificate>"
}

// A provider that is about to change its key names both, and signs with either.
func TestAProviderCanHaveSeveralCertificates(t *testing.T) {
	t.Parallel()
	next := samlidp.NewKey(t, time.Now().AddDate(2, 0, 0))
	old := samlidp.NewKey(t, time.Now().AddDate(0, 0, -1))
	other := certificate(t, "other", time.Now().AddDate(-1, 0, 0), time.Now().AddDate(3, 0, 0))
	provider := samlidp.Start(t, samlidp.Config{Says: func(text string) string {
		return swap(t, "</ds:X509Data>", old.Certificate()+other+"</ds:X509Data><ds:X509Data>"+next.Certificate()+"</ds:X509Data>")(text)
	}})
	provider.Know(t, this(t).Metadata())
	sends := open(t, saml.Settings{MetadataAddress: provider.URL})
	for _, change := range []func(*samlidp.Answer){
		func(*samlidp.Answer) {},
		func(a *samlidp.Answer) { a.Key, a.Shows = next, next },
		func(a *samlidp.Answer) { a.Key, a.Sent = next, without(t, "ds:KeyInfo") },
	} {
		_, err := signIn(t, provider, sends, change)
		check.OK(t, err)
	}
	_, err := signIn(t, provider, sends, func(a *samlidp.Answer) { a.Key, a.Shows = old, old })
	check.Code(t, err, apierr.CodeUnauthorized)
}

func TestMetadataCanBeWrittenInManyWays(t *testing.T) {
	t.Parallel()
	const end = "</md:IDPSSODescriptor>"
	for what, says := range map[string]func(string) string{
		"with blanks around its name":     swap(t, ` entityID="`, ` entityID=" `),
		"with blanks around an address":   swap(t, `HTTP-Redirect" Location="`, `HTTP-Redirect" Location=" `),
		"with a key for everything":       swap(t, ` use="signing"`, ""),
		"with one to encrypt to":          swap(t, end, `<md:KeyDescriptor use="encryption"><ds:KeyInfo><ds:X509Data><ds:X509Certificate>?</ds:X509Certificate></ds:X509Data></ds:KeyInfo></md:KeyDescriptor>`+end),
		"with an address more":            swap(t, end, `<md:SingleSignOnService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect" Location="https://id.example.net/more"/>`+end),
		"without a prefix":                func(text string) string { return strings.NewReplacer("xmlns:md", "xmlns", "md:", "").Replace(text) },
		"with the services that it knows": group(`<EntityDescriptor entityID="wiki"><SPSSODescriptor/></EntityDescriptor>`),
	} {
		provider := samlidp.Start(t, samlidp.Config{Says: says})
		provider.Know(t, this(t).Metadata())
		if _, err := signIn(t, provider, open(t, saml.Settings{MetadataAddress: " " + provider.URL + "\n"})); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// group is metadata in a group of a group, with something beside it.
func group(more ...string) func(string) string {
	return func(text string) string {
		return `<EntitiesDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata"><EntitiesDescriptor>` + text[strings.Index(text, "<md:EntityDescriptor"):] +
			`</EntitiesDescriptor>` + strings.Join(more, "") + `</EntitiesDescriptor>`
	}
}
