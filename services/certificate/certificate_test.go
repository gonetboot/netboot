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

package certificate_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/certificate"
	"github.com/gonetboot/netboot/testsupport/certs"
	"github.com/gonetboot/netboot/testsupport/check"
)

func parsed(t *testing.T, text string) (all []*x509.Certificate) {
	t.Helper()
	for block, rest := pem.Decode([]byte(text)); block != nil; block, rest = pem.Decode(rest) {
		all = append(all, check.Must[*x509.Certificate](t)(x509.ParseCertificate(block.Bytes)))
	}
	return all
}

func TestOneThatIsMadeIsForAllThatThisServerIsCalled(t *testing.T) {
	t.Parallel()
	made := check.Must[certificate.Pair](t)(certificate.Make([]string{"Netboot.example.net", "10.20.0.5", "netboot.example.net", "10.20.0.5", "fd00::5", "no name", ""}))
	_, err := tls.X509KeyPair([]byte(made.Certificate), []byte(made.Key))
	check.OK(t, err)

	is := parsed(t, made.Certificate)[0]
	trusted := x509.NewCertPool()
	trusted.AddCert(is)
	for _, name := range []string{"netboot.example.net", "10.20.0.5", "fd00::5"} {
		_, err := is.Verify(x509.VerifyOptions{DNSName: name, Roots: trusted})
		check.OK(t, err)
	}
	about := check.Must[certificate.About](t)(certificate.Read(made.Certificate))
	check.Equal(t, "what it is for", about.Names, []string{"netboot.example.net", "10.20.0.5", "fd00::5"})
	check.Equal(t, "who else vouches for it", about.Issuer, "")
	check.True(t, "a browser of Apple takes it", about.Until.Sub(about.From) <= 825*24*time.Hour)
	check.True(t, "it is good for two years", time.Until(about.Until) > 2*365*24*time.Hour)

	other := check.Must[certificate.Pair](t)(certificate.Make([]string{"netboot.example.net"}))
	check.True(t, "no two of them can be taken for each other", parsed(t, other.Certificate)[0].Subject.String() != is.Subject.String())
}

func TestWhatIsBroughtIsPutInOrder(t *testing.T) {
	t.Parallel()
	root, middle, key := certs.New(t, "Root"), certs.New(t, "Example Issuing CA"), certs.Key(t)
	own, private := middle.For(t, key, "netboot.example.net"), certs.Private(t, key)
	for name, brought := range map[string][2]string{
		"as it is meant to be":      {own + middle.PEM, private},
		"the other way around":      {middle.PEM + own, private},
		"with one of them twice":    {own + middle.PEM + own, private},
		"all in one":                {private + own + middle.PEM, ""},
		"each where the other goes": {private, own + middle.PEM},
		"with words around it":      {"Bag Attributes\n    friendlyName: netboot\r\n" + own + "\n\nissuer=...\n" + middle.PEM, "\r\n" + private},
		"with a key that OpenSSL wrote": {own + middle.PEM, certs.Write("EC PARAMETERS", []byte{6, 8, 42, 134, 72, 206, 61, 3, 1, 7}) +
			certs.Write("EC PRIVATE KEY", check.Must[[]byte](t)(x509.MarshalECPrivateKey(key)))},
	} {
		got, err := certificate.Sort(brought[0], brought[1])
		check.OK(t, err)
		check.Equal(t, name, got, certificate.Pair{Certificate: own + middle.PEM, Key: private})
	}
	about := check.Must[certificate.About](t)(certificate.Read(own + root.PEM))
	check.Equal(t, "who vouches for it", about.Issuer, "Example Issuing CA")
	check.Equal(t, "how much of it can be compared", len(strings.Split(about.SHA256, ":")), 32)

	old := check.Must[*rsa.PrivateKey](t)(rsa.GenerateKey(rand.Reader, 2048))
	got, err := certificate.Sort(root.For(t, old, "old.example.net"), certs.Write("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(old)))
	check.OK(t, err)
	check.Equal(t, "a key of another kind", got.Key, certs.Private(t, old))
}

func TestWhatCannotBeUsedIsToldWhereItIs(t *testing.T) {
	t.Parallel()
	const inCertificate, inKey = certificate.CertificateField, certificate.KeyField
	authority, key := certs.New(t, "Root"), certs.Key(t)
	own, private := authority.For(t, key, "netboot.example.net"), certs.Private(t, key)
	day := func(at time.Time) func(*x509.Certificate) {
		return func(one *x509.Certificate) { one.NotBefore, one.NotAfter = at, at.Add(24*time.Hour) }
	}
	for _, c := range []struct{ certificate, key, field, says string }{
		{"", private, inCertificate, "There is no certificate in this"},
		{"what is this", private, inCertificate, "There is no certificate in this"},
		{own, "", inKey, "There is no private key in this"},
		{own, own, inKey, "There is no private key in this"},
		{certs.Write("CERTIFICATE", []byte("half of one")), private, inCertificate, "cannot be read"},
		{own, certs.Write("PRIVATE KEY", []byte("half of one")), inKey, "cannot be read"},
		{own, certs.Write("ENCRYPTED PRIVATE KEY", []byte("sealed")), inKey, "This key has a password"},
		{own, strings.Replace(private, "KEY-----\n", "KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-256-CBC,00\n\n", 1), inKey, "This key has a password"},
		{own, certs.Private(t, certs.Key(t)), inKey, "This key does not belong to that certificate."},
		{authority.For(t, key, "a", day(time.Date(2000, 3, 1, 12, 0, 0, 0, time.UTC))), private, inCertificate, "This certificate was good until March 2, 2000."},
		{authority.For(t, key, "a", day(time.Date(2100, 3, 1, 12, 0, 0, 0, time.UTC))), private, inCertificate, "This certificate is not good before March 1, 2100."},
	} {
		_, err := certificate.Sort(c.certificate, c.key)
		check.Field(t, err, c.field, c.says)
	}
	for _, none := range []string{"", certs.Write("CERTIFICATE", []byte("half of one"))} {
		_, err := certificate.Read(none)
		check.True(t, "nothing is made up about it", err != nil)
	}
}
