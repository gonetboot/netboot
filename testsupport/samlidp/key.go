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
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // it is there to be refused
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"hash"
	"math/big"
	"strings"
	"testing"
	"time"
)

// The names of what a signature is made with.
const (
	rsaSHA256 = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"
	rsaSHA1   = "http://www.w3.org/2000/09/xmldsig#rsa-sha1"
	onlySHA1  = "http://www.w3.org/2000/09/xmldsig#sha1"
	onlySHA2  = "http://www.w3.org/2001/04/xmlenc#sha256"
)

// Key is what a provider signs with, and its certificate.
type Key struct {
	private     *rsa.PrivateKey
	certificate []byte
}

// NewKey makes one that is good until then.
func NewKey(t testing.TB, until time.Time) *Key {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("make a key: %v", err)
	}
	about := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "id.example.net"},
		NotBefore:    until.AddDate(-2, 0, 0),
		NotAfter:     until,
	}
	certificate, err := x509.CreateCertificate(rand.Reader, about, about, private.Public(), private)
	if err != nil {
		t.Fatalf("make a certificate: %v", err)
	}
	return &Key{private: private, certificate: certificate}
}

func (k *Key) encoded() string { return base64.StdEncoding.EncodeToString(k.certificate) }

// Certificate is the one of a key, as metadata has it.
func (k *Key) Certificate() string {
	return "<ds:X509Certificate>" + k.encoded() + "</ds:X509Certificate>"
}

// verified reports whether something was signed with the key of a certificate.
func verified(certificate, signed, signature string) bool {
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(certificate))
	known, err := x509.ParseCertificate(raw)
	if err != nil {
		return false
	}
	sum, err := base64.StdEncoding.DecodeString(signature)
	return err == nil && known.CheckSignature(x509.SHA256WithRSA, []byte(signed), sum) == nil
}

// sign puts a signature into an element that is canonical as it is written. It goes behind
// who the element is from, which is the first thing in there.
func (a *Answer) sign(element, id string) string {
	method, digest := rsaSHA256, onlySHA2
	kind, sum := crypto.SHA256, sha256.New
	if a.SHA1 {
		method, digest = rsaSHA1, onlySHA1
		kind, sum = crypto.SHA1, sha1.New
	}
	info := `<ds:CanonicalizationMethod Algorithm="http://www.w3.org/2001/10/xml-exc-c14n#"></ds:CanonicalizationMethod>` +
		`<ds:SignatureMethod Algorithm="` + method + `"></ds:SignatureMethod>` +
		`<ds:Reference URI="#` + id + `"><ds:Transforms>` +
		`<ds:Transform Algorithm="http://www.w3.org/2000/09/xmldsig#enveloped-signature"></ds:Transform>` +
		`<ds:Transform Algorithm="http://www.w3.org/2001/10/xml-exc-c14n#"></ds:Transform></ds:Transforms>` +
		`<ds:DigestMethod Algorithm="` + digest + `"></ds:DigestMethod>` +
		`<ds:DigestValue>` + base64.StdEncoding.EncodeToString(digestOf(sum(), element)) + `</ds:DigestValue></ds:Reference></ds:SignedInfo>`
	if a.Info != nil {
		info = a.Info(info)
	}
	// On its own it needs its namespace, which it otherwise has from the signature it is in.
	signed := digestOf(sum(), `<ds:SignedInfo xmlns:ds="`+inSignature+`">`+info)
	value, err := rsa.SignPKCS1v15(nil, a.Key.private, kind, signed)
	if err != nil {
		panic(err)
	}
	signature := `<ds:Signature xmlns:ds="` + inSignature + `"><ds:SignedInfo>` + info +
		`<ds:SignatureValue>` + base64.StdEncoding.EncodeToString(value) + `</ds:SignatureValue>` +
		`<ds:KeyInfo><ds:X509Data>` + a.Shows.Certificate() + `</ds:X509Data></ds:KeyInfo></ds:Signature>`
	at := strings.Index(element, ">") + 1
	if strings.HasPrefix(element[at:], "<saml:Issuer") {
		at = strings.Index(element, "</saml:Issuer>") + len("</saml:Issuer>")
	}
	return element[:at] + signature + element[at:]
}

func digestOf(sum hash.Hash, text string) []byte {
	sum.Write([]byte(text))
	return sum.Sum(nil)
}
