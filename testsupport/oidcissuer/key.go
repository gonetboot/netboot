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

package oidcissuer

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
	"testing"
)

// key is one to sign tokens with.
type key struct {
	algorithm string
	public    map[string]any // as the issuer hands it out
	sign      func(signed []byte) []byte
}

// Stranger signs with a key that no issuer has.
func Stranger(t testing.TB) func(signed []byte) []byte {
	t.Helper()
	return newKey(t, false).sign
}

func newKey(t testing.TB, isRSA bool) key {
	t.Helper()
	if isRSA {
		return rsaKey(t)
	}
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("make a key: %v", err)
	}
	point, err := private.PublicKey.Bytes() // a byte that says how it is written, and two numbers
	if err != nil {
		t.Fatalf("write a key: %v", err)
	}
	return key{
		algorithm: "ES256",
		public: map[string]any{
			"kid": rand.Text(), "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig",
			"x": base64.RawURLEncoding.EncodeToString(point[1:33]), "y": base64.RawURLEncoding.EncodeToString(point[33:]),
		},
		sign: func(signed []byte) []byte {
			digest := sha256.Sum256(signed)
			r, s, err := ecdsa.Sign(rand.Reader, private, digest[:])
			if err != nil {
				panic(err)
			}
			signature := make([]byte, 64)
			r.FillBytes(signature[:32])
			s.FillBytes(signature[32:])
			return signature
		},
	}
}

func rsaKey(t testing.TB) key {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("make a key: %v", err)
	}
	return key{
		algorithm: "RS256",
		public: map[string]any{
			"kid": rand.Text(), "kty": "RSA", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(private.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(private.E)).Bytes()),
		},
		sign: func(signed []byte) []byte {
			digest := sha256.Sum256(signed)
			signature, err := rsa.SignPKCS1v15(nil, private, crypto.SHA256, digest[:])
			if err != nil {
				panic(err)
			}
			return signature
		},
	}
}
