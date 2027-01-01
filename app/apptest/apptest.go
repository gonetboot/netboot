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
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/app"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/credential"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// Version is what the server under test says it is.
const Version = "1.2.3-test"

// Fetcher is what it has for Windows PE, in place of a program that takes a while to build.
const Fetcher = "MZ, which is what a program for Windows begins with"

// built has a little of everything, whatever this copy of the project was built with.
var built = app.Built{
	Version:   Version,
	Interface: fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>Netboot</title>")}},
	WindowsPE: fstest.MapFS{"netboot-fetch-x86_64.exe": {Data: []byte(Fetcher)}},
}

// Server is one that a test started.
type Server struct {
	App *app.App
	DB  *gorm.DB
	Log *logbook.Book // which has nothing in it but what a test puts there

	// Data is its folder.
	Data string

	// Faults has its database fail. See also Client.Survive.
	Faults *testsupport.Faults

	t      testing.TB
	said   *logbook.Book
	people atomic.Int64
}

// Start starts one, with any change to what it is told.
func Start(t testing.TB, change ...func(*config.Config)) *Server {
	t.Helper()
	return StartWith(t, nil, change...)
}

// StartWith starts one that somebody has set something on before, by the names that settings have
// on a page. What is secret is not among it, because only a server can seal that.
func StartWith(t testing.TB, saved map[string]string, change ...func(*config.Config)) *Server {
	t.Helper()
	cfg := config.Config{Addr: "127.0.0.1:0", DataDir: t.TempDir()}
	for _, c := range change {
		c(&cfg)
	}
	gdb, book, said := testsupport.OpenDB(t), &logbook.Book{}, &logbook.Book{}
	seed.Settings(t, gdb, saved)
	server, err := app.New(t.Context(), cfg, built, gdb, slog.New(said.Keep(slog.NewTextHandler(io.Discard, nil))), book)
	check.OK(t, err)
	refuseGinsContext(t, gdb)
	return &Server{App: server, DB: gdb, Log: book, Data: cfg.DataDir, said: said, t: t, Faults: testsupport.FaultsIn(t, gdb)}
}

// Said is what the server has written in its log, with all that is on each line.
func (s *Server) Said() string {
	var all strings.Builder
	lines, _ := s.said.Lines(logbook.Look{Limit: 1000})
	for _, line := range lines {
		all.WriteString(line.Message + " " + line.Details + "\n")
	}
	return all.String()
}

