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
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// keyLasts is how long a key of this server is good for. A new one has to be brought to the
// provider, so nobody should have to think of that often.
const keyLasts = 10 * 365 * 24 * time.Hour

// Key is what this server signs its requests with, and the certificate that lets a provider
// check that. Both are PEM.
type Key struct {
	Private     string // which is to be sealed where it is kept
	Certificate string // which anybody may see
}

// NewKey makes one. The name is what the certificate says it is for, such as this server's
// host name.
func NewKey(name string) (Key, error) {
	private, err := rsa.GenerateKey(rand.Reader, 2048) // Not every provider takes another kind.
	if err != nil {
		return Key{}, fmt.Errorf("make a key: %w", err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return Key{}, fmt.Errorf("write the key: %w", err)
	}
	now := time.Now()
	serial := make([]byte, 16)
	_, _ = rand.Read(serial) // It never fails.
	about := &x509.Certificate{
		SerialNumber: new(big.Int).SetBytes(serial),
		Subject:      pkix.Name{CommonName: name},
		// An hour earlier, for a provider whose clock is behind.
		NotBefore: now.Add(-time.Hour),
		NotAfter:  now.Add(keyLasts),
		KeyUsage:  x509.KeyUsageDigitalSignature,
	}
	certificate, err := x509.CreateCertificate(rand.Reader, about, about, private.Public(), private)
	if err != nil {
		return Key{}, fmt.Errorf("make its certificate: %w", err)
	}
	return Key{
		Private:     string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})),
		Certificate: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate})),
	}, nil
}

// Certificate is what one says, for people to compare with what they see on the other side.
type Certificate struct {
	For    string // whom
	From   time.Time
	Until  time.Time
	SHA256 string // such as 7C:41:9A:E2, but all of it
	PEM    string // the certificate itself, of this server's own
}

// About is what the certificate of a key says.
func (k Key) About() (Certificate, error) {
	block, _ := pem.Decode([]byte(k.Certificate))
	if block == nil {
		return Certificate{}, errors.New("this server has no certificate")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return Certificate{}, fmt.Errorf("read this server's certificate: %w", err)
	}
	is := about(certificate)
	// It is written anew: whoever set it where the server starts may have put the key beside it.
	is.PEM = string(pem.EncodeToMemory(&pem.Block{Type: block.Type, Bytes: certificate.Raw}))
	return is, nil
}

func about(one *x509.Certificate) Certificate {
	name := one.Subject.CommonName
	if name == "" {
		name = one.Subject.String()
	}
	sum := sha256.Sum256(one.Raw)
	return Certificate{
		For:    name,
		From:   one.NotBefore,
		Until:  one.NotAfter,
		SHA256: strings.ReplaceAll(fmt.Sprintf("% X", sum), " ", ":"),
	}
}
