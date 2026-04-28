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

package ask_test

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
	"github.com/gonetboot/netboot/testsupport/check"
)

// client is for a provider of whose certificate nothing is known.
func client(t *testing.T) *http.Client {
	t.Helper()
	return trusting(t, "", false)
}

func trusting(t *testing.T, authority string, unchecked bool) *http.Client {
	t.Helper()
	wrong := apierr.Fields{}
	trust := ask.Trust(wrong, authority, unchecked)
	check.OK(t, wrong.Err())
	return ask.Client(trust)
}

// serve has a provider answer in a test's own way, encrypted or not.
func serve(t *testing.T, encrypted bool, answer http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(answer)
	server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	if encrypted {
		server.StartTLS()
	} else {
		server.Start()
	}
	t.Cleanup(server.Close)
	return server
}

func authorityOf(server *httptest.Server) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

func say(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) }
}

func TestAProviderHasToShowWhoItIs(t *testing.T) {
	t.Parallel()
	server := serve(t, true, say("hello"))

	_, err := ask.Get(t.Context(), client(t), server.URL)
	check.Equal(t, "nobody vouches for it", ask.Unreached("here", err), "here shows a certificate that is not trusted")
	check.Contains(t, ask.Why(err), "x509: ")

	for what, who := range map[string]*http.Client{
		"with its authority": trusting(t, authorityOf(server), false),
		"unchecked":          trusting(t, "", true),
	} {
		said := check.Must[[]byte](t)(ask.Get(t.Context(), who, server.URL))
		check.Equal(t, what, string(said), "hello")
	}

	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	_, err = ask.Get(t.Context(), trusting(t, authorityOf(server), false), "https://localhost:"+port)
	check.Equal(t, "it is for another name", ask.Unreached("here", err), "here shows a certificate that is not trusted")

	old := httptest.NewUnstartedServer(say("hello"))
	old.Config.ErrorLog = server.Config.ErrorLog
	old.TLS = &tls.Config{MaxVersion: tls.VersionTLS11} //nolint:gosec // as some old appliances still have it
	old.StartTLS()
	t.Cleanup(old.Close)
	_, err = ask.Get(t.Context(), trusting(t, "", true), old.URL)
	check.Equal(t, "it is too old", ask.Unreached("here", err), "here does not encrypt as it should")
}

func TestAnAuthorityThatIsNoneIsSaid(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"hello", "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----"} {
		wrong := apierr.Fields{}
		ask.Trust(wrong, text, false)
		check.Field(t, wrong.Err(), "certificate_authority", "not a certificate")
	}
}

func TestOnlyAShortAnswerIsRead(t *testing.T) {
	t.Parallel()
	const largest = 1 << 20
	repeat := func(w io.Writer, times int) { _, _ = io.CopyN(w, endless{}, int64(times)) }
	server := serve(t, false, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/long":
			repeat(w, largest)
		case "/too-long":
			repeat(w, largest+1)
		case "/packed":
			w.Header().Set("Content-Encoding", "gzip")
			packed := gzip.NewWriter(w)
			repeat(packed, 100*largest)
			_ = packed.Close()
		case "/header":
			w.Header().Set("X-Long", strings.Repeat("a", largest))
		}
	})
	read := func(path string) (int, error) {
		said, err := ask.Get(t.Context(), client(t), server.URL+path)
		return len(said), err
	}
	check.Equal(t, "the longest", check.Must[int](t)(read("/long")), largest)
	for _, path := range []string{"/too-long", "/packed"} {
		_, err := read(path)
		check.Fails(t, err, "it sends more than 1048576 bytes")
	}
	_, err := read("/header")
	check.Fails(t, err, "headers exceeded")
}

type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

func TestAnAnswerThatIsNoneIsSaid(t *testing.T) {
	t.Parallel()
	server := serve(t, false, func(w http.ResponseWriter, r *http.Request) {
		var status int
		_, _ = fmt.Sscanf(r.URL.Path, "/%d", &status)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "this is not for anybody to read")
	})
	for _, status := range []int{204, 302, 304, 307, 400, 401, 404, 500, 503} {
		address := fmt.Sprintf("%s/%d", server.URL, status)
		_, err := ask.Get(t.Context(), client(t), address)
		check.True(t, "it answered", ask.Reached(err))
		check.Equal(t, "what is said", ask.Why(err), fmt.Sprintf("%d %s at %s", status, http.StatusText(status), address))
	}

	_, err := ask.Get(t.Context(), client(t), "http://127.0.0.1:nothing")
	check.Fails(t, err, "invalid port")
	check.True(t, "nobody answered", !ask.Reached(err))
}

func TestAProviderCanSendOnToWhatIsToBeRead(t *testing.T) {
	t.Parallel()
	open := serve(t, false, say("read by anybody on the way"))
	server := serve(t, true, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/3", "/2", "/1":
			http.Redirect(w, r, fmt.Sprintf("/%c", r.URL.Path[1]-1), http.StatusFound)
		case "/0":
			_, _ = io.WriteString(w, "here")
		case "/open":
			http.Redirect(w, r, open.URL, http.StatusFound)
		default:
			http.Redirect(w, r, r.URL.Path, http.StatusFound)
		}
	})
	who := trusting(t, authorityOf(server), false)
	check.Equal(t, "what is there", string(check.Must[[]byte](t)(ask.Get(t.Context(), who, server.URL+"/3"))), "here")

	_, err := ask.Get(t.Context(), who, server.URL+"/again")
	check.Fails(t, err, "without end")
	_, err = ask.Get(t.Context(), who, server.URL+"/open")
	check.Fails(t, err, "not encrypted")
}

