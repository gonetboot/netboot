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

// Package fetch gets files from elsewhere: the boot files of a system from where its makers
// publish them, and an image from an address that somebody gave.
//
// This server may stand where whoever gives an address does not, so it does not connect to
// what only it can reach. A file may take hours, but one of which nothing comes for two
// minutes is given up: what has stopped looks the same as what is slow.
package fetch

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/gonetboot/netboot/apierr"
)

const (
	connectFor = 30 * time.Second
	answerFor  = time.Minute
	silentFor  = 2 * time.Minute

	// mostRedirects is one more than the longest way that a mirror was seen to send anybody.
	mostRedirects = 5
)

// Client fetches them.
type Client struct {
	transport http.RoundTripper
	silence   time.Duration
}

// New makes one. With fromHere it also connects to the computer it runs on, for a mirror that
// is there.
func New(fromHere bool) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // it is one
	transport.DialContext = (&net.Dialer{Timeout: connectFor, Control: Guard(fromHere)}).DialContext
	transport.ResponseHeaderTimeout = answerFor
	// A file is wanted as it is. Packed on the way it has another size, and no place to go on
	// from.
	transport.DisableCompression = true
	return &Client{transport: transport, silence: silentFor}
}

// Guard refuses to connect to what an address must not lead to. It is asked about each number
// at the moment of connecting to it, so neither a redirect gets around it nor a name that
// stands for another number the second time. Private networks are where most mirrors of
// somebody's own are, and stay open.
func Guard(fromHere bool) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		switch ip := at.Addr().Unmap(); {
		case ip.IsLoopback() && !fromHere:
			return apierr.Invalid("%s is this server itself, and nothing is fetched from there.", ip)
		case ip.IsLinkLocalUnicast(), ip.IsMulticast(), ip.IsUnspecified():
			return apierr.Invalid("%s is not an address that anything is fetched from.", ip)
		}
		return nil
	}
}

// Address is one that somebody gave as it is fetched from, or what is wrong with it.
func Address(given string) (string, error) {
	given = strings.TrimSpace(given)
	at, err := url.Parse(given)
	switch {
	case given == "":
		return "", apierr.Invalid("Say where it is.")
	case err != nil, at.Scheme != "http" && at.Scheme != "https", at.Hostname() == "":
		return "", apierr.Invalid("Write the whole address, such as https://files.example.net/debian.iso.")
	case at.User != nil:
		return "", apierr.Invalid("Leave the name and the password out. Everybody who can see this page would see them.")
	}
	return given, nil
}

// Size is how large a file is, before any of it is fetched. It is 0 where the other side does
// not say: not every server answers that, and it may still have the file.
func (c *Client) Size(ctx context.Context, address string) (int64, error) {
	response, err := c.ask(ctx, http.MethodHead, address, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
		return max(response.ContentLength, 0), nil
	case http.StatusNotFound, http.StatusGone:
		return 0, refusal(response)
	default:
		return 0, nil
	}
}

// ask sends a request, and says what is wrong when nothing answers it.
func (c *Client) ask(ctx context.Context, method, address string, headers map[string]string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, http.NoBody)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Netboot")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	// Where a redirect leads is who does not answer in the end, and whom somebody has to let
	// this server through to.
	host := request.URL.Hostname()
	client := http.Client{Transport: c.transport, CheckRedirect: func(next *http.Request, before []*http.Request) error {
		first, last := before[0].URL, before[len(before)-1].URL
		if len(before) >= mostRedirects {
			return apierr.Unavailable("%s sends from one address to the next, and never to the file.", first.Hostname())
		}
		// Nothing but HTTPS vouches for a file, because none is compared with a checksum.
		if first.Scheme == "https" && next.URL.Scheme != "https" {
			return apierr.Unavailable("%s sends on to %s://%s, which is not encrypted: anybody on the way could change the file.",
				last.Hostname(), next.URL.Scheme, next.URL.Hostname())
		}
		host = next.URL.Hostname()
		return nil
	}}
	response, err := client.Do(request)
	if err != nil {
		return nil, explain(ctx, host, err)
	}
	return response, nil
}
