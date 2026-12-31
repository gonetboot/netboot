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

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gonetboot/netboot/testsupport/check"
)

// quick is the tool, which waits no longer than a test can.
func quick(out io.Writer) *fetcher {
	f := tool()
	f.out, f.attempts, f.pause, f.silence = out, 5, time.Millisecond, 10*time.Second
	return f
}

// image is a file as large as makes it come in several parts.
var image = bytes.Repeat([]byte("0123456789abcdef"), 1<<17)

// inTurn answers each request with the next of these, and the last of them from then on. It
// keeps which part of the file each was for.
func inTurn(answers ...http.HandlerFunc) (answer http.HandlerFunc, asked *[]string) {
	asked = &[]string{}
	return func(w http.ResponseWriter, r *http.Request) {
		n := len(*asked)
		*asked = append(*asked, strings.TrimSpace(r.Method+" "+r.Header.Get("Range")))
		answers[min(n, len(answers)-1)](w, r)
	}, asked
}

func server(t *testing.T, answers ...http.HandlerFunc) (url string, asked *[]string) {
	t.Helper()
	answer, asked := inTurn(answers...)
	s := httptest.NewServer(answer)
	t.Cleanup(s.Close)
	return s.URL + "/sources/install.wim", asked
}

// whole is an answer with all of the file, or the part that is asked for if it is the same.
func whole(content []byte, mark string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if mark != "" {
			w.Header().Set("ETag", mark)
		}
		http.ServeContent(w, r, "install.wim", time.Time{}, bytes.NewReader(content))
	}
}

// broken is one that breaks off after some bytes.
func broken(content []byte, mark string, after int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", mark)
		w.Header().Set("Content-Length", fmt.Sprint(len(content)))
		_, _ = w.Write(content[:after])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

func TestAFileIsFetched(t *testing.T) {
	t.Parallel()
	other := bytes.ToUpper(image)
	half := len(image) / 2
	rest := fmt.Sprintf("GET bytes=%d-", half)
	for of, one := range map[string]struct {
		answers []http.HandlerFunc
		asked   []string
		is      []byte
	}{
		"in one go":                       {[]http.HandlerFunc{whole(image, `"1"`)}, []string{"GET"}, image},
		"with a break":                    {[]http.HandlerFunc{broken(image, `"1"`, half), whole(image, `"1"`)}, []string{"GET", rest}, image},
		"that is another after the break": {[]http.HandlerFunc{broken(image, `"1"`, half), whole(other, `"2"`)}, []string{"GET", rest}, other},
		"that nothing tells apart":        {[]http.HandlerFunc{broken(image, "", half), whole(image, "")}, []string{"GET", "GET"}, image},
		"from what sends no parts": {
			[]http.HandlerFunc{broken(image, `"1"`, half), func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(image) }},
			[]string{"GET", rest}, image,
		},
		"that broke off at its very end": {
			[]http.HandlerFunc{func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("ETag", `"1"`)
				_, _ = w.Write(image) // Without saying how long it is.
				w.(http.Flusher).Flush()
				panic(http.ErrAbortHandler)
			}, whole(image, `"1"`)},
			[]string{"GET", fmt.Sprintf("GET bytes=%d-", len(image))}, image,
		},
		"after errors": {[]http.HandlerFunc{status(502), status(503), whole(image, "")}, []string{"GET", "GET", "GET"}, image},
		"after errors in the middle": {
			[]http.HandlerFunc{broken(image, `"1"`, half), status(503), whole(image, `"1"`)}, []string{"GET", rest, rest}, image,
		},
		"with nothing in it": {[]http.HandlerFunc{whole(nil, "")}, []string{"GET"}, nil},
	} {
		url, asked := server(t, one.answers...)
		to := filepath.Join(t.TempDir(), "install.wim")
		check.OK(t, os.WriteFile(to, append(bytes.Clone(image), "left over"...), 0o600)) // of another time
		var said strings.Builder
		check.Equal(t, of+" ends with", quick(&said).run([]string{"get", url, to}), done)
		check.Equal(t, of+" asks for", *asked, one.asked)
		got, err := os.ReadFile(to)
		check.OK(t, err)
		check.True(t, of+" is what the server has", bytes.Equal(got, one.is))
	}
}

func TestItSaysHowFarItIs(t *testing.T) {
	t.Parallel()
	url, _ := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(image)))
		for part := range 4 {
			_, _ = w.Write(image[part*len(image)/4 : (part+1)*len(image)/4])
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
	})
	var said strings.Builder
	check.Equal(t, "how it ends", quick(&said).run([]string{"get", url + "?token=T0KEN", filepath.Join(t.TempDir(), "here.wim")}), done)
	lines := strings.Split(strings.TrimSpace(said.String()), "\n")
	check.True(t, "it says so more than once, and not all the time", len(lines) > 1 && len(lines) <= 20)
	check.Equal(t, "the last it says", lines[len(lines)-1], "netboot-fetch: here.wim: 100%")
	check.Lacks(t, said.String(), "T0KEN")
}