// A cloud hands out passwords of its own at an address that only its computers can reach. Neither
// whoever sets a provider up gets to read what is at such a one, nor does a provider that sends
// this server there.
func TestNothingIsAskedThatOnlyThisServerCanReach(t *testing.T) {
	t.Parallel()
	var port string
	server := serve(t, false, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/on" {
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "here")
	})
	_, port, _ = net.SplitHostPort(server.Listener.Addr().String())
	who := client(t)
	check.Equal(t, "a provider on this computer", string(check.Must[[]byte](t)(ask.Get(t.Context(), who, server.URL))), "here")
	for _, address := range []string{"http://0.0.0.0:" + port, "http://169.254.169.254/latest/meta-data", "http://[::ffff:169.254.169.254]/", "http://[fe80::1]/", server.URL + "/on"} {
		_, err := ask.Get(t.Context(), who, address)
		check.Fails(t, err, "is not an address that anything is fetched from")
	}
}

func TestWhatIsSentAlongGoesToNobodyElse(t *testing.T) {
	t.Parallel()
	server := serve(t, false, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			t.Error("a secret was sent on")
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	})
	request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL,
		strings.NewReader("client_secret=x")))
	answer, err := client(t).Do(request)
	check.OK(t, err)
	check.OK(t, answer.Body.Close())
	check.Equal(t, "what comes back", answer.StatusCode, http.StatusTemporaryRedirect)

	_, _, err = ask.GetWith(t.Context(), client(t), server.URL, "token")
	check.Equal(t, "what is said of it", ask.Why(err), "307 Temporary Redirect at "+server.URL)
}

func TestATokenIsShownOnlyWhereItIsAskedFor(t *testing.T) {
	t.Parallel()
	server := serve(t, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/odd")
		_, _ = fmt.Fprintf(w, "%q", r.Header["Authorization"])
	})
	said, kind, err := ask.GetWith(t.Context(), client(t), server.URL, "token")
	check.OK(t, err)
	check.Equal(t, "what was shown", string(said), `["Bearer token"]`)
	check.Equal(t, "what kind it is", kind, "text/odd")
	check.Equal(t, "what else is shown", string(check.Must[[]byte](t)(ask.Get(t.Context(), client(t), server.URL))), "[]")

	_, _, err = ask.GetWith(t.Context(), client(t), server.URL, "token\r\nX-Admin: true")
	check.Fails(t, err, "invalid header")
	check.Lacks(t, err.Error(), "token")
}

func TestWhyIsWhatSomebodyCanRead(t *testing.T) {
	t.Parallel()
	server := serve(t, false, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	hurried := client(t)
	hurried.Timeout = 50 * time.Millisecond
	_, err := ask.Get(t.Context(), hurried, server.URL)
	check.Equal(t, "nothing came back", ask.Why(err), "Nothing came back in 10 seconds")

	server.Close()
	_, err = ask.Get(t.Context(), client(t), server.URL)
	check.Equal(t, "nobody is there", ask.Why(err),
		"dial tcp "+server.Listener.Addr().String()+": connect: connection refused")
	check.Equal(t, "nobody is there", ask.Unreached("tls: x509: ", err), "tls: x509:  does not answer")

	timedOut := &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded}
	check.Equal(t, "no connection", ask.Why(timedOut), "dial tcp: context deadline exceeded")

	check.Equal(t, "on one line", ask.Why(errors.New("no\r\n\tentry\x00 of  that name\n")), "no entry of that name")
	long := ask.Brief(fmt.Errorf("%s: %w", strings.Repeat("ä", 1000), context.Canceled))
	check.Equal(t, "cut", long.Error(), strings.Repeat("ä", 500)+"…")
	check.True(t, "it is still the same error", errors.Is(long, context.Canceled))
}

func TestASecretIsTakenOutHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	const secret = `a "b"&<ü>/c`
	said := `it: a "b"&<ü>/c, a+%22b%22%26%3C%C3%BC%3E%2Fc, a%20%22b%22&%3C%C3%BC%3E%2Fc, a \"b\"\u0026\u003cü\u003e/c, a \"b\"&<ü>/c, a &#34;b&#34;&amp;&lt;ü&gt;/c.`
	check.Equal(t, "what is left", ask.Clean(said, secret), "it: …, …, …, …, …, ….")
	check.Equal(t, "without any", ask.Clean(said, "", ""), said)

	cause := fmt.Errorf("the code hunter2 is not known: %w", io.EOF)
	err := ask.Without(cause, "hunter2")
	check.Equal(t, "what it says", err.Error(), "the code … is not known: EOF")
	check.True(t, "it is known for what it is", errors.Is(err, io.EOF))
	check.Equal(t, "nothing went wrong", ask.Without(nil, "hunter2"), nil)
}

func TestAnAddressIsOneThatABrowserCanBeSentTo(t *testing.T) {
	t.Parallel()
	for _, good := range []string{"https://id.example.net", " http://10.0.0.5:8080/realms/lab?app=1\n", "https://[fd00::1]/"} {
		wrong := apierr.Fields{}
		check.Equal(t, "the address", ask.Address(wrong, "issuer", good).String(), strings.TrimSpace(good))
		check.OK(t, wrong.Err())
	}
	for _, bad := range []string{
		"", "id.example.net", "//id.example.net", "/path", "https://", "https://:443", "ftp://id.example.net",
		"javascript:alert(1)", "https://somebody:secret@id.example.net", "https://id.example.net/#part", "https://id example",
	} {
		wrong := apierr.Fields{}
		ask.Address(wrong, "issuer", bad)
		check.Field(t, wrong.Err(), "issuer", "begins with https://")
	}
}
