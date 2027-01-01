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

package fetch_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/fetch"
	"github.com/gonetboot/netboot/testsupport/check"
)

const changed = "Sat, 11 Nov 2000 08:00:00 GMT"

// mirror is somebody who has a file, and what became of each request for it.
type mirror struct {
	*httptest.Server

	mu      sync.Mutex
	body    string
	headers map[string]string
	cut     int  // after how many bytes it ends each connection, if it does
	part    int  // how much it sends at most to whoever asks for the rest, if it has a limit
	whole   bool // it sends all of it whatever it is asked for
	asked   []string
}

func newMirror(t *testing.T, body string) *mirror {
	t.Helper()
	m := &mirror{body: body, headers: map[string]string{"Last-Modified": changed}}
	m.Server = httptest.NewServer(m)
	t.Cleanup(m.Close)
	return m
}

func (m *mirror) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	line := r.Method
	for _, name := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"} {
		if value := r.Header.Get(name); value != "" {
			line += " " + value
		}
	}
	m.asked = append(m.asked, line)
	if m.whole {
		r.Header = http.Header{}
	}
	if from, err := strconv.Atoi(strings.Trim(r.Header.Get("Range"), "bytes=-")); err == nil && m.part > 0 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, from+m.part-1))
	}
	for name, value := range m.headers {
		w.Header().Set(name, value)
	}
	if m.cut > 0 {
		w = &cutter{ResponseWriter: w, left: m.cut}
	}
	at, _ := http.ParseTime(m.headers["Last-Modified"])
	http.ServeContent(w, r, "", at, strings.NewReader(m.body))
}

// cutter hangs up in the middle of an answer.
type cutter struct {
	http.ResponseWriter
	left int
}

func (c *cutter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p[:min(len(p), c.left)])
	if c.left -= n; c.left == 0 {
		_ = http.NewResponseController(c.ResponseWriter).Flush()
		panic(http.ErrAbortHandler)
	}
	return n, err
}

// change has the mirror be otherwise from now on, and forget what it was asked.
func (m *mirror) change(how func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = nil
	how()
}

func (m *mirror) requests() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.asked)
}

// saved fetches a file to a path, and is what was told of it last.
func saved(t *testing.T, address, path string) (told string, err error) {
	t.Helper()
	err = fetch.New(true).Save(t.Context(), address, path, func(here, all int64) { told = fmt.Sprintf("%d of %d", here, all) })
	return told, err
}

func contents(t *testing.T, path string) string {
	t.Helper()
	return string(check.Must[[]byte](t)(os.ReadFile(path)))
}

func newPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "file")
}

func TestAFileIsFetchedOnce(t *testing.T) {
	t.Parallel()
	m, path := newMirror(t, "a kernel"), newPath(t)
	told, err := saved(t, m.URL, path)
	check.OK(t, err)
	check.Equal(t, "what came", contents(t, path), "a kernel")
	check.Equal(t, "how much was told of", told, "8 of 8")
	check.True(t, "it is known to be all of it", fetch.Whole(m.URL, path))
	check.True(t, "and to be from there", !fetch.Whole(m.URL+"/another", path))

	told, err = saved(t, m.URL, path)
	check.OK(t, err)
	check.Equal(t, "and told of again", told, "8 of 8")
	check.Equal(t, "what the mirror was asked", m.requests(), []string{"GET", "GET " + changed})

	m.change(func() { m.body, m.headers["Last-Modified"] = "a newer kernel", "Sun, 12 Nov 2000 08:00:00 GMT" })
	_, err = saved(t, m.URL, path)
	check.OK(t, err)
	check.Equal(t, "what comes once it has changed", contents(t, path), "a newer kernel")

	m.change(func() { m.headers = map[string]string{"ETag": `"v3"`} })
	_, err = saved(t, m.URL, path)
	check.OK(t, err)
	_, err = saved(t, m.URL, path)
	check.OK(t, err)
	check.Equal(t, "what is asked of one that has only an ETag", m.requests(), []string{"GET Sun, 12 Nov 2000 08:00:00 GMT", `GET "v3"`})

	check.OK(t, fetch.Forget(path))
	check.OK(t, fetch.Forget(path))
	check.True(t, "nothing is left of it", !fetch.Whole(m.URL, path))
	check.Equal(t, "nor beside it", len(check.Must[[]os.DirEntry](t)(os.ReadDir(filepath.Dir(path)))), 0)
}

