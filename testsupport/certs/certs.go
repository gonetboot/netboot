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

// Package certs makes certificates the way that somebody has theirs from an authority, for tests
// of what is done with one.
package certs

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/gonetboot/netboot/testsupport/check"
)

// Authority signs them.
type Authority struct {
	PEM string // its own certificate

	key  crypto.Signer
	self *x509.Certificate
}

// New is one with a name.
func New(t testing.TB, name string) *Authority {
	t.Helper()
	key := Key(t)
	about := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	raw := check.Must[[]byte](t)(x509.CreateCertificate(rand.Reader, about, about, key.Public(), key))
	return &Authority{PEM: Write("CERTIFICATE", raw), key: key, self: check.Must[*x509.Certificate](t)(x509.ParseCertificate(raw))}
}

// Key is one that a server could have.
func Key(t testing.TB) *ecdsa.PrivateKey {
	t.Helper()
	return check.Must[*ecdsa.PrivateKey](t)(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
}

// For signs a certificate for the key of a server with that name, good from an hour ago for an
// hour more, unless a test wants it to be otherwise.
func (a *Authority) For(t testing.TB, key crypto.Signer, name string, change ...func(*x509.Certificate)) string {
	t.Helper()
	about := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
	}
	for _, change := range change {
		change(about)
	}
	return Write("CERTIFICATE", check.Must[[]byte](t)(x509.CreateCertificate(rand.Reader, about, a.self, key.Public(), a.key)))
}

// Private is a key as it is in most files.
func Private(t testing.TB, key crypto.Signer) string {
	t.Helper()
	return Write("PRIVATE KEY", check.Must[[]byte](t)(x509.MarshalPKCS8PrivateKey(key)))
}

// Write is something as PEM.
func Write(kind string, raw []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: raw}))
}
