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

// Package ldapserver is a directory for tests. It speaks as much LDAP as signing people in
// takes, and it does so by hand, so that it does not share the mistakes of the library that
// it is there to test.
package ldapserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Entry is a person in the directory, or an account that looks people up.
type Entry struct {
	DN       string
	Password string // nothing for one that nobody can bind as

	Attributes map[string][]string
	// Hidden ones are only handed out to whoever asks for them by name.
	Hidden map[string][]string
}

// Result is how a request ends.
type Result struct {
	Code    int
	Message string
}

// The results that are used here.
const (
	success            = 0
	operationsError    = 1
	protocolError      = 2
	sizeLimitExceeded  = 4
	noSuchObject       = 32
	invalidCredentials = 49
)

// Config is what a directory is like.
type Config struct {
	Entries []Entry

	Encrypted    bool // from the beginning, as at an address with ldaps://
	StartTLS     bool // when it is asked to
	AnybodyLooks bool // whether people can be looked up without a bind account

	// Instead has a request end in another way than it would, if it says so. A request is
	// written as Asked has it.
	Instead func(request string) (Result, bool)
}

// Server is a directory on 127.0.0.1.
type Server struct {
	config  Config
	address string
	tls     *httptest.Server // whose certificate it borrows

	mu    sync.Mutex
	asked []string
}

// Start has a directory answer until the test is over.
func Start(t testing.TB, config Config) *Server {
	t.Helper()
	s := &Server{config: config, tls: httptest.NewTLSServer(nil)}
	s.tls.Close()
	s.address = listen(t, s.serve)
	return s
}

// Say has whoever connects be told one thing after the other, one for each of their messages,
// and that there is nothing more to come. Where nil stands, it says nothing from then on.
func Say(t testing.TB, answers ...[]byte) (address string) {
	t.Helper()
	return "ldap://" + listen(t, say(answers))
}

func say(answers [][]byte) func(net.Conn) {
	return func(conn net.Conn) {
		for _, answer := range answers {
			if answer == nil {
				_, _ = io.Copy(io.Discard, conn)
				return
			}
			if _, err := readMessage(conn); err != nil {
				return
			}
			_, _ = conn.Write(answer)
		}
		if conn, ok := conn.(*net.TCPConn); ok { // Closed altogether, it could take back what it said.
			_ = conn.CloseWrite()
			_, _ = io.Copy(io.Discard, conn)
		}
	}
}

// Dial connects to a directory without a network. A fuzz test does that so often that it would
// use up the ports of the computer.
type Dial func(ctx context.Context, network, address string) (net.Conn, error)

// Pipe connects to this directory.
func (s *Server) Pipe() Dial { return pipe(s.serve) }

// PipeSaying connects to one that says what Say has it say.
func PipeSaying(answers ...[]byte) Dial { return pipe(say(answers)) }

func pipe(serve func(net.Conn)) Dial {
	return func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			serve(server)
			_ = server.Close()
		}()
		return client, nil
	}
}

// listen serves whoever connects to an address of its own until the test is over.
func listen(t testing.TB, serve func(net.Conn)) (address string) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for LDAP: %v", err)
	}
	over, end := context.WithCancel(context.Background())
	var all sync.WaitGroup
	all.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			all.Go(func() {
				defer context.AfterFunc(over, func() { _ = conn.Close() })()
				serve(conn)
				_ = conn.Close()
			})
		}
	})
	t.Cleanup(func() {
		_ = listener.Close()
		end()
		all.Wait()
	})
	return listener.Addr().String()
}

// Address is the one to give in the settings.
func (s *Server) Address() string {
	if s.config.Encrypted {
		return "ldaps://" + s.address
	}
	return "ldap://" + s.address
}

// Authority is the certificate that vouches for the directory, in PEM. It is for 127.0.0.1.
func (s *Server) Authority() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.tls.Certificate().Raw}))
}

// Asked is what the directory was asked so far, such as "bind cn=ada,dc=example,dc=net".
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