func TestAFetchThatBrokeOffGoesOn(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("0123456789", 100)
	for name, c := range map[string]struct {
		change func(*mirror)
		want   string // what is asked the second time
	}{
		"a file with its time":                  {func(*mirror) {}, "GET bytes=400- " + changed},
		"a file with an ETag":                   {func(m *mirror) { m.headers = map[string]string{"ETag": `"v1"`} }, `GET bytes=400- "v1"`},
		"one that nobody can tell from another": {func(m *mirror) { m.headers = map[string]string{"ETag": `W/"v1"`} }, "GET"},
	} {
		m, path := newMirror(t, body), newPath(t)
		c.change(m)
		m.cut = 400
		told, err := saved(t, m.URL, path)
		check.Fails(t, err, "The other side closed the connection.")
		check.Code(t, err, apierr.CodeUnavailable)
		check.Equal(t, name+": how far it came", told, "400 of 1000")
		check.True(t, name+": that is not all of it", !fetch.Whole(m.URL, path))

		m.change(func() { m.cut = 0 })
		told, err = saved(t, m.URL, path)
		check.OK(t, err)
		check.Equal(t, name+": what is asked for", m.requests(), []string{c.want})
		check.Equal(t, name+": what is there", contents(t, path), body)
		check.Equal(t, name+": how much that is", told, "1000 of 1000")
	}
}

func TestWhatIsNotTheSameFileAnyMoreBeginsAnew(t *testing.T) {
	t.Parallel()
	body, newer := strings.Repeat("0123456789", 100), strings.Repeat("abcdefghij", 90)
	for name, change := range map[string]func(*mirror){
		"it has changed":                  func(m *mirror) { m.headers["Last-Modified"] = "Sun, 12 Nov 2000 08:00:00 GMT" },
		"parts are not sent":              func(m *mirror) { m.whole = true },
		"it has another length":           func(*mirror) {}, // though it claims to be as old
		"it is shorter than what is here": func(m *mirror) { m.body = newer[:300] },
	} {
		m, path := newMirror(t, body), newPath(t)
		m.cut = 400
		_, err := saved(t, m.URL, path)
		check.Fails(t, err)
		m.change(func() { m.cut, m.body = 0, newer })
		change(m)
		_, err = saved(t, m.URL, path)
		check.OK(t, err)
		check.Equal(t, name, contents(t, path), m.body)
	}

	// Nor does what came from one address go on from another.
	m, path := newMirror(t, body), newPath(t)
	m.cut = 400
	_, err := saved(t, m.URL+"/a", path)
	check.Fails(t, err)
	m.change(func() { m.cut, m.body = 0, newer })
	_, err = saved(t, m.URL+"/b", path)
	check.OK(t, err)
	check.Equal(t, "what is asked of the other", m.requests(), []string{"GET"})

	// Without what says how it began, it does not count.
	check.OK(t, os.WriteFile(path+".from", []byte("nonsense"), 0o600))
	m.change(func() {})
	_, err = saved(t, m.URL+"/b", path)
	check.OK(t, err)
	check.Equal(t, "what is asked without a note", m.requests(), []string{"GET"})
}

func TestWhatCameSoFarIsKeptWhileAMirrorIsBusy(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("0123456789", 100)
	m, path := newMirror(t, body), newPath(t)
	m.cut = 400
	_, err := saved(t, m.URL, path)
	check.Fails(t, err)
	busy := m.Config.Handler
	m.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	_, err = saved(t, m.URL, path)
	check.Fails(t, err, "is too busy")
	check.Equal(t, "what is there", contents(t, path), body[:400])
	m.Config.Handler = busy
	m.change(func() { m.cut = 0 })
	_, err = saved(t, m.URL, path)
	check.OK(t, err)
	check.Equal(t, "what is asked for then", m.requests(), []string{"GET bytes=400- " + changed})
}

func TestAServerThatEndsEveryConnectionIsAskedAgain(t *testing.T) {
	t.Parallel()
	m, path := newMirror(t, strings.Repeat("0123456789abcdef", 5<<20/16)), newPath(t)
	m.cut = 2 << 20
	told, err := saved(t, m.URL, path)
	check.OK(t, err)
	check.Equal(t, "how much came", told, "5242880 of 5242880")
	check.True(t, "it is the file", contents(t, path) == m.body)
	check.Equal(t, "how often it was asked", len(m.requests()), 3)
}

