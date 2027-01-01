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

// Package ask is how the providers that people sign in with are asked: only when the
// certificate they show is one to trust, and for no longer and no more than any of them needs.
package ask

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/fetch"
)

// What a provider gets, before it counts as one that does not answer.
const (
	toConnect  = 5 * time.Second
	altogether = 10 * time.Second

	largest       = 1 << 20
	largestHeader = 64 << 10
	mostRedirects = 3
)

// Trust is which certificates a provider can show: those that this computer trusts, and those
// of an authority of one's own. Unchecked takes any.
func Trust(wrong apierr.Fields, authority string, unchecked bool) *tls.Config {
	trust := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: unchecked, //nolint:gosec // it is ticked on a page that says what it means
	}
	if strings.TrimSpace(authority) == "" {
		return trust
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM([]byte(authority)) {
		wrong.Add("certificate_authority", "This is not a certificate. One begins with -----BEGIN CERTIFICATE-----.")
	}
	trust.RootCAs = roots
	return trust
}

// Address reads a setting that has to be the address of something on the web.
func Address(wrong apierr.Fields, field, text string) *url.URL {
	address, ok := OnTheWeb(strings.TrimSpace(text))
	if !ok || address.User != nil || address.Fragment != "" {
		wrong.Add(field, "This has to be an address that begins with https:// or http://.")
	}
	return address
}

// OnTheWeb reads an address that a browser can be sent to, and says whether it is one.
func OnTheWeb(text string) (address *url.URL, ok bool) {
	address, err := url.Parse(text)
	if err != nil {
		return &url.URL{}, false
	}
	return address, (address.Scheme == "https" || address.Scheme == "http") && address.Hostname() != ""
}

// Dialer connects to providers. One can be on this computer itself, but not where a cloud keeps
// what is only for its own computers.
func Dialer(wait time.Duration) *net.Dialer {
	return &net.Dialer{Timeout: wait, Control: fetch.Guard(true)}
}

// Client is for one provider. It keeps no connection open: people sign in too seldom for that.
func Client(trust *tls.Config) *http.Client {
	transport := &http.Transport{
		Proxy:                  http.ProxyFromEnvironment,
		DialContext:            Dialer(toConnect).DialContext,
		TLSClientConfig:        trust,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: largestHeader,
	}
	return &http.Client{Transport: limited{transport}, Timeout: altogether, CheckRedirect: follow}
}

// follow goes on to another address only to read something there. What is sent along to sign
// somebody in, a client secret or an access token, is for the address it was sent to and no
// other.
func follow(next *http.Request, before []*http.Request) error {
	switch last := before[len(before)-1]; {
	case last.Method != http.MethodGet, last.Header.Get("Authorization") != "":
		return http.ErrUseLastResponse
	case last.URL.Scheme == "https" && next.URL.Scheme != "https":
		return Odd("it sends us on to an address that is not encrypted")
	case len(before) > mostRedirects:
		return Odd("it sends us from one address to the next without end")
	}
	return nil
}

// limited has everything but a short answer be an error.
type limited struct{ http.RoundTripper }

func (l limited) RoundTrip(request *http.Request) (*http.Response, error) {
	answer, err := l.RoundTripper.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	if request.Method == http.MethodGet && !reads(answer.StatusCode) {
		_ = answer.Body.Close()
		return nil, Odd("%s at %s", answer.Status, request.URL.Redacted())
	}
	answer.Body = &short{ReadCloser: answer.Body, left: largest}
	return answer, nil
}

// reads reports whether there is something to read with a status, there or somewhere else.
func reads(status int) bool {
	switch status {
	case http.StatusOK, http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// short is an answer that ends in an error when it goes on for too long. Cut off without one,
// it would look like something else that is wrong with it.
type short struct {
	io.ReadCloser
	left int
}

func (s *short) Read(p []byte) (int, error) {
	n, err := s.ReadCloser.Read(p)
	if s.left -= n; s.left < 0 {
		return 0, Odd("it sends more than %d bytes", largest)
	}
	return n, err
}

// Get reads a document.
func Get(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	said, _, err := GetWith(ctx, client, address, "")
	return said, err
}

// GetWith reads one that is only for whoever shows a token, and says of what kind it is.
func GetWith(ctx context.Context, client *http.Client, address, token string) (said []byte, kind string, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	answer, err := client.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK { // It sends us on, and that was not followed.
		return nil, "", Odd("%s at %s", answer.Status, request.URL.Redacted())
	}
	said, err = io.ReadAll(answer.Body)
	return said, answer.Header.Get("Content-Type"), err
}

// Odd says of an answer why it is of no use.
func Odd(format string, args ...any) error { return odd(fmt.Sprintf(format, args...)) }

type odd string

func (o odd) Error() string { return string(o) }

// Reached reports whether a provider answered, though not with what it was asked for.
func Reached(err error) bool {
	_, answered := errors.AsType[odd](err)
	return answered
}

// Untrusted is what Unreached says of a host whose certificate is from nobody that is known here.
const Untrusted = " shows a certificate that is not trusted"

// Unreached says of a provider that it could not be talked to, and for what kind of reason.
func Unreached(host string, err error) string {
	connecting, _ := errors.AsType[*net.OpError](err)
	switch text := strings.ToLower(err.Error()); {
	case connecting != nil && connecting.Op == "dial":
	// Not every library that is used here hands on what kind of error it was.
	case strings.Contains(text, "x509: "):
		return host + Untrusted
	case strings.Contains(text, "tls: "):
		return host + " does not encrypt as it should"
	}
	return host + " does not answer"
}

// Why is what went wrong, without what was asked, which whoever reads it knows.
func Why(err error) string {
	if tried, ok := errors.AsType[*url.Error](err); ok {
		err = tried.Err
	}
	if _, connecting := errors.AsType[*net.OpError](err); !connecting && errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("Nothing came back in %.0f seconds", altogether.Seconds())
	}
	return Cut(err.Error())
}

// Cut is what somebody else's server said, as one line of a length that people read.
func Cut(text string) string {
	const longest = 500
	letters := []rune(strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " "))
	if len(letters) > longest {
		return string(letters[:longest]) + "…"
	}
	return string(letters)
}

// Without takes out of an error what is for nobody's log. Some servers repeat what they do not
// take, and that can be a password or a code.
func Without(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	return without{err, Clean(err.Error(), secrets...)}
}

type without struct {
	error

	text string
}

func (w without) Error() string { return w.text }
func (w without) Unwrap() error { return w.error }

// Clean is a text without some secrets, in any of the ways that they are mostly written.
func Clean(text string, secrets ...string) string {
	inJSON := func(secret string) string {
		written, _ := json.Marshal(secret) // Any text can be.
		return strings.Trim(string(written), `"`)
	}
	quoted := func(secret string) string { return strings.Trim(strconv.Quote(secret), `"`) }
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		text = strings.ReplaceAll(text, secret, "…")
		for _, write := range []func(string) string{url.QueryEscape, url.PathEscape, inJSON, quoted, html.EscapeString} {
			text = strings.ReplaceAll(text, write(secret), "…")
		}
	}
	return text
}

// Brief has an error say no more than that. Some libraries put all that they were sent in one.
func Brief(err error) error { return brief{err} }

type brief struct{ error }

func (b brief) Error() string { return Cut(b.error.Error()) }
func (b brief) Unwrap() error { return b.error }
