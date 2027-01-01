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

// Package dhcp tells machines that boot over the network what to boot. It does so as one of
// two things. A proxy is for a network that has a DHCP server: that one gives out addresses,
// this one adds what to boot, and a machine puts the two answers together. A server is for a
// network that has none, and gives out addresses too, which it has from whoever starts it.
// Machines reach either by themselves or through a relay.
//
// A machine asks twice. First its firmware does, and is sent iPXE. Then iPXE does, and is
// sent the script that says what to boot.
package dhcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/logbook"
)

// Options is what there is to say about a server.
type Options struct {
	// Addr is where machines are heard, such as ":67".
	Addr string

	// ProxyAddr is where a proxy listens as well, such as ":4011": some firmware asks there once
	// more when another server has given it an address. It may be empty. Nobody asks a server
	// there.
	ProxyAddr string

	// ServerIP is the address that machines reach this server at. It need not be one that this
	// computer has: a container is reached at an address of its host.
	ServerIP netip.Addr

	// ScriptURL is the address of the script for iPXE, which fills in what it knows, such as
	// ${netX/mac}.
	ScriptURL string

	// Addresses gives out addresses. With it this is a server, and without it a proxy.
	Addresses Addresses

	// Asked is told of a machine whose firmware looks for something to boot, and which
	// bootloader that was sent. What the same machine asks next is not told. It may be nil.
	Asked func(ctx context.Context, mac net.HardwareAddr, bootloader string)

	// NoAddress is told of such a machine when there is no address for it. It is not answered,
	// so nothing else will tell that it is there. It may be nil.
	NoAddress func(ctx context.Context, mac net.HardwareAddr)
}

const (
	// longestPacket is what fits into one Ethernet frame, and more than any machine sends.
	longestPacket = 1500
	// atOnce is how many machines are answered at once: more than are ever switched on together,
	// and few enough that a flood of packets does not become one of questions to a database.
	atOnce = 256
	// answerFor is how long an answer can take. After that the machine has asked again.
	answerFor = 5 * time.Second
	// afterError keeps a port that cannot be read from keeping a processor busy.
	afterError = 100 * time.Millisecond
)

// Server answers machines until it is closed.
type Server struct {
	o       Options
	log     *slog.Logger
	sockets []*socket

	cut  context.CancelFunc // ends whatever is under way
	done chan struct{}      // is closed when nothing is any more
}

// Listen opens the ports, and answers from then on until Close. ctx is only for opening them.
func Listen(ctx context.Context, o Options, log *slog.Logger) (*Server, error) {
	if !o.ServerIP.Is4() || o.ServerIP.IsUnspecified() {
		// With a wrong one, all that is ever seen is a machine that finds nothing to boot.
		return nil, apierr.Invalid("DHCP needs an IPv4 address that machines can reach this server at.")
	}
	if o.ScriptURL == "" {
		return nil, errors.New("there is no script to send to iPXE")
	}
	s := &Server{o: o, log: log.With("part", "dhcp"), done: make(chan struct{})}
	addrs := []string{o.Addr}
	if o.Addresses == nil && o.ProxyAddr != "" {
		addrs = append(addrs, o.ProxyAddr)
	}
	for _, addr := range addrs {
		socket, err := listen(ctx, addr)
		if err != nil {
			s.Close()
			return nil, fmt.Errorf("listen for DHCP: %w", err)
		}
		s.sockets = append(s.sockets, socket)
	}
	s.warn()
	ctx, s.cut = context.WithCancel(context.WithoutCancel(ctx))
	go s.run(ctx)
	return s, nil
}

// warn says what does not work on this system. All that would be seen of it otherwise is a
// machine that gets no answer.
func (s *Server) warn() {
	if !s.sockets[0].knowsWay {
		s.log.Warn("this system cannot answer machines on the network they were heard on, so only one network is sure to work")
	}
	if _, err := net.InterfaceAddrs(); err != nil && s.o.Addresses != nil {
		s.log.Warn("this system does not say which addresses it has, so only machines behind a relay can be given one", "error", err)
	}
}

// Addrs is where it listens.
func (s *Server) Addrs() []netip.AddrPort {
	var addrs []netip.AddrPort
	for _, socket := range s.sockets {
		addrs = append(addrs, socket.at)
	}
	return addrs
}

// Close lets go of the ports at once. What has not been answered by then is not: a machine
// that gets no answer asks again, and whatever listens by then answers it.
func (s *Server) Close() {
	for _, socket := range s.sockets {
		_ = socket.Close()
	}
}

// Wait closes it, and returns when nothing is under way any more, such as an address that is
// being written down. What still is when ctx is done is cut short.
func (s *Server) Wait(ctx context.Context) {
	s.Close()
	defer context.AfterFunc(ctx, s.cut)()
	<-s.done
}

func (s *Server) run(ctx context.Context) {
	var answers sync.WaitGroup
	for _, socket := range s.sockets {
		answers.Go(func() { s.accept(ctx, socket, &answers) })
	}
	answers.Wait()
	s.cut()
	close(s.done)
}

// accept takes packets until the port is let go of.
func (s *Server) accept(ctx context.Context, socket *socket, answers *sync.WaitGroup) {
	buffer := make([]byte, 1<<16) // No packet is larger. For Windows, one that does not fit is an error.
	places := make(chan struct{}, atOnce)
	for {
		n, at, err := socket.read(buffer)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			s.log.Warn("could not read a packet", "error", err)
			time.Sleep(afterError)
			continue
		}
		p, err := readPacket(buffer[:min(n, longestPacket)])
		if err != nil {
			continue
		}
		select {
		case places <- struct{}{}:
			answers.Go(func() {
				defer func() { <-places }()
				s.answer(ctx, socket, p, at)
			})
		default:
			s.log.Debug("too many machines at once", "mac", p.mac.String())
		}
	}
}

// answer answers a machine, or says nothing.
func (s *Server) answer(ctx context.Context, socket *socket, p *packet, at arrival) {
	ctx, cancel := context.WithTimeout(ctx, answerFor)
	defer cancel()

	log := s.log
	if p.wantsToBoot() {
		log = logbook.Boots(log)
	}
	log = log.With("mac", p.mac.String(), known("relay", p.relay))
	var r *reply
	if s.o.Addresses == nil {
		r = s.asProxy(log, p)
	} else {
		r = s.asServer(ctx, log, p, at)
	}
	if r == nil {
		return
	}
	to := destination(p, at.from, r.kind)
	if err := socket.send(r.bytes(), to, at.way(to, r.server)); err != nil {
		log.Warn("could not answer", "error", err)
		return
	}
	log.Info(said[r.kind], known("address", r.address), known("sent", r.file))
	if s.o.Asked != nil && p.isFirst() {
		s.o.Asked(ctx, p.mac, r.file)
	}
}

// said is what the log calls each kind of answer.
var said = map[kind]string{offer: "offered", ack: "confirmed", nak: "refused an address"}

// known is something for the log, which leaves it out when there is nothing to say.
func known[T comparable](name string, value T) slog.Attr {
	var nothing T
	if value == nothing {
		return slog.Attr{}
	}
	return slog.Any(name, value)
}

// boot tells a machine what to boot.
func (s *Server) boot(log *slog.Logger, r *reply) {
	file, sure := bootFile(r.to, s.o.ScriptURL)
	if !sure {
		number, _ := r.to.architecture()
		log.Warn("it is not known what a machine can run", known("architecture", number), "sent", file)
	}
	r.file = file
}