// Whoever is asked for the rest of a file may send less of it than that, and say so.
func TestAPartOfTheRestIsNotTheRest(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("0123456789", 100)
	for name, headers := range map[string]map[string]string{
		"a file": {"Last-Modified": changed},
		"one of which nobody said how large it is": {"Last-Modified": changed, "Content-Encoding": "identity"},
	} {
		m, path := newMirror(t, body), newPath(t)
		m.headers, m.cut = headers, 400
		_, err := saved(t, m.URL, path)
		check.Fails(t, err, "The other side closed the connection.")
		m.change(func() { m.cut, m.part = 0, 350 })
		told, err := saved(t, m.URL, path)
		check.Fails(t, err, "The other side closed the connection.")
		check.Equal(t, name+": how far it came", told, "750 of 1000")
		check.True(t, name+": that is not all of it", !fetch.Whole(m.URL, path))
		told, err = saved(t, m.URL, path)
		check.OK(t, err)
		check.Equal(t, name+": how much there is then", told, "1000 of 1000")
		check.Equal(t, name+": what is there", contents(t, path), body)
		check.Equal(t, name+": what was asked for", m.requests(), []string{"GET bytes=400- " + changed, "GET bytes=750- " + changed})
	}

	m, path := newMirror(t, strings.Repeat("0123456789abcdef", 5<<20/16)), newPath(t)
	m.cut, m.part = 2<<20, 1<<20
	told, err := saved(t, m.URL, path)
	check.OK(t, err)
	check.Equal(t, "how much comes of a large one", told, "5242880 of 5242880")
	check.True(t, "it is the file", contents(t, path) == m.body)
	check.Equal(t, "how often that was asked for", len(m.requests()), 4)
}

func TestWhatIsNotTheFileIsRefused(t *testing.T) {
	t.Parallel()
	page := "<!DOCTYPE html><html><body>Sign in to this network</body></html>"
	answers := map[string]http.HandlerFunc{
		"/typed": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "Text/HTML; charset=utf-8")
			_, _ = io.WriteString(w, "no")
		},
		"/untyped": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = io.WriteString(w, page)
		},
		"/empty": func(http.ResponseWriter, *http.Request) {},
		"/404":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) },
		"/410":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(410) },
		"/403":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) },
		"/429":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) },
		"/500":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) },
		"/204":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) },
		"/304":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(304) },
		"/round": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/round", http.StatusFound) },
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { answers[r.URL.Path](w, r) }))
	t.Cleanup(server.Close)
	for path, says := range map[string]string{
		"/typed": "127.0.0.1 sent a web page, and not the file.", "/untyped": "sent a web page", "/empty": "127.0.0.1 sent an empty file.",
		"/404": "127.0.0.1 does not have this file: /404", "/410": "does not have this file",
		"/403": "does not let this server have the file (403 Forbidden)", "/429": "too busy, and wants to be asked later (429 Too Many Requests)",
		"/500": "did not send the file, but 500 Internal Server Error", "/204": "but 204 No Content", "/304": "but 304 Not Modified",
		"/round": "sends from one address to the next, and never to the file",
	} {
		file := newPath(t)
		_, err := saved(t, server.URL+path, file)
		check.Fails(t, err, says)
		check.Code(t, err, apierr.CodeUnavailable)
		check.Equal(t, path+": what is left of it", len(check.Must[[]os.DirEntry](t)(os.ReadDir(filepath.Dir(file)))), 0)
		_, err = fetch.New(true).Read(t.Context(), server.URL+path, 1000)
		check.Fails(t, err, says)
		check.Code(t, err, apierr.CodeUnavailable)
	}
}

func TestASmallFileIsReadAsAWhole(t *testing.T) {
	t.Parallel()
	m := newMirror(t, "a list of ten")
	read := func(most int64) (string, error) {
		text, err := fetch.New(true).Read(t.Context(), m.URL, most)
		return string(text), err
	}
	check.Equal(t, "what is in it", check.Must[string](t)(read(13)), "a list of ten")
	_, err := read(12)
	check.Fails(t, err, "127.0.0.1 sent something that is far too large.")
	m.change(func() { m.cut = 5 })
	_, err = read(13)
	check.Fails(t, err, "The other side closed the connection.")
	m.Close()
	_, err = read(13)
	check.Fails(t, err, "127.0.0.1 refused the connection.")
}

func TestAFileWithoutASizeIsKnownAtItsEnd(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for range 3 {
			_, _ = io.WriteString(w, "part ")
			_ = http.NewResponseController(w).Flush()
		}
	}))
	t.Cleanup(server.Close)
	path := newPath(t)
	told, err := saved(t, server.URL, path)
	check.OK(t, err)
	check.Equal(t, "what was told", told, "15 of 0")
	check.True(t, "it is whole", fetch.Whole(server.URL, path))
}

