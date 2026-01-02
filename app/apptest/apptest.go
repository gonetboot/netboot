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

// Package apptest starts the real server for a test, on a database of its own, and asks it
// things as a client would. So a test goes through the very routes and rules that are served.
package apptest

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/app"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// Version is what the server under test says it is.
const Version = "1.2.3-test"

// Server is one that a test started.
type Server struct {
	App *app.App
	DB  *gorm.DB

	t testing.TB
}

// Start starts one, with any change to what it is told.
func Start(t testing.TB, change ...func(*config.Config)) *Server {
	t.Helper()
	cfg := config.Config{Addr: "127.0.0.1:0"}
	for _, c := range change {
		c(&cfg)
	}
	gdb := testsupport.OpenDB(t)
	server, err := app.New(cfg, Version, gdb, testsupport.Logger())
	check.OK(t, err)
	return &Server{App: server, DB: gdb, t: t}
}

// Client asks a server things.
type Client struct {
	server *Server
	header http.Header
	remote string
}

// Client is one that has not said who it is.
func (s *Server) Client() *Client {
	return &Client{server: s, header: http.Header{}, remote: "192.0.2.10:40000"}
}

// With sends a header along with everything.
func (c *Client) With(name, value string) *Client {
	other := *c
	other.header = maps.Clone(c.header)
	other.header.Set(name, value)
	return &other
}

// From asks from another address.
func (c *Client) From(remote string) *Client {
	other := *c
	other.remote = remote
	return &other
}

// Answer is what came back.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte

	t testing.TB
}

// Do sends a request. A body that is not text already goes as JSON.
func (c *Client) Do(method, path string, body any) *Answer {
	t := c.server.t
	t.Helper()
	var reader io.Reader = http.NoBody
	switch b := body.(type) {
	case nil:
	case string:
		reader = bytes.NewBufferString(b)
	default:
		written, err := json.Marshal(b)
		check.OK(t, err)
		reader = bytes.NewReader(written)
	}
	request := httptest.NewRequestWithContext(t.Context(), method, path, reader)
	request.RemoteAddr = c.remote
	maps.Copy(request.Header, c.header)

	recorder := httptest.NewRecorder()
	c.server.App.ServeHTTP(recorder, request)
	return &Answer{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.Bytes(), t: t}
}

// Get asks for something.
func (c *Client) Get(path string) *Answer {
	c.server.t.Helper()
	return c.Do(http.MethodGet, path, nil)
}

// Is ends the test unless the answer has this status.
func (a *Answer) Is(status int) *Answer {
	a.t.Helper()
	if a.Status != status {
		a.t.Fatalf("the answer is %d, not %d: %s", a.Status, status, a.Body)
	}
	return a
}

// Into reads the answer.
func (a *Answer) Into(body any) {
	a.t.Helper()
	if err := json.Unmarshal(a.Body, body); err != nil {
		a.t.Fatalf("the answer cannot be read as %T: %v: %s", body, err, a.Body)
	}
}

// Read is the answer as a T.
func Read[T any](a *Answer) T {
	a.t.Helper()
	var body T
	a.Into(&body)
	return body
}
