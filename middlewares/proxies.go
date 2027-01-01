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

package middlewares

import (
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
)

// keyPeer is where the address of the proxy a request came through is kept.
const keyPeer = "netboot.peer"

// TrustProxies takes a request that came through a trusted proxy to be from whoever that
// proxy says it is passing it on for. Any other request is from whoever sent it.
//
// Gin does this itself from a list it is given once. This one is asked for at every request,
// because it can be changed while the server runs, and Gin is told to trust nobody. It comes
// first: everything after it goes by the address it settles on.
func TrustProxies(trusted func() []netip.Prefix) gin.HandlerFunc {
	return func(c *gin.Context) {
		if peer, ok := addressIn(c.Request.RemoteAddr); ok && within(peer, trusted()) {
			if client, ok := forwardedFor(c, trusted()); ok {
				c.Set(keyPeer, peer.String())
				c.Request.RemoteAddr = net.JoinHostPort(client.String(), "0")
			}
		}
		c.Next()
	}
}

func addressIn(hostPort string) (netip.Addr, bool) {
	at, err := netip.ParseAddrPort(hostPort)
	return at.Addr().Unmap(), err == nil
}

// forwardedFor is the client that a chain of proxies names. It is read from its end, which is
// the part the nearest proxy wrote, back to the first address that is not a trusted proxy.
// What is before that, the client could have written itself.
func forwardedFor(c *gin.Context, trusted []netip.Prefix) (netip.Addr, bool) {
	header := strings.Join(c.Request.Header.Values("X-Forwarded-For"), ",")
	if header == "" {
		header = c.GetHeader("X-Real-IP")
	}
	chain := strings.Split(header, ",")
	for i, item := range slices.Backward(chain) {
		addr, err := netip.ParseAddr(strings.TrimSpace(item))
		if err != nil {
			return netip.Addr{}, false
		}
		if addr = addr.Unmap(); i == 0 || !within(addr, trusted) {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

func within(addr netip.Addr, networks []netip.Prefix) bool {
	return slices.ContainsFunc(networks, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// ViaProxy reports whether a request came through a trusted proxy, which is when what the
// proxy says about it can be believed.
func ViaProxy(c *gin.Context) bool {
	_, ok := c.Get(keyPeer)
	return ok
}

// Unheeded is a proxy that says who it passes a request on for and is not believed, because
// nobody has said that it is one of ours: its address, and who it names.
func Unheeded(c *gin.Context) (proxy, client netip.Addr, ok bool) {
	if ViaProxy(c) {
		return proxy, client, false
	}
	if client, ok = forwardedFor(c, nil); ok {
		proxy, ok = addressIn(c.Request.RemoteAddr)
	}
	return proxy, client, ok
}

// Address is where whoever asks has reached this server, such as http://10.20.0.5:8080. It is
// one that a machine can be told to come back to, for it has just been there. What a client
// was told by a proxy, only a trusted one is believed about.
//
// A port that goes without saying is left out, as browsers do, because some proxies write it.
func Address(c *gin.Context) string {
	scheme, host, port := "http://", c.Request.Host, ":80"
	if secure(c) {
		scheme, port = "https://", ":443"
	}
	if said := nearest(c, "X-Forwarded-Host"); ViaProxy(c) && isHost(said) {
		host = said
	}
	return scheme + strings.TrimSuffix(host, port)
}

// nearest is what the proxy nearest to the client says, when there are several.
func nearest(c *gin.Context, header string) string {
	said, _, _ := strings.Cut(c.GetHeader(header), ",")
	return strings.TrimSpace(said)
}

func isHost(text string) bool {
	at, err := url.Parse("http://" + text)
	return err == nil && at.Host != "" && at.Host == text
}

// Peer is what connected to this server: the proxy a request came through, or the client.
func Peer(c *gin.Context) string {
	if ViaProxy(c) {
		return c.GetString(keyPeer)
	}
	return c.RemoteIP()
}
