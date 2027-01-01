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

// Package certificate is what this server shows over HTTPS to say that it is itself: one that
// somebody has brought, or one that it has made.
package certificate

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gonetboot/netboot/apierr"
)

// lasts is how long one is good for that this server makes. Browsers of Apple take none that is
// good for longer.
const lasts = 825 * 24 * time.Hour

// Pair is a certificate, with those of its chain after it, and the key that belongs to it. Both
// are PEM.
type Pair struct{ Certificate, Key string }

// hostName is a name that a certificate can have in it.
var hostName = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_.-]*[A-Za-z0-9_])?$`)

// Make makes one for some names and addresses, which nobody but itself vouches for. A browser
// asks whether to trust it, once. What can be no name is left out.
func Make(names []string) (Pair, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Pair{}, fmt.Errorf("make a key: %w", err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return Pair{}, fmt.Errorf("write the key: %w", err)
	}
	serial := make([]byte, 16)
	_, _ = rand.Read(serial) // It never fails.
	about := &x509.Certificate{
		SerialNumber: new(big.Int).SetBytes(serial),
		// An hour earlier, for a browser whose clock is behind.
		NotBefore:   time.Now().Add(-time.Hour),
		NotAfter:    time.Now().Add(lasts - time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		// It is no authority, or a browser would not have it from a server.
		BasicConstraintsValid: true,
	}
	for _, name := range names {
		if at, err := netip.ParseAddr(name); err == nil {
			ip := net.IP(at.WithZone("").AsSlice())
			if !slices.ContainsFunc(about.IPAddresses, ip.Equal) {
				about.IPAddresses = append(about.IPAddresses, ip)
			}
		} else if name = strings.ToLower(name); hostName.MatchString(name) && !slices.Contains(about.DNSNames, name) {
			about.DNSNames = append(about.DNSNames, name)
		}
	}
	// Two with one name would be taken for each other, where somebody trusts the first.
	about.Subject = pkix.Name{CommonName: "Netboot", SerialNumber: fmt.Sprintf("%x", serial[:4])}
	certificate, err := x509.CreateCertificate(rand.Reader, about, about, key.Public(), key)
	if err != nil {
		return Pair{}, fmt.Errorf("make its certificate: %w", err)
	}
	return Pair{Certificate: write("CERTIFICATE", certificate), Key: write("PRIVATE KEY", raw)}, nil
}

func write(kind string, raw []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: raw}))
}

// The fields of a page that something can be wrong with.
const (
	CertificateField = "https_certificate"
	KeyField         = "https_private_key"
)

// Sort makes a pair of what somebody has brought: the certificate that belongs to the key comes
// first, and the others after it. A file can have all of them in it, in any order, so it does
// not matter which of the two something is in. What cannot be used is told by its field.
func Sort(certificate, key string) (Pair, error) {
	wrong := apierr.Fields{}
	var chain []*x509.Certificate
	var private crypto.Signer
	for _, block := range blocks(certificate + "\n" + key) {
		switch {
		case block.Type == "CERTIFICATE":
			one, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				wrong.Add(CertificateField, "This has a certificate in it that cannot be read. Copy it once more, from the first line of dashes to the last.")
				return Pair{}, wrong.Err()
			}
			chain = append(chain, one)
		case block.Type == "ENCRYPTED PRIVATE KEY", block.Headers["DEK-Info"] != "":
			wrong.Add(KeyField, "This key has a password, which Netboot cannot ask for whenever it starts. Paste the key without one.")
			return Pair{}, wrong.Err()
		case strings.HasSuffix(block.Type, "PRIVATE KEY") && private == nil:
			if private = signer(block.Bytes); private == nil {
				wrong.Add(KeyField, "This key cannot be read. Copy it once more, from the first line of dashes to the last.")
				return Pair{}, wrong.Err()
			}
		}
	}
	if len(chain) == 0 {
		wrong.Add(CertificateField, "There is no certificate in this. One begins with -----BEGIN CERTIFICATE-----.")
	}
	if private == nil {
		wrong.Add(KeyField, "There is no private key in this. One begins with -----BEGIN PRIVATE KEY-----, or much like it.")
	}
	if len(wrong) > 0 {
		return Pair{}, wrong.Err()
	}
	at := slices.IndexFunc(chain, func(one *x509.Certificate) bool {
		public, ok := one.PublicKey.(interface {
			Equal(other crypto.PublicKey) bool
		})
		return ok && public.Equal(private.Public())
	})
	if at < 0 {
		wrong.Add(KeyField, "This key does not belong to that certificate.")
		return Pair{}, wrong.Err()
	}
	own, now := chain[at], time.Now()
	switch {
	case now.After(own.NotAfter):
		wrong.Add(CertificateField, "This certificate was good until %s.", day(own.NotAfter))
		return Pair{}, wrong.Err()
	case now.Before(own.NotBefore):
		wrong.Add(CertificateField, "This certificate is not good before %s.", day(own.NotBefore))
		return Pair{}, wrong.Err()
	}
	raw, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return Pair{}, fmt.Errorf("write the key: %w", err)
	}
	sorted := Pair{Certificate: write("CERTIFICATE", own.Raw), Key: write("PRIVATE KEY", raw)}
	for i, one := range chain {
		if i != at && !one.Equal(own) {
			sorted.Certificate += write("CERTIFICATE", one.Raw)
		}
	}
	return sorted, nil
}

func day(at time.Time) string { return at.UTC().Format("January 2, 2006") }

func blocks(text string) (all []*pem.Block) {
	for block, rest := pem.Decode([]byte(text)); block != nil; block, rest = pem.Decode(rest) {
		all = append(all, block)
	}
	return all
}

// signer is a private key in any of the ways that there are to write one, and nil if it is none.
func signer(raw []byte) crypto.Signer {
	for _, read := range []func([]byte) (any, error){
		x509.ParsePKCS8PrivateKey,
		func(raw []byte) (any, error) { return x509.ParsePKCS1PrivateKey(raw) },
		func(raw []byte) (any, error) { return x509.ParseECPrivateKey(raw) },
	} {
		if key, err := read(raw); err == nil {
			is, _ := key.(crypto.Signer)
			return is
		}
	}
	return nil
}

// About is what one says, for people.
type About struct {
	Names  []string // and addresses, that it is for
	Issuer string   // who vouches for it, and nothing for one that only does so itself
	From   time.Time
	Until  time.Time
	SHA256 string // such as 7C:41:9A:E2, but all of it
}

// Read is what the first of some certificates says.
func Read(certificate string) (About, error) {
	all := blocks(certificate)
	if len(all) == 0 {
		return About{}, errors.New("there is no certificate")
	}
	one, err := x509.ParseCertificate(all[0].Bytes)
	if err != nil {
		return About{}, fmt.Errorf("read the certificate: %w", err)
	}
	sum := sha256.Sum256(one.Raw)
	is := About{
		Names: slices.Clone(one.DNSNames), From: one.NotBefore, Until: one.NotAfter,
		SHA256: strings.ReplaceAll(fmt.Sprintf("% X", sum), " ", ":"),
	}
	for _, ip := range one.IPAddresses {
		is.Names = append(is.Names, ip.String())
	}
	if !bytes.Equal(one.RawIssuer, one.RawSubject) {
		is.Issuer = one.Issuer.CommonName
		if is.Issuer == "" {
			is.Issuer = one.Issuer.String()
		}
	}
	return is, nil
}
