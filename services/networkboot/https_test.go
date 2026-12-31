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

package networkboot_test

import (
	"crypto/tls"
	"io"
	"maps"
	"net"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/certificate"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin/secret"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/certs"
	"github.com/gonetboot/netboot/testsupport/check"
)

// somebody has come over plain HTTP, and here over HTTPS.
var (
	somebody = networkboot.Visit{Host: "netboot.example.net:8080"}
	inside   = networkboot.Visit{Host: "netboot.example.net", Secure: true}
)

// secured is a server with HTTPS at a port of its own, which runs.
func secured(t *testing.T, others texts) (h *here, port string) {
	t.Helper()
	at := testsupport.FreeAddress(t)
	h = start(t, texts{"tftp_enabled": "false"})
	h.run(nil)
	changes := texts{"https_enabled": "true", "https_addr": at}
	maps.Copy(changes, others)
	check.OK(t, h.SaveHTTPS(t.Context(), changes, somebody))
	// It may only be starting, since nothing that was to be waited for had been turned on before.
	h.waitFor("it listens", func() bool { return h.Running().HTTPS.Status == listeners.Listening })
	_, port, _ = net.SplitHostPort(at)
	return h, port
}

// shows is the certificate that a browser gets there, and what is said to it.
func (h *here) shows(port string) (about certificate.About, says string) {
	h.t.Helper()
	conn, err := (&tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true}}).DialContext(h.t.Context(), "tcp", "127.0.0.1:"+port) //nolint:gosec // It looks at it itself.
	check.OK(h.t, err)
	defer func() { _ = conn.Close() }()
	_, err = io.WriteString(conn, "GET / HTTP/1.0\r\nHost: netboot.example.net\r\n\r\n")
	check.OK(h.t, err)
	answer := string(check.Must[[]byte](h.t)(io.ReadAll(conn)))
	first := conn.(*tls.Conn).ConnectionState().PeerCertificates[0] //nolint:forcetypeassert // it was asked for one
	return check.Must[certificate.About](h.t)(certificate.Read(certs.Write("CERTIFICATE", first.Raw))), answer[strings.LastIndex(answer, "\n")+1:]
}

func (h *here) certificate() *certificate.About {
	h.t.Helper()
	return check.Must[*certificate.About](h.t)(h.Certificate())
}

func TestThePagesCanComeOverHTTPSWithNothingBrought(t *testing.T) {
	t.Parallel()
	h := start(t, texts{"tftp_enabled": "false"})
	h.run(nil)
	check.Equal(t, "how it is at first", h.Running().HTTPS.Status, listeners.Off)
	check.True(t, "there is no certificate", h.certificate() == nil)

	h, port := secured(t, nil)
	check.Equal(t, "how it is then", h.Running().HTTPS.Status, listeners.Listening)
	about, says := h.shows(port)
	check.Equal(t, "what a browser is shown", about, *h.certificate())
	check.Equal(t, "who is said to have made it", about.Issuer, "")
	for _, name := range []string{"netboot.example.net", "10.20.0.5", "192.168.7.1"} {
		check.Contains(t, strings.Join(about.Names, " "), name)
	}
	check.Lacks(t, strings.Join(about.Names, " "), "127.0.0.1")
	check.Lacks(t, strings.Join(about.Names, " "), "fe80")
	check.Equal(t, "where a machine is sent that comes this way", says, "http://10.20.0.5:8080")

	// It stays the one that people have trusted, whatever else is changed.
	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_enabled": "false"}, somebody))
	check.Equal(t, "how it is once it was turned off", h.Running().HTTPS.Status, listeners.Off)
	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_enabled": "true"}, somebody))
	check.Equal(t, "what a browser is shown", *h.certificate(), about)
	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_certificate": " ", "https_private_key": ""}, somebody))
	again, _ := h.shows(port)
	check.True(t, "it is another one when somebody wants that", again.SHA256 != about.SHA256)
	check.Equal(t, "what a browser is shown", again, *h.certificate())
}

func TestACertificateCanBeBrought(t *testing.T) {
	t.Parallel()
	authority, key := certs.New(t, "Example Issuing CA"), certs.Key(t)
	brings := func(name string) string { return authority.For(t, key, name) + authority.PEM }
	h, port := secured(t, texts{"https_certificate": brings("netboot.example.net"), "https_private_key": certs.Private(t, key)})
	about, _ := h.shows(port)
	check.Equal(t, "who has made it", about.Issuer, "Example Issuing CA")
	check.Equal(t, "whom it is for", about.Names, []string{"netboot.example.net"})
	check.Lacks(t, h.settings.Texts(settings.HTTPSKey)["https_private_key"], "PRIVATE")

	// Whoever has it renewed mostly keeps the key, and has no reason to bring that once more.
	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_certificate": brings("boot.example.net")}, somebody))
	about, _ = h.shows(port)
	check.Equal(t, "whom it is for then", about.Names, []string{"boot.example.net"})

	other := certs.Key(t)
	err := h.SaveHTTPS(t.Context(), texts{"https_certificate": authority.For(t, other, "other.example.net")}, somebody)
	check.Field(t, err, "https_private_key", "There is no private key in this")
	err = h.SaveHTTPS(t.Context(), texts{"https_private_key": certs.Private(t, other)}, somebody)
	check.Field(t, err, "https_private_key", "This key does not belong to that certificate.")
	still, _ := h.shows(port)
	check.Equal(t, "what a browser is shown all the same", still, about)
}