func TestWhatIsNotThereIsSaidAtOnce(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"get", "", filepath.Join(t.TempDir(), "file")}, {"post", ""}} {
		url, asked := server(t, status(http.StatusNotFound))
		args[1] = url
		var said strings.Builder
		check.Equal(t, "how it ends", quick(&said).run(args), missing)
		check.Equal(t, "how often it asks", len(*asked), 1)
		check.Equal(t, "what it says", said.String(), "netboot-fetch: there is nothing at that address.\n")
	}
}

func TestItSaysWhoItIs(t *testing.T) {
	t.Parallel()
	url, _ := server(t, func(w http.ResponseWriter, r *http.Request) {
		check.Equal(t, "what the server knows it by", r.Header.Get("User-Agent"), "netboot-fetch")
		w.WriteHeader(http.StatusNoContent)
	})
	check.Equal(t, "how it ends", quick(io.Discard).run([]string{"post", url}), done)
}

func TestTheServerIsToldSomething(t *testing.T) {
	t.Parallel()
	url, asked := server(t, status(500), status(204))
	check.Equal(t, "how it ends", quick(io.Discard).run([]string{"post", url}), done)
	check.Equal(t, "what it sends", *asked, []string{"POST", "POST"})
}

func TestAnArchiveIsUnpacked(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	var packed bytes.Buffer
	to := zip.NewWriter(&packed)
	for name, body := range map[string]string{"INF/card.inf": "a card", "System32/deep/er/card.sys": "its program", "INF/known.inf": "another"} {
		_, err := check.Must[io.Writer](t)(to.Create(name)).Write([]byte(body))
		check.OK(t, err)
	}
	check.OK(t, to.Close())
	archive := filepath.Join(t.TempDir(), "drivers.zip")
	check.OK(t, os.WriteFile(archive, packed.Bytes(), 0o600))
	check.OK(t, os.MkdirAll(filepath.Join(folder, "INF"), 0o750))
	check.OK(t, os.WriteFile(filepath.Join(folder, "INF", "known.inf"), []byte("its own"), 0o400))

	var said strings.Builder
	check.Equal(t, "how it ends", quick(&said).run([]string{"unpack", archive, folder}), done)
	check.Equal(t, "what it says", said.String(), "")
	for name, want := range map[string]string{"INF/card.inf": "a card", "System32/deep/er/card.sys": "its program", "INF/known.inf": "its own"} {
		check.Equal(t, name, string(check.Must[[]byte](t)(os.ReadFile(filepath.Join(folder, filepath.FromSlash(name))))), want)
	}

	// What cannot be unpacked is no better the next time.
	check.Equal(t, "one that is not there", quick(&said).run([]string{"unpack", archive + "x", folder}), failed)
	check.OK(t, os.WriteFile(archive, bytes.Replace(packed.Bytes(), []byte("PK\x03\x04"), []byte("PK\x03\x05"), 1), 0o600))
	check.Equal(t, "one that is broken", quick(&said).run([]string{"unpack", archive, folder + "-2"}), failed)
	check.OK(t, os.WriteFile(archive, packed.Bytes(), 0o600))
	check.OK(t, os.WriteFile(folder+"-3", nil, 0o600))
	check.Equal(t, "into what is no folder", quick(&said).run([]string{"unpack", archive, folder + "-3"}), failed)
	check.Lacks(t, said.String(), "Trying again")
}

func TestItGivesUpInTheEnd(t *testing.T) {
	t.Parallel()
	url, asked := server(t, status(500))
	var said strings.Builder
	check.Equal(t, "how it ends", quick(&said).run([]string{"post", url}), failed)
	check.Equal(t, "how often it asks", len(*asked), 5)
	check.Equal(t, "what it says", said.String(), "netboot-fetch: the server answered 500 Internal Server Error. Trying again every 1ms.\n"+
		"netboot-fetch: the server answered 500 Internal Server Error.\n")

	check.Equal(t, "with an address that is none", quick(io.Discard).run([]string{"post", "http://[::1"}), failed)
}