func TestNothingIsFetchedFromWhereOnlyThisServerGets(t *testing.T) {
	t.Parallel()
	m := newMirror(t, "a secret")
	port := strconv.Itoa(int(netip.MustParseAddrPort(m.Listener.Addr().String()).Port()))
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest", http.StatusFound)
	}))
	t.Cleanup(outside.Close)
	for _, c := range []struct {
		fromHere      bool
		address, says string
	}{
		{false, "http://127.0.0.1:" + port, "127.0.0.1 is this server itself"},
		{false, "http://localhost:" + port, "is this server itself"}, // by whatever its name stands for
		{false, "http://[::1]:" + port, "::1 is this server itself"},
		{false, "http://[::ffff:127.0.0.1]:" + port, "127.0.0.1 is this server itself"},
		{false, "http://127.1.2.3:" + port, "127.1.2.3 is this server itself"},
		{true, "http://0.0.0.0:" + port, "0.0.0.0 is not an address"},
		{true, "http://[::]:" + port, ":: is not an address"},
		{true, "http://169.254.169.254/latest/meta-data", "169.254.169.254 is not an address"},
		{true, "http://224.0.0.1", "224.0.0.1 is not an address"},
		{true, "http://[ff02::1]", "ff02::1 is not an address"},
		{true, outside.URL, "169.254.169.254 is not an address"},
	} {
		client := fetch.New(c.fromHere)
		err := client.Save(t.Context(), c.address, newPath(t), func(int64, int64) {})
		check.Fails(t, err, c.says)
		check.Code(t, err, apierr.CodeInvalid)
		_, err = client.Size(t.Context(), c.address)
		check.Fails(t, err, c.says)
	}
	check.Equal(t, "what was asked for meanwhile", m.requests(), []string(nil))
}

func TestWhatIsAskedForOverHTTPSComesOverIt(t *testing.T) {
	t.Parallel()
	plain := newMirror(t, "a kernel")
	unencrypted := strings.Replace(plain.URL, "127.0.0.1", "localhost", 1)
	sends := func(to string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusFound) }
	}
	secure := httptest.NewTLSServer(sends(unencrypted + "/linux"))
	t.Cleanup(secure.Close)
	client := fetch.New(true).Trust(secure)
	path := newPath(t)
	save := func(address string) error {
		return client.Save(t.Context(), address, path, func(int64, int64) {})
	}

	const says = "127.0.0.1 sends on to http://localhost, which is not encrypted: anybody on the way could change the file."
	check.Fails(t, save(secure.URL+"/linux"), says)
	_, err := client.Size(t.Context(), secure.URL+"/linux")
	check.Fails(t, err, says)
	check.Code(t, err, apierr.CodeUnavailable)
	check.Equal(t, "what the other was asked", plain.requests(), []string(nil))
	check.Equal(t, "what is left of it", len(check.Must[[]os.DirEntry](t)(os.ReadDir(filepath.Dir(path)))), 0)

	// It does not make an address worse that was not encrypted to begin with.
	through := httptest.NewServer(sends(secure.URL + "/linux"))
	t.Cleanup(through.Close)
	check.OK(t, save(through.URL))
	check.Equal(t, "what comes from there", contents(t, path), "a kernel")
}

func TestAnAddressIsLookedAt(t *testing.T) {
	t.Parallel()
	got, err := fetch.Address(" https://files.example.net/a.iso?token=1 ")
	check.OK(t, err)
	check.Equal(t, "one that can be fetched from", got, "https://files.example.net/a.iso?token=1")
	for given, says := range map[string]string{
		" ": "Say where it is", "files.example.net/a.iso": "Write the whole address", "ftp://files.example.net/a.iso": "Write the whole address",
		"file:///etc/passwd": "Write the whole address", "https://": "Write the whole address", "http://[::1": "Write the whole address",
		"https://alice:secret@files.example.net/a.iso": "Leave the name and the password out",
	} {
		_, err := fetch.Address(given)
		check.Fails(t, err, says)
	}
}

