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

package networkboot

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/gonetboot/netboot/services/listeners"
)

// httpPlan is a port at which machines have HTTP for themselves. The pages can be such then that
// nobody reaches them but over HTTPS, which the iPXE for a BIOS does not have.
type httpPlan struct{ addr string }

func (p httpPlan) open(ctx context.Context, s *Service) (listeners.Service, error) {
	return serve(ctx, s.o.HTTP(), p.addr, httpName)
}

// serve has a server listen somewhere, with TLS if it is set up for that. What comes there can be
// told by its name.
func serve(ctx context.Context, server *http.Server, addr, name string) (listeners.Service, error) {
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	server.BaseContext = func(net.Listener) context.Context { return context.WithValue(context.Background(), cameTo{}, name) }
	one := &httpService{server: server, listener: listener}
	server.ConnState = one.follow
	go func() { // It ends with the listener.
		if server.TLSConfig != nil {
			_ = server.ServeTLS(listener, "", "")
			return
		}
		_ = server.Serve(listener)
	}()
	return one, nil
}

// cameTo is there in the context of a request that came to one of them, and not to where the web
// interface has plain HTTP.
type cameTo struct{}

type httpService struct {
	server   *http.Server
	listener net.Listener
	busy     sync.Map // each connection on which something is being answered
}

func (h *httpService) follow(conn net.Conn, is http.ConnState) {
	if is == http.StateActive {
		h.busy.Store(conn, nil)
	} else {
		h.busy.Delete(conn)
	}
}

func (h *httpService) Addrs() []netip.AddrPort {
	return []netip.AddrPort{h.listener.Addr().(*net.TCPAddr).AddrPort()} //nolint:forcetypeassert // it was asked for one
}

func (h *httpService) Close() { _ = h.listener.Close() }

// Wait first gives all that is being answered a moment to end. Over HTTP/2 a server says that it
// goes before it does, and to WebKit on Linux an answer that has not come by then is lost: that to
// whoever has just turned HTTPS off, for one.
func (h *httpService) Wait(ctx context.Context) {
	const moment, pause = time.Second, 5 * time.Millisecond
	for until := time.Now().Add(moment); h.answering() && time.Now().Before(until) && ctx.Err() == nil; {
		time.Sleep(pause)
	}
	if h.server.Shutdown(ctx) != nil {
		_ = h.server.Close()
	}
}

func (h *httpService) answering() bool {
	for range h.busy.Range {
		return true
	}
	return false
}
