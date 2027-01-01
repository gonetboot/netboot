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
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/signin/saml"
	"github.com/gonetboot/netboot/testsupport/check"
)

const here = "https://netboot.example.net"

// key is this server's in all of these tests, because making one takes a while.
var key = sync.OnceValues(func() (saml.Key, error) { return saml.NewKey("netboot.example.net") })

func TestAllThatAProviderIsToldComesFromTheAddressOfThisServer(t *testing.T) {
	t.Parallel()
	made := check.Must[saml.Key](t)(key())
	for address, root := range map[string]string{
		"https://netboot.example.net":        here,
		" https://netboot.example.net/ ":     here,
		"https://netboot.example.net/?a=b":   here,
		"http://192.168.1.5:8080":            "http://192.168.1.5:8080",
		"https://tools.example.net/netboot/": "https://tools.example.net/netboot",
	} {
		s := check.Must[*saml.Server](t)(saml.NewServer(address, " ", made))
		check.Equal(t, "where people come back to", s.Callback(), root+"/api/v1/sso/saml/callback")
		check.Equal(t, "what it is called", s.EntityID(), root+"/api/v1/sso/saml/metadata")
		document := string(s.Metadata())
		check.Contains(t, document, `entityID="`+s.EntityID()+`"`)
		check.Contains(t, document, `HTTP-POST" Location="`+s.Callback()+`"`)
		check.Lacks(t, document, "encryption")
	}

	for _, address := range []string{"", "netboot.example.net", "ftp://netboot.example.net", "https://", "/api"} {
		_, err := saml.NewServer(address, "", made)
		check.Field(t, err, "address", "begins with https://")
	}
}

func TestAKeyIsMadeWithACertificateThatFits(t *testing.T) {
	t.Parallel()
	made := check.Must[saml.Key](t)(key())
	pair := check.Must[tls.Certificate](t)(tls.X509KeyPair([]byte(made.Certificate), []byte(made.Private)))
	about := check.Must[saml.Certificate](t)(made.About())
	check.Equal(t, "whom it is for", about.For, "netboot.example.net")
	check.True(t, "it is good already, and was an hour ago", time.Since(about.From) >= time.Hour && time.Since(about.From) < 2*time.Hour)
	check.Equal(t, "how many years", time.Until(about.Until).Round(24*time.Hour), 10*365*24*time.Hour)
	sum := strings.ToUpper(fmt.Sprintf("%x", sha256.Sum256(pair.Certificate[0])))
	check.Equal(t, "its sum", strings.ReplaceAll(about.SHA256, ":", ""), sum)
	check.Equal(t, "how that is written", about.SHA256[:6], sum[:2]+":"+sum[2:4]+":")
	both := saml.Key{Certificate: made.Certificate + made.Private}
	check.Equal(t, "all that is shown of a file with both in it", check.Must[saml.Certificate](t)(both.About()).PEM, made.Certificate)

	another := check.Must[saml.Key](t)(saml.NewKey("netboot.example.net"))
	check.True(t, "a new one is another", another.Private != made.Private && another.Certificate != made.Certificate)
	for what, wrong := range map[string]saml.Key{
		"no certificate": {Private: made.Private},
		"another's":      {Private: made.Private, Certificate: another.Certificate},
	} {
		_, err := saml.NewServer(here, "", wrong)
		if err == nil || !strings.Contains(err.Error(), "read this server's key") {
			t.Errorf("%s: %v", what, err)
		}
	}

	_, err := saml.NewServer(here, "", saml.Key{})
	check.True(t, "one that has none knows it", errors.Is(err, saml.ErrNoKey))
	_, err = saml.Key{}.About()
	check.Fails(t, err, "this server has no certificate")
	_, err = saml.Key{Certificate: "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"}.About()
	check.Fails(t, err, "read this server's certificate")
}
