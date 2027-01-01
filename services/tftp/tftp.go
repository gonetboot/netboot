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

// Package tftp sends the files of one directory to machines that are booting. All that their
// firmware can do is to fetch one program over TFTP, and that program fetches the rest over
// HTTP. So this sends about a megabyte to each, takes nothing from anybody, and has nothing to
// set but where it listens and what it sends.
package tftp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// Options is what there is to say about a server.
type Options struct {
	// Addr is where it listens, such as ":69".
	Addr string

	// Dir is the directory whose files it sends, which has to be there. Nothing outside of it
	// is sent, not even through a link.
	Dir string

	// MayAsk says of the address of a client whether it is sent anything. It is asked by many at
	// once, and may be nil for everybody.
	MayAsk func(netip.Addr) bool

	// Ended is told what became of each file that was asked for, by many at once. A transfer is
	// under way until it returns, which it has a few seconds for even when the server is told to
	// stop. It may be nil.
	Ended func(context.Context, Transfer)
}

// Transfer is what became of a file that was asked for.
type Transfer struct {
	// File is its path in the directory. The client wrote it, so it can be anything when there
	// is no such file.
	File    string
	Client  netip.AddrPort
	Outcome Outcome
	Err     error // Why it failed or is missing.
	Size    int64
	Sent    int64 // What the client has acknowledged.
	Took    time.Duration
}

// Outcome is how a transfer ended.
type Outcome string

// The outcomes. Cancelled is the client's choice, and no fault: firmware often asks for a
// file only to be told its size.
const (
	Complete  Outcome = "complete"
	Cancelled Outcome = "cancelled"
	Failed    Outcome = "failed"
	Missing   Outcome = "missing"
)

const (
	// longestRequest is more than any request needs. What is longer is cut off, and refused.
	longestRequest = 2048
	// afterError keeps a port that cannot be read from keeping a processor busy.
	afterError = 100 * time.Millisecond
	// tellFor is how long Ended gets.
	tellFor = 5 * time.Second
)

var (
	errNotAFile = errors.New("it is not a file")
	errStopped  = errors.New("the server stopped")
)

// Server sends files until it is closed.
type Server struct {
	log    *slog.Logger
	socket *socket
	root   *os.Root
	mayAsk func(netip.Addr) bool
	ended  func(context.Context, Transfer)
	limits limits

	cut  context.CancelCauseFunc // ends every transfer
	done chan struct{}           // is closed after the last of them
}

// Listen opens the port, and answers from then on until Close. ctx is only for opening it.
func Listen(ctx context.Context, o Options, log *slog.Logger) (*Server, error) {
	root, err := os.OpenRoot(o.Dir)
	if err != nil {
		return nil, fmt.Errorf("open the directory that TFTP sends: %w", err)
	}
	socket, err := listen(ctx, o.Addr)
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("listen for TFTP: %w", err)
	}

	ctx, cut := context.WithCancelCause(context.WithoutCancel(ctx))
	s := &Server{
		log:    log.With("part", "tftp"),
		socket: socket,
		root:   root,
		mayAsk: o.MayAsk,
		ended:  o.Ended,
		limits: limits{clients: map[netip.Addr]int{}},
		cut:    cut,
		done:   make(chan struct{}),
	}
	if !socket.tells && socket.at.Addr().IsUnspecified() {
		s.log.Info("this system does not say which of its addresses a machine asked: if it has several, listen on one")
	}
	go s.run(ctx)
	return s, nil
}

// Addrs is where it listens.
func (s *Server) Addrs() []netip.AddrPort { return []netip.AddrPort{s.socket.at} }

// Close lets go of the port at once. Transfers that are under way go on.
func (s *Server) Close() { _ = s.socket.conn.Close() }

// Wait closes it, and returns when nothing is under way any more. What still is when ctx is
// done is cut short. Those clients are told nothing: they ask again, and whatever listens by
// then sends them the file.
func (s *Server) Wait(ctx context.Context) {
	s.Close()
	defer context.AfterFunc(ctx, func() { s.cut(errStopped) })()
	<-s.done
}

func (s *Server) run(ctx context.Context) {
	var transfers sync.WaitGroup
	s.accept(ctx, &transfers)
	transfers.Wait()
	s.cut(nil)
	_ = s.root.Close()
	close(s.done)
}

// accept takes requests until the port is let go of.
func (s *Server) accept(ctx context.Context, transfers *sync.WaitGroup) {
	buffer := make([]byte, 1<<16) // No packet is larger. For Windows, one that does not fit is an error.
	for {
		n, client, asked, err := s.socket.read(buffer)
		switch {
		case errors.Is(err, net.ErrClosed):
			return
		case err != nil:
			s.log.Warn("could not read a request", "error", err)
			time.Sleep(afterError)
			continue
		case n < 2: // Not even enough to say what it is.
			continue
		case !s.limits.take(client.Addr()):
			// Firmware asks again. Whoever floods this gets nothing sent to anybody.
			s.log.Debug("too many transfers at once", "peer", client)
			continue
		}
		packet := bytes.Clone(buffer[:min(n, longestRequest)])
		transfers.Go(func() {
			defer s.limits.giveBack(client.Addr())
			s.answer(ctx, packet, client, asked)
		})
	}
}