// A port that a firewall is in front of would keep everybody out of the page where that is said.
func TestBrowsersAreOnlySentWhereOneHasComeFrom(t *testing.T) {
	t.Parallel()
	const first = "Open this page over HTTPS first"
	h, port := secured(t, nil)
	check.Equal(t, "where a browser is sent at first", h.HTTPSAt("netboot.example.net:8080"), "")
	check.Field(t, h.SaveHTTPS(t.Context(), texts{"https_redirect": "true"}, somebody), "https_redirect", first)
	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_redirect": "true"}, inside))
	for host, at := range map[string]string{
		"netboot.example.net:8080": "https://netboot.example.net:" + port, "netboot.example.net": "https://netboot.example.net:" + port,
		"[fd00::5]:8080": "https://[fd00::5]:" + port, "[fd00::5]": "https://[fd00::5]:" + port, "10.20.0.5": "https://10.20.0.5:" + port,
	} {
		check.Equal(t, "where a browser is sent from "+host, h.HTTPSAt(host), at)
	}
	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_redirect": "true", "https_enabled": "true"}, somebody)) // which says nothing new

	err := h.SaveHTTPS(t.Context(), texts{"https_addr": testsupport.FreeAddress(t)}, inside)
	check.OK(t, err)
	check.Equal(t, "where it is sent once that is somewhere else", h.HTTPSAt("netboot.example.net"), "")
	check.True(t, "nobody says that it is", !h.settings.Now().HTTPS.Redirect)
	check.Field(t, h.SaveHTTPS(t.Context(), texts{"https_addr": testsupport.FreeAddress(t), "https_redirect": "true"}, inside), "https_redirect", first)

	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_redirect": "true"}, inside))
	check.OK(t, h.SaveHTTPS(t.Context(), texts{"https_enabled": "false"}, inside))
	check.True(t, "nobody is sent to what is off", !h.settings.Now().HTTPS.Redirect && h.HTTPSAt("netboot.example.net") == "")
}

func TestThePortThatBrowsersGoToByThemselvesIsNotSaid(t *testing.T) {
	t.Parallel()
	check.Equal(t, "such an address", networkboot.Secured("netboot.example.net:8080", 443), "https://netboot.example.net")
	check.Equal(t, "one of IPv6", networkboot.Secured("[fd00::5]", 443), "https://[fd00::5]")
}

func TestAPortForHTTPSIsNobodyElses(t *testing.T) {
	t.Parallel()
	const plain = "Netboot has plain HTTP at this port"
	h := start(t, texts{"http_addr": "8081"}, whereMachinesAsk, func(o *networkboot.Options) { o.HTTPSAddr = ":443" })
	turnOn := func(at string) error {
		return h.SaveHTTPS(t.Context(), texts{"https_enabled": "true", "https_addr": at}, somebody)
	}
	check.Field(t, turnOn("8080"), "https_addr", plain)
	check.Field(t, turnOn("10.20.0.5:8080"), "https_addr", plain)
	check.Field(t, turnOn("8081"), "https_addr", "This is the port of HTTP too.")
	check.Field(t, turnOn("10.20.0.6:443"), "https_addr", "This server does not have the address 10.20.0.6.")
	check.Field(t, turnOn("0"), "https_addr", "A port is a number from 1 to 65535.")
	check.Field(t, turnOn("web"), "https_addr", "Write a port")
	check.True(t, "nothing is made before all of it can be", h.certificate() == nil)
	check.OK(t, turnOn("69")) // where TFTP is, over UDP
	check.OK(t, turnOn(""))
	check.Field(t, h.Save(t.Context(), texts{"http_addr": "443"}), "http_addr", "This is the port of HTTPS too.")

	h = start(t, nil, func(o *networkboot.Options) { o.Addr, o.HTTPSAddr = ":443", ":443" })
	check.Field(t, turnOn(""), "https_addr", plain)
}

func TestAKeyThatWasSavedWithAnotherOneIsToldOf(t *testing.T) {
	t.Parallel()
	h, _ := secured(t, nil)
	saved := maps.Clone(h.settings.Texts(settings.HTTPS))
	maps.Copy(saved, h.settings.Texts(settings.HTTPSKey))
	saved["https_addr"] = testsupport.FreeAddress(t)
	moved := start(t, saved)
	moved.run(nil)
	moved.waitFor("it has tried", func() bool { return moved.Running().HTTPS.Status == listeners.Failed })
	check.Contains(t, moved.Running().HTTPS.Why, "was saved with another encryption key than there is in ")
	check.Contains(t, moved.Running().HTTPS.Why, "Bring the certificate and its key once more.")

	// A certificate without its key is no use then, and a new one of its own puts it right.
	key := certs.Key(t)
	err := moved.SaveHTTPS(t.Context(), texts{"https_certificate": certs.New(t, "Root").For(t, key, "netboot.example.net")}, somebody)
	check.Field(t, err, "https_private_key", "There is no private key in this")
	check.OK(t, moved.SaveHTTPS(t.Context(), texts{"https_certificate": ""}, somebody))
	check.Equal(t, "how it is then", moved.Running().HTTPS.Status, listeners.Listening)
}

func TestNothingIsSavedOfAKeyThatCannotBeSealed(t *testing.T) {
	t.Parallel()
	h := start(t, nil, func(o *networkboot.Options) {
		o.Box = check.Must[*secret.Box](t)(secret.New("", "/dev/null/nowhere", testsupport.Logger()))
	})
	err := h.SaveHTTPS(t.Context(), texts{"https_enabled": "true"}, somebody)
	check.Fails(t, err, "Nothing can be encrypted here", "/dev/null/nowhere")
	check.True(t, "it is off still", !h.settings.Now().HTTPS.On)
}