// The clock is a simulated one, since a busy computer can be silent for a while too.
func TestAServerThatFallsSilentIsAskedAgain(t *testing.T) {
	t.Parallel()
	to := filepath.Join(t.TempDir(), "file")
	synctest.Test(t, func(t *testing.T) {
		answer, asked := inTurn(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("ETag", `"1"`)
			w.Header().Set("Content-Length", fmt.Sprint(len(image)))
			_, _ = w.Write(image[:1024])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}, whole(image, `"1"`))
		var said strings.Builder
		f := tool()
		f.out, f.client = &said, httptest.NewTestServer(t, answer).Client()
		began := time.Now()
		check.Equal(t, "how it ends", f.run([]string{"get", "http://10.20.0.5/install.wim", to}), done)
		check.Equal(t, "what it asks", *asked, []string{"GET", "GET bytes=1024-"})
		check.Contains(t, said.String(), "netboot-fetch: nothing has come for 2m0s. Trying again every 5s.\n")
		check.Equal(t, "how long it took", time.Since(began), f.silence+f.pause)

		// Or one that has not even begun to answer.
		answer, _ = inTurn(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, status(204))
		f.client = httptest.NewTestServer(t, answer).Client()
		said.Reset()
		began = time.Now()
		check.Equal(t, "how it ends", f.run([]string{"post", "http://10.20.0.5/installed"}), done)
		check.Equal(t, "what it says", said.String(), "netboot-fetch: nothing has come for 2m0s. Trying again every 5s.\n")
		check.Equal(t, "how long it took", time.Since(began), f.silence+f.pause)
	})
}

// unreachable is a network that cannot be reached at first, in the words of Windows.
type unreachable struct{ times int }

func (u *unreachable) RoundTrip(*http.Request) (*http.Response, error) {
	if u.times--; u.times >= 0 {
		return nil, errors.New("connectex: A socket operation was attempted to an unreachable network.")
	}
	return &http.Response{Status: "502 Bad Gateway", StatusCode: http.StatusBadGateway, Header: http.Header{}, Body: http.NoBody}, nil
}

func TestItSaysOnceWhatIsWrong(t *testing.T) {
	t.Parallel()
	var said strings.Builder
	f := quick(&said)
	f.client = &http.Client{Transport: &unreachable{times: 3}}
	check.Equal(t, "how it ends", f.run([]string{"post", "http://10.20.0.5/install/T0KEN/done"}), failed)
	// The address is not in it, because of the token.
	check.Equal(t, "what it says", said.String(),
		"netboot-fetch: connectex: A socket operation was attempted to an unreachable network. Trying again every 1ms.\n"+
			"netboot-fetch: the server answered 502 Bad Gateway. Trying again every 1ms.\n"+
			"netboot-fetch: the server answered 502 Bad Gateway.\n")
}

// slow sends a part of a file now and then.
type slow struct {
	every time.Duration
	parts int
}

func (s slow) RoundTrip(r *http.Request) (*http.Response, error) {
	from, to := io.Pipe()
	go func() {
		defer func() { _ = to.Close() }()
		for range s.parts {
			select {
			case <-r.Context().Done():
				_ = to.CloseWithError(r.Context().Err())
			case <-time.After(s.every):
				_, _ = to.Write([]byte("part "))
			}
		}
	}()
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: from, ContentLength: -1}, nil
}

func TestASlowServerIsWaitedForAsLongAsSomethingComes(t *testing.T) {
	t.Parallel()
	to := filepath.Join(t.TempDir(), "file")
	synctest.Test(t, func(t *testing.T) {
		var said strings.Builder
		f := tool()
		f.out, f.client = &said, &http.Client{Transport: slow{every: f.silence - time.Second, parts: 5}}
		began := time.Now()
		check.Equal(t, "how it ends", f.run([]string{"get", "http://10.20.0.5/install.wim", to}), done)
		check.Equal(t, "what it says", said.String(), "")
		check.Equal(t, "how long it took", time.Since(began), 5*(f.silence-time.Second))
	})
	check.Equal(t, "what has come", string(check.Must[[]byte](t)(os.ReadFile(to))), strings.Repeat("part ", 5))
}

func TestADiskThatTakesNothingIsNotTriedAgain(t *testing.T) {
	t.Parallel()
	url, asked := server(t, whole(image, ""))
	check.Equal(t, "how it ends", quick(io.Discard).run([]string{"get", url, t.TempDir()}), failed)
	check.Equal(t, "how often it asks", len(*asked), 1)
}

func TestItSaysHowItIsCalled(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"get", "http://a"}, {"post"}, {"put", "http://a"}} {
		var said strings.Builder
		check.Equal(t, "how it ends", quick(&said).run(args), failed)
		check.Equal(t, "what it says", said.String(), "netboot-fetch get URL FILE | netboot-fetch post URL | netboot-fetch unpack ARCHIVE FOLDER\n")
	}
}