// answer deals with a request, and tells what became of it if it was for a file.
func (s *Server) answer(ctx context.Context, packet []byte, client netip.AddrPort, asked netip.Addr) {
	conn, err := dial(ctx, asked, client)
	if err != nil {
		s.log.Warn("could not answer a request", "peer", client, "error", err)
		return
	}
	defer func() { _ = conn.Close() }()

	r, code, err := wanted(packet)
	if err == nil && s.mayAsk != nil && !s.mayAsk(client.Addr()) {
		code, err = codeAccess, errors.New("this server sends nothing to this address")
	}
	if err != nil {
		s.log.Warn("refused a request", "peer", client, "error", err)
		_, _ = conn.Write(errorPacket(code, err.Error()))
		return
	}
	t := s.transfer(ctx, conn, r)
	t.Client = client
	s.note(t)
	if s.ended != nil {
		// Also of a transfer that was cut short, when ctx is done.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tellFor)
		defer cancel()
		s.ended(ctx, t)
	}
}

// wanted is the request in a packet, or what to tell its sender instead.
func wanted(packet []byte) (r request, code uint16, err error) {
	switch kind(packet) {
	case opRead:
	case opWrite:
		return request{}, codeAccess, errors.New("this server does not accept writes")
	default:
		return request{}, codeIllegal, errors.New("expected a read request")
	}
	r, err = readRequest(packet)
	if err != nil {
		return request{}, codeIllegal, err
	}
	// The other mode changes the ends of lines, and nothing that boots has any.
	if !strings.EqualFold(r.mode, "octet") {
		return request{}, codeIllegal, errors.New("only octet mode is supported")
	}
	return r, 0, nil
}

// transfer sends the file that a client asked for, if there is one.
func (s *Server) transfer(ctx context.Context, conn net.Conn, r request) Transfer {
	// Firmware writes a name with a slash in front or without, and some of it with backslashes.
	name := path.Clean("/" + strings.ReplaceAll(r.name, `\`, "/"))
	t := Transfer{File: strings.ToValidUTF8(name[1:], "\uFFFD")}

	file, size, err := s.open("." + name)
	if err != nil {
		t.Outcome, t.Err = Missing, err
		if errors.Is(err, errNotAFile) {
			_, _ = conn.Write(errorPacket(codeAccess, "that path is not allowed"))
		} else {
			_, _ = conn.Write(errorPacket(codeNotFound, "no such file"))
		}
		return t
	}
	defer func() { _ = file.Close() }()

	began := time.Now()
	t.Size = size
	t.Sent, t.Err = send(ctx, conn, r, file, size)
	t.Took = time.Since(began)
	switch {
	case t.Err == nil:
		t.Outcome = Complete
	case errors.Is(t.Err, errCancelled):
		t.Outcome, t.Err = Cancelled, nil
	default:
		t.Outcome = Failed
	}
	return t
}

// open finds a file in the directory. Anything else that is there is refused now, because it
// opens like a file and fails only when it is read.
func (s *Server) open(name string) (*os.File, int64, error) {
	file, err := s.root.Open(name)
	if err != nil {
		return nil, 0, err
	}
	about, err := file.Stat()
	if err == nil && !about.Mode().IsRegular() {
		err = errNotAFile
	}
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, about.Size(), nil
}

// optional is what machines look for beside the program that they were just sent, and do
// without. The shim, with which Secure Boot begins, asks for what would revoke a program or have
// it trust another certificate, and iPXE for a script of somebody's own. None of them is here.
var optional = []string{"revocations*.efi", "shim_certificate*.efi", "autoexec.ipxe"}

func isOptional(file string) bool {
	return slices.ContainsFunc(optional, func(name string) bool {
		is, _ := path.Match(name, path.Base(file))
		return is
	})
}

// note writes a transfer to the log.
func (s *Server) note(t Transfer) {
	log := s.log.With("file", t.File, "peer", t.Client)
	switch t.Outcome {
	case Complete:
		log.Info("served", "bytes", t.Sent, "took", t.Took.Round(time.Millisecond).String())
	case Cancelled:
		log.Debug("the client cancelled a transfer", "bytes", t.Sent)
	case Missing:
		if isOptional(t.File) {
			// There are up to five of these each time that a machine starts, and among what it was
			// sent they look like the reason why one did not.
			log.Debug("a machine asked for a file that it does not need, and that is not here")
			return
		}
		log.Info("not served", "error", t.Err)
	default:
		log.Warn("a transfer failed", "bytes", t.Sent, "error", t.Err)
	}
}