func TestHowLargeAFileIs(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		w.Header().Set("Content-Length", "48000000")
		w.WriteHeader(code)
	}))
	client := fetch.New(true)
	for code, want := range map[string]int64{"200": 48_000_000, "405": 0, "403": 0, "500": 0} {
		check.Equal(t, "with "+code, check.Must[int64](t)(client.Size(t.Context(), server.URL+"/"+code)), want)
	}
	_, err := client.Size(t.Context(), server.URL+"/404")
	check.Fails(t, err, "does not have this file: /404")
	server.Close()
	_, err = client.Size(t.Context(), server.URL+"/200")
	check.Fails(t, err, "127.0.0.1 refused the connection.")
	_, err = client.Size(t.Context(), "http://a b/")
	check.Fails(t, err, "invalid")
}

func TestOneOfWhichNothingComesIsGivenUp(t *testing.T) {
	t.Parallel()
	end := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/begun" {
			w.Header().Set("Content-Length", "1000")
			_, _ = io.WriteString(w, strings.Repeat("x", 600))
		}
		_ = http.NewResponseController(w).Flush()
		<-end
	}))
	t.Cleanup(func() { close(end); server.Close() })
	client := fetch.New(true).Patience(50 * time.Millisecond)
	for path, came := range map[string]int64{"/begun": 600, "/never": 0} {
		var here int64
		err := client.Save(t.Context(), server.URL+path, newPath(t), func(h, _ int64) { here = h })
		check.Fails(t, err, "Nothing more came from 127.0.0.1.")
		check.Equal(t, path+": how much came", here, came)
	}
}

func TestWhoeverEndsAFetchSaysWhy(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = io.WriteString(w, strings.Repeat("x", 600))
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done() // Not all of it can be there before somebody ends it.
	}))
	t.Cleanup(server.Close)
	path := newPath(t)
	full := errors.New("the disk is full")
	ctx, cancel := context.WithCancelCause(t.Context())
	err := fetch.New(true).Save(ctx, server.URL, path, func(here, _ int64) {
		if here > 0 {
			cancel(full)
		}
	})
	check.True(t, "it is what they said", errors.Is(err, full))
	check.True(t, "what came is still there", len(contents(t, path)) > 0 && !fetch.Whole(server.URL, path))
	err = fetch.New(true).Save(ctx, server.URL, path, func(int64, int64) {})
	check.True(t, "and nothing new is begun", errors.Is(err, full))
}

func TestWhereNothingCanBeWritten(t *testing.T) {
	t.Parallel()
	m := newMirror(t, "a kernel")
	path := filepath.Join(t.TempDir(), "gone", "file")
	_, err := saved(t, m.URL, path)
	check.True(t, "that is said", errors.Is(err, os.ErrNotExist))
	path = newPath(t)
	check.OK(t, os.Mkdir(path, 0o750))
	check.OK(t, os.WriteFile(filepath.Join(path, "in it"), nil, 0o600))
	_, err = saved(t, m.URL, path)
	check.Fails(t, err, "directory not empty")
}

func TestWhatWentWrongIsSaidInWords(t *testing.T) {
	t.Parallel()
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.Config.ErrorLog = nil
	server.StartTLS()
	t.Cleanup(server.Close)
	_, err := fetch.New(true).Size(t.Context(), server.URL)
	check.Fails(t, err, "127.0.0.1 has a certificate that this server does not trust.")

	of := func(cause error) error { return &url.Error{Op: "Get", URL: "https://one.example.net/", Err: cause} }
	for says, cause := range map[string]error{
		"This server can’t find deb.example.net.":                   &net.DNSError{Name: "deb.example.net", IsNotFound: true},
		"deb.example.net has a certificate":                         &tls.CertificateVerificationError{Err: errors.New("it has expired")},
		"deb.example.net refused the connection.":                   &net.OpError{Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)},
		"There is no way from this server to deb.example.net.":      &net.OpError{Err: os.NewSyscallError("connect", syscall.EHOSTUNREACH)},
		"There is no way from this server to deb.example.net. (Get": &net.OpError{Err: os.NewSyscallError("connect", syscall.ENETUNREACH)},
		"deb.example.net does not answer.":                          os.ErrDeadlineExceeded,
		"Nothing could be fetched from deb.example.net.":            errors.New("something else"),
	} {
		err := fetch.Explain(t.Context(), "deb.example.net", of(cause))
		check.Fails(t, err, says)
		check.True(t, "the log has the cause", errors.Is(err, cause))
	}
}

func TestItIsSaidWhoARedirectHasLedTo(t *testing.T) {
	t.Parallel()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(gone.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
	}))
	t.Cleanup(server.Close)
	_, err := fetch.New(true).Size(t.Context(), server.URL)
	check.Fails(t, err, "localhost refused the connection.")
}
