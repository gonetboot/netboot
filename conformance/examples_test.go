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

//go:build conformance

package conformance

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gonetboot/netboot/testsupport/certs"
)

// proxied is the name that each of the examples has for what people open.
const proxied = "netboot.example.com"

// forContainers is the server for the computer that containers run on, which on a Mac is another.
var forContainers = sync.OnceValues(func() (string, error) {
	arch, err := exec.Command("docker", "version", "--format", "{{.Server.Arch}}").Output()
	if err != nil {
		return "", err
	}
	file := filepath.Join(scratch, "netboot-for-containers")
	return file, build(file, "linux", strings.TrimSpace(string(arch)), "./testsupport/server")
})

// TestProxies puts each proxy that there is an example for in front of a server, with the example
// as it is, and in the steps that the guide has.
func TestProxies(t *testing.T) {
	for _, name := range []string{"haproxy", "nginx", "caddy", "apache", "traefik"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, trusted := inFront(t, name)
			who := map[string]string{"username": "alice", "password": "correct horse battery"}

			// While the pages are where they are at first.
			first := c.browser(t, "http://"+proxied+":8080", nil)
			first.waits(t)
			first.asks(t, http.StatusCreated, "POST", "/auth/setup", who)
			first.asks(t, http.StatusOK, "PATCH", "/settings/network-boot", map[string]string{"http_addr": ":80"})
			first.asks(t, http.StatusOK, "PATCH", "/settings/general", map[string]string{"trusted_proxies": "127.0.0.1"})
			c.run(t, "sh", "-c", "kill $(cat /tmp/pid)")
			c.serves(t, "127.0.0.1:8080")

			b := c.browser(t, "https://"+proxied, trusted)
			b.waits(t)
			if res, err := first.Get(first.site + "/health"); err == nil {
				_ = res.Body.Close()
				t.Error("somebody gets past it")
			}
			// A server that is not told for which name somebody asks, and that they came over HTTPS,
			// takes this for the page of another site.
			b.forged = "203.0.113.7"
			b.asks(t, http.StatusOK, "POST", "/auth/sign-in", who)
			b.asks(t, http.StatusOK, "PATCH", "/settings/general", map[string]string{"log_level": "debug"})
			if len(b.cookies) != 1 || b.cookies[0].Name != "__Host-netboot_session" || !b.cookies[0].Secure {
				t.Errorf("the session is in %v", b.cookies)
			}
			var all struct {
				Items []struct {
					Address string
					Current bool
				}
			}
			if err := json.Unmarshal(b.asks(t, http.StatusOK, "GET", "/sessions", nil), &all); err != nil {
				t.Fatal(err)
			}
			for _, one := range all.Items {
				if ip := net.ParseIP(one.Address); one.Current && (ip == nil || ip.IsLoopback() || one.Address == b.forged) {
					t.Errorf("whoever signed in is said to be at %q", one.Address)
				}
			}
			b.origin = "https://elsewhere.example.com"
			b.asks(t, http.StatusForbidden, "PATCH", "/settings/general", map[string]string{"log_level": "info"})
			b.origin = b.site

			// Port 80 is for machines, and has nothing else. Whoever opens it in a browser is sent on.
			b.asks(t, http.StatusOK, "PATCH", "/settings/network-boot", map[string]string{"pages_url": b.site})
			got := b.sends(t, "GET", "http://"+proxied+"/machines", nil, "Accept", "text/html,*/*;q=0.8")
			if to := got.header.Get("Location"); got.status != http.StatusTemporaryRedirect || to != b.site+"/machines" {
				t.Errorf("a browser at port 80 gets %d, to %q", got.status, to)
			}
			if got = b.sends(t, "GET", b.site+"/machines", nil); got.status != http.StatusOK || got.said != aPage {
				t.Errorf("and there it gets %d: %.200s", got.status, got.said)
			}
			got = b.sends(t, "GET", "http://"+proxied+"/boot.ipxe?mac=52:54:00:12:34:56", nil, "User-Agent", "iPXE/2.0.0")
			if got.status != http.StatusOK || !strings.HasPrefix(got.said, "#!ipxe") {
				t.Errorf("a machine gets %d: %.200s", got.status, got.said)
			}
			if got = b.sends(t, "GET", "http://"+proxied+"/api/v1/auth", nil); got.status != http.StatusNotFound {
				t.Errorf("a machine could ask for more than its own: %d", got.status)
			}

			// An image is larger than a proxy lets through when it is told nothing, and is on its way
			// for longer.
			enough, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			if said, err := b.uploads(t, enough, "13", &slow{left: 2 << 30, piece: 4 << 10}); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("2 GB are not let through: %s %v", said, err)
			}
			image := &slow{left: 7 << 20, piece: 10 << 10}
			said, err := b.uploads(t, t.Context(), "12", image)
			if err != nil || image.left != 0 {
				t.Errorf("an image that takes more than a minute is cut off, %d bytes before its end: %v", image.left, err)
			}
			if !strings.HasPrefix(said, "204") {
				t.Errorf("once all of it is there, the answer is %s", said)
			}
		})
	}
}