// refuseGinsContext ends a test in which a handler hands the database what Gin gave it, in
// place of the context of the request. It passes for one, but Gin gives it to the next
// request while the database may still be looking at it, and it does not say when whoever
// asked has gone.
func refuseGinsContext(t testing.TB, gdb *gorm.DB) {
	look := func(tx *gorm.DB) {
		if tx.Statement.Context.Value(gin.ContextKey) != nil {
			t.Errorf("a handler passed c where c.Request.Context() goes, to:\n%s", debug.Stack())
		}
	}
	on := gdb.Callback()
	check.OK(t, errors.Join(
		on.Create().Before("*").Register("test:context", look),
		on.Query().Before("*").Register("test:context", look),
		on.Update().Before("*").Register("test:context", look),
		on.Delete().Before("*").Register("test:context", look),
		on.Row().Before("*").Register("test:context", look),
		on.Raw().Before("*").Register("test:context", look),
	))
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

// Somebody makes an account, as whatever else a test wants it to be. Without a password,
// because what that takes is a lot of time.
func (s *Server) Somebody(role models.Role, change ...func(*models.User)) *models.User {
	s.t.Helper()
	user := &models.User{Username: fmt.Sprintf("%s-%d", role, s.people.Add(1)), Role: role, Source: models.SourceLocal}
	for _, c := range change {
		c(user)
	}
	check.OK(s.t, s.DB.Create(user).Error)
	return user
}

// SignedIn is a browser that somebody is signed in with.
func (s *Server) SignedIn(user *models.User) *Client {
	s.t.Helper()
	cookie, digest := credential.New(credential.Session)
	check.OK(s.t, s.DB.Omit("User").Create(&models.Session{
		UserID: user.ID, Digest: digest, LastSeenAt: db.Now(), ExpiresAt: db.Now().Add(time.Hour),
	}).Error)
	return s.Client().With("Cookie", "netboot_session="+cookie)
}

// As is a browser that somebody new with this role is signed in with.
func (s *Server) As(role models.Role) *Client {
	s.t.Helper()
	return s.SignedIn(s.Somebody(role))
}

// Script is a client with an API token that has this role.
func (s *Server) Script(role models.Role) *Client {
	s.t.Helper()
	token, digest := credential.New(credential.Token)
	check.OK(s.t, s.DB.Omit("User").Create(&models.APIToken{
		UserID: s.Somebody(models.RoleAdmin).ID, Name: "a script", Digest: digest, Prefix: token[:8], Role: role,
	}).Error)
	return s.Client().With("Authorization", "Bearer "+token)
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

	t       testing.TB
	from    *Client
	cookies []*http.Cookie
}

// Cookie is the one that came with an answer, and ends the test when none did.
func (a *Answer) Cookie() *http.Cookie {
	a.t.Helper()
	if len(a.cookies) != 1 {
		a.t.Fatalf("%d cookies came with this, not one: %d %s", len(a.cookies), a.Status, a.Body)
	}
	return a.cookies[0]
}

// Browser is the client with the cookie that came with an answer, as a browser goes on.
func (a *Answer) Browser() *Client {
	a.t.Helper()
	cookie := a.Cookie()
	return a.from.With("Cookie", cookie.Name+"="+cookie.Value)
}

// Do sends a request. A body that is no text yet, and none to be read as it comes, goes as JSON.
func (c *Client) Do(method, path string, body any) *Answer {
	t := c.server.t
	t.Helper()
	var reader io.Reader = http.NoBody
	switch b := body.(type) {
	case nil:
	case io.Reader:
		reader = b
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
	return &Answer{
		Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.Bytes(),
		t: t, from: c, cookies: recorder.Result().Cookies(), //nolint:bodyclose // it is not a real one
	}
}

// Slowly is a body that comes in two parts, with something done between them.
func Slowly(body string, meanwhile func()) io.Reader {
	half := len(body) / 2
	return io.MultiReader(strings.NewReader(body[:half]), between(meanwhile), strings.NewReader(body[half:]))
}

// between is what has nothing in it to read, and does something when somebody tries.
type between func()

func (b between) Read([]byte) (int, error) {
	b()
	return 0, io.EOF
}

// Survive asks for something while the database fails, at each statement it takes in turn,
// and then for real. Each failure has to be answered as one of the server's, and nothing may
// come of it: a request that is only half done would keep the last one from working.
func (c *Client) Survive(method, path string, body any) *Answer {
	t := c.server.t
	t.Helper()
	var answer *Answer
	c.server.Faults.Each(t, func() error {
		answer = c.Do(method, path, body)
		if answer.Status == http.StatusInternalServerError {
			return testsupport.ErrDatabase
		}
		return nil
	})
	return answer
}

// Get asks for something.
func (c *Client) Get(path string) *Answer {
	c.server.t.Helper()
	return c.Do(http.MethodGet, path, nil)
}

// Post sends something.
func (c *Client) Post(path string, body any) *Answer {
	c.server.t.Helper()
	return c.Do(http.MethodPost, path, body)
}

// Patch changes something.
func (c *Client) Patch(path string, body any) *Answer {
	c.server.t.Helper()
	return c.Do(http.MethodPatch, path, body)
}

// Delete removes something.
func (c *Client) Delete(path string) *Answer {
	c.server.t.Helper()
	return c.Do(http.MethodDelete, path, nil)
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