// serve goes through what one client asks, until it leaves or says something odd.
func (s *Server) serve(conn net.Conn) {
	if s.config.Encrypted {
		conn = tls.Server(conn, s.certificate())
	}
	known := s.config.AnybodyLooks
	for {
		message, err := readMessage(conn)
		if err != nil || len(message) < 2 {
			return
		}
		id, request := message[0], message[1]
		answer := func(tag byte, result Result) {
			_, _ = conn.Write(put(sequence, put(integer, id.content), put(tag, result.parts()...)))
		}
		switch request.tag {
		case bindRequest:
			result := s.bind(request)
			known = result.Code == success || s.config.AnybodyLooks
			answer(bindResponse, result)
		case searchRequest:
			found, result := s.search(request, known)
			for _, entry := range found {
				_, _ = conn.Write(put(sequence, put(integer, id.content), entry))
			}
			answer(searchDone, result)
		case extendedRequest:
			result := s.ends("starttls", func() Result {
				if !s.config.StartTLS {
					return Result{protocolError, "unsupported extended operation"}
				}
				return Result{success, ""}
			})
			answer(extendedResponse, result)
			if result.Code == success {
				conn = tls.Server(conn, s.certificate())
			}
		default:
			return
		}
	}
}

func (s *Server) certificate() *tls.Config {
	return &tls.Config{Certificates: s.tls.TLS.Certificates, MinVersion: tls.VersionTLS12}
}

// ends writes down what was asked, and has it end as the test wants or as it would.
func (s *Server) ends(request string, would func() Result) Result {
	s.mu.Lock()
	s.asked = append(s.asked, request)
	s.mu.Unlock()
	if s.config.Instead != nil {
		if result, so := s.config.Instead(request); so {
			return result
		}
	}
	return would()
}

func (s *Server) bind(request part) Result {
	parts := request.parts() // the version, the name and the password
	if len(parts) < 3 {
		return Result{protocolError, "no bind"}
	}
	name, password := string(parts[1].content), string(parts[2].content)
	return s.ends("bind "+name, func() Result {
		// Whoever gives no password is let in as nobody, and told that it went well.
		if password == "" {
			return Result{success, ""}
		}
		for _, entry := range s.config.Entries {
			if strings.EqualFold(entry.DN, name) && entry.Password == password {
				return Result{success, ""}
			}
		}
		return Result{invalidCredentials, ""}
	})
}

func (s *Server) search(request part, known bool) (found [][]byte, result Result) {
	parts := request.parts() // base, scope, aliases, how many, how long, types only, filter, attributes
	if len(parts) < 8 {
		return nil, Result{protocolError, "no search"}
	}
	base, most, filter, wanted := string(parts[0].content), parts[3].number(), parts[6], parts[7].parts()
	result = s.ends("search "+base, func() Result {
		for i, name := range wanted {
			if slices.ContainsFunc(wanted[i+1:], func(p part) bool { return bytes.EqualFold(p.content, name.content) }) {
				return Result{protocolError, "an attribute is asked for twice"}
			}
		}
		if !known {
			return Result{operationsError, "000004DC: LdapErr: DSID-0C090A5A, comment: In order to perform this " +
				"operation a successful bind must be completed on the connection., data 0, v4563"}
		}
		there := func(e Entry) bool { return strings.HasSuffix(strings.ToLower(e.DN), strings.ToLower(base)) }
		if !slices.ContainsFunc(s.config.Entries, there) {
			return Result{noSuchObject, ""}
		}
		for _, entry := range s.config.Entries {
			if !there(entry) || !entry.matches(filter) {
				continue
			}
			if len(found) == most {
				return Result{sizeLimitExceeded, ""}
			}
			found = append(found, entry.write(wanted))
		}
		// Active Directory says where else one could look.
		found = append(found, put(searchReference, put(text, []byte("ldap://DomainDnsZones.example.net/"+base))))
		return Result{success, ""}
	})
	return found, result
}

// readMessage reads one message: its number, and what it asks.
func readMessage(conn io.Reader) ([]part, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return nil, err
	}
	length := int(header[1])
	if length >= 0x80 {
		long := make([]byte, length-0x80)
		if _, err := io.ReadFull(conn, long); err != nil {
			return nil, err
		}
		length = part{content: long}.number()
	}
	if header[0] != sequence || length > 1<<20 {
		return nil, fmt.Errorf("a message begins with %x", header)
	}
	content := make([]byte, length)
	_, err := io.ReadFull(conn, content)
	return part{content: content}.parts(), err
}