// inFront is a proxy with its example, on a computer that a server runs on as well.
func inFront(t *testing.T, name string) (c *container, trusted *x509.CertPool) {
	t.Helper()
	program, err := forContainers()
	if err != nil {
		t.Fatal(err)
	}
	image := "netboot-conformance-" + name
	if err := inProject(nil, "docker", "build", "-q", "-t", image, "--target", name, "--file", "conformance/proxies/Dockerfile", ".deploy/proxy"); err != nil {
		t.Fatal(err)
	}

	authority, key := certs.New(t, "An authority"), certs.Key(t)
	trusted = x509.NewCertPool()
	trusted.AppendCertsFromPEM([]byte(authority.PEM))
	certificate, private := authority.For(t, key, proxied), certs.Private(t, key)
	folder, at := t.TempDir(), "/etc/"+name+"/certs"
	switch name {
	case "haproxy": // which wants both in one file
		certificate += private
	case "apache":
		at = "/etc/apache2/certs"
	}
	for file, text := range map[string]string{"netboot.pem": certificate, "netboot.key": private} {
		if err := os.WriteFile(filepath.Join(folder, file), []byte(text), 0o644); err != nil { //nolint:gosec // not all of them read it as root
			t.Fatal(err)
		}
	}
	c = contained(t, []string{"443", "80", "8080"}, "--volume", folder+":"+at+":ro", "--volume", program+":/netboot:ro", image)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the end of what the server said:\n%s", last(20, c.file(t, "/tmp/log")))
		}
	})
	c.serves(t, ":8080")
	return c, trusted
}

// serves starts the server beside the proxy. What it keeps is still there the next time.
func (c *container) serves(t *testing.T, addr string) {
	t.Helper()
	said, err := exec.Command("docker", "exec", "--detach", "--env", "ADDR="+addr, "--workdir", "/tmp", c.name,
		"sh", "-c", "echo $$ > pid; exec /netboot >> log 2>&1").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, said)
	}
}

// browser is what somebody has open. It finds the name of the examples on this computer.
type browser struct {
	http.Client
	site, origin string
	forged       string // whom it says it asks for, which nobody is to believe
	cookies      []*http.Cookie
}

func (c *container) browser(t *testing.T, site string, trusted *x509.CertPool) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{site: site, origin: site}
	b.Client = http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: trusted, MinVersion: tls.VersionTLS12},
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				_, port, _ := net.SplitHostPort(address)
				return new(net.Dialer).DialContext(ctx, network, c.at[port])
			},
		},
	}
	return b
}

// waits is over once the server answers.
func (b *browser) waits(t *testing.T) {
	t.Helper()
	until(t, b.site, func() error {
		res, err := b.Get(b.site + "/health")
		if err != nil {
			return err
		}
		if _ = res.Body.Close(); res.StatusCode != http.StatusOK {
			return errors.New(res.Status)
		}
		return nil
	})
}

// answer is what comes back to a browser.
type answer struct {
	status int
	header http.Header
	said   string
}

// sends asks for something, with one more header if there is any.
func (b *browser) sends(t *testing.T, method, address string, body io.Reader, header ...string) answer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", b.origin)
	if b.forged != "" {
		req.Header.Set("X-Forwarded-For", b.forged)
	}
	if len(header) == 2 {
		req.Header.Set(header[0], header[1])
	}
	res, err := b.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	said, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if set := res.Cookies(); len(set) > 0 {
		b.cookies = set
	}
	return answer{res.StatusCode, res.Header, string(said)}
}

// asks is something of the API, which has to be answered like that.
func (b *browser) asks(t *testing.T, status int, method, path string, in any) []byte {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	got := b.sends(t, method, b.site+"/api/v1"+path, bytes.NewReader(body))
	if got.status != status {
		t.Fatalf("%s %s: %d: %.300s", method, path, got.status, got.said)
	}
	return []byte(got.said)
}

// uploads sends an image for a version of Debian, and has what the server says to it.
func (b *browser) uploads(t *testing.T, ctx context.Context, version string, image *slow) (string, error) {
	t.Helper()
	var here struct{ ID int }
	if err := json.Unmarshal(b.asks(t, http.StatusAccepted, "POST", "/media", map[string]any{
		"system": "debian", "version": version, "arch": "x86_64", "source": "upload", "from": "image.iso", "bytes": image.left,
	}), &here); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/v1/media/%d/image", b.site, here.ID), image)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = image.left
	req.Header.Set("Origin", b.origin)
	res, err := b.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	said, err := io.ReadAll(res.Body)
	return res.Status + " " + string(said), err
}

// slow is an image that comes over a slow line: a piece of it, ten times a second.
type slow struct{ left, piece int64 }

func (s *slow) Read(into []byte) (int, error) {
	if s.left == 0 {
		return 0, io.EOF
	}
	time.Sleep(100 * time.Millisecond)
	n := min(int64(len(into)), s.piece, s.left)
	s.left -= n
	return int(n), nil
}
