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

package middlewares_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/testsupport/check"
)

// through sends a request through some middlewares to a handler.
func through(t *testing.T, change func(*http.Request), handler gin.HandlerFunc, before ...gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(before...)
	engine.GET("/here", handler)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/here", http.NoBody)
	if change != nil {
		change(request)
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func TestWhoARequestIsFrom(t *testing.T) {
	t.Parallel()
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	for name, c := range map[string]struct {
		remote  string
		headers map[string]string
		client  string
		peer    string
		proxied bool
	}{
		"straight from a client": {"192.0.2.1:5000", nil, "192.0.2.1", "192.0.2.1", false},
		"a client that claims to be another": {
			"192.0.2.1:5000", map[string]string{"X-Forwarded-For": "198.51.100.7"}, "192.0.2.1", "192.0.2.1", false,
		},
		"through a proxy": {"10.0.0.1:5000", map[string]string{"X-Forwarded-For": "198.51.100.7"}, "198.51.100.7", "10.0.0.1", true},
		"through two": {
			"10.0.0.1:5000", map[string]string{"X-Forwarded-For": "198.51.100.7, 10.0.0.2"}, "198.51.100.7", "10.0.0.1", true,
		},
		"through one, from a client that made up another before itself": {
			"10.0.0.1:5000", map[string]string{"X-Forwarded-For": "203.0.113.9, 198.51.100.7"}, "198.51.100.7", "10.0.0.1", true,
		},
		"from a machine on the network of the proxies": {
			"10.0.0.1:5000", map[string]string{"X-Forwarded-For": "10.0.0.9"}, "10.0.0.9", "10.0.0.1", true,
		},
		"through a proxy that says it the other way": {"[::1]:5000", map[string]string{"X-Real-IP": "2001:db8::7"}, "2001:db8::7", "::1", true},
		"through a proxy that says nothing":          {"10.0.0.1:5000", nil, "10.0.0.1", "10.0.0.1", false},
		"through a proxy that says something odd": {
			"10.0.0.1:5000", map[string]string{"X-Forwarded-For": "somebody"}, "10.0.0.1", "10.0.0.1", false,
		},
	} {
		through(t, func(r *http.Request) {
			r.RemoteAddr = c.remote
			for name, value := range c.headers {
				r.Header.Set(name, value)
			}
		}, func(g *gin.Context) {
			check.Equal(t, name+": the client", g.RemoteIP(), c.client)
			check.Equal(t, name+": what connected", middlewares.Peer(g), c.peer)
			check.Equal(t, name+": came through a proxy", middlewares.ViaProxy(g), c.proxied)
		}, middlewares.TrustProxies(func() []netip.Prefix { return trusted }))
	}
}

func TestEveryRequestHasANumber(t *testing.T) {
	t.Parallel()
	send := func(id string) string {
		var log bytes.Buffer
		got := through(t, func(r *http.Request) { r.Header.Set("X-Request-ID", id) }, func(c *gin.Context) {
			response.Logger(c).Info("here")
		}, middlewares.Begin(slog.New(slog.NewTextHandler(&log, nil))))
		number := got.Header().Get("X-Request-ID")
		check.Contains(t, log.String(), "request_id="+number)
		return number
	}
	check.Equal(t, "one that came with it", send("proxy-7"), "proxy-7")
	for _, odd := range []string{"", "with a space", "with\na line", string(bytes.Repeat([]byte("x"), 200))} {
		if got := send(odd); got == odd || len(got) < 20 {
			t.Errorf("%q should have been replaced, and is %q", odd, got)
		}
	}
}

func TestRequestsAreLoggedByHowTheyWent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status int
		quiet  []string
		want   string
	}{
		"one that went well":                    {200, nil, "level=INFO msg=request"},
		"one that was refused":                  {404, nil, "level=WARN msg=request"},
		"one that failed":                       {500, nil, "level=ERROR msg=request"},
		"one of those asked over and over":      {200, []string{"/here"}, ""},
		"one of those, when something is wrong": {503, []string{"/here"}, "level=ERROR msg=request"},
	} {
		var log bytes.Buffer
		through(t, nil, func(c2 *gin.Context) { c2.Status(c.status) },
			middlewares.Begin(slog.New(slog.NewTextHandler(&log, nil))), middlewares.Log(yes, c.quiet...))
		if c.want == "" {
			check.Equal(t, name, log.String(), "")
			continue
		}
		check.Contains(t, log.String(), c.want)
		check.Contains(t, log.String(), "client=192.0.2.1")
	}

	var refused bytes.Buffer
	through(t, nil, func(c *gin.Context) { response.Fail(c, apierr.NotFound("There is no such machine.")) },
		middlewares.Begin(slog.New(slog.NewTextHandler(&refused, nil))), middlewares.Log(yes))
	check.Contains(t, refused.String(), `error="There is no such machine."`)

	var log bytes.Buffer
	through(t, func(r *http.Request) { r.Header.Set("X-Forwarded-For", "198.51.100.7") }, func(*gin.Context) {},
		middlewares.TrustProxies(func() []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")} }),
		middlewares.Begin(slog.New(slog.NewTextHandler(&log, nil))), middlewares.Log(yes))
	check.Contains(t, log.String(), "client=198.51.100.7 proxy=192.0.2.1")
}

func yes() bool { return true }
func no() bool  { return false }

// Whoever wants no requests in their log has none, whatever became of them, and still sees how each
// machine booted.
func TestWhatMachinesAskForWhileTheyBootIsAlwaysLogged(t *testing.T) {
	t.Parallel()
	const ipxe = "iPXE/2.0.0+ (gab2c3)"
	for name, c := range map[string]struct {
		path, program string
		status        int
		wanted        func() bool
		want          string // and nothing for no line at all
	}{
		"a page":                            {"/here", "Firefox", 200, yes, ""}, // for only errors are logged here
		"a page that failed":                {"/here", "Firefox", 500, yes, "level=ERROR msg=request"},
		"that, when nobody wants to know":   {"/here", "Firefox", 500, no, ""},
		"a boot script":                     {"/boot.ipxe", ipxe, 200, no, "level=INFO msg=served"},
		"an answer file":                    {"/autoinstall/T/user-data", "Cloud-Init/25", 200, no, "level=INFO msg=served"},
		"one that there is not":             {"/autoinstall/T/user-data", "Cloud-Init/25", 404, no, `level=WARN msg="not served"`},
		"a kernel, for iPXE":                {"/media/debian/linux", ipxe, 200, yes, "level=INFO msg=served"},
		"a bootloader, for the firmware":    {"/media/ipxe/snponly.efi", "UefiHttpBoot/1.0", 200, no, "level=INFO msg=served"},
		"an image, for Windows PE":          {"/media/windows/install.wim", "netboot-fetch", 500, no, `level=ERROR msg="not served"`},
		"a part of a disc, for iPXE":        {"/media/tool.iso?range", ipxe, 206, yes, ""},
		"a package, for an installer":       {"/media/rocky/a.rpm", "libdnf", 200, yes, ""},
		"one that there is not, for it too": {"/media/rocky/b.rpm", "libdnf", 404, no, ""},
	} {
		var log bytes.Buffer
		gin.SetMode(gin.TestMode)
		engine := gin.New()
		onlyErrors := slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelError}))
		engine.Use(middlewares.Begin(onlyErrors), middlewares.Log(c.wanted))
		answer := func(to *gin.Context) { to.Status(c.status) }
		engine.GET("/here", answer)
		machines := engine.Group("", middlewares.ForMachines())
		machines.GET("/boot.ipxe", answer)
		machines.GET("/autoinstall/:token/user-data", answer)
		machines.GET("/media/*path", answer)
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, c.path, http.NoBody)
		request.Header.Set("User-Agent", c.program)
		if request.URL.RawQuery == "range" {
			request.Header.Set("Range", "bytes=32768-34815")
		}
		engine.ServeHTTP(httptest.NewRecorder(), request)
		if c.want == "" {
			check.Equal(t, name, log.String(), "")
			continue
		}
		check.Contains(t, log.String(), c.want)
		check.Equal(t, name+", which part of the server it is from", strings.Contains(log.String(), " part=http "), c.path != "/here")
	}
}

// What is asked about one thing or another is one of those too, by the name of its route.
func TestWhatIsAskedOverAndOverIsNamedByItsRoute(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(middlewares.Begin(slog.New(slog.NewTextHandler(&log, nil))), middlewares.Log(yes, "/things/:id/read"))
	engine.POST("/things/:id/read", func(*gin.Context) {})
	engine.POST("/things/:id/write", func(*gin.Context) {})
	for _, path := range []string{"/things/7/read", "/things/8/write"} {
		engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, http.NoBody))
	}
	check.Lacks(t, log.String(), "/things/7")
	check.Contains(t, log.String(), "/things/8/write")
}

func TestAPanicIsAnswered(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	got := through(t, nil, func(*gin.Context) { panic("a secret") },
		middlewares.Begin(slog.New(slog.NewTextHandler(&log, nil))), middlewares.Recover())
	check.Equal(t, "status", got.Code, http.StatusInternalServerError)
	check.Lacks(t, got.Body.String(), "secret")
	check.Contains(t, log.String(), "a secret")
	check.Contains(t, log.String(), "middlewares_test.go")
}

func TestOnlyWhoMayBootIsLetThrough(t *testing.T) {
	t.Parallel()
	proxies := func() []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")} }
	machines := netip.MustParsePrefix("10.20.0.0/16")
	for name, c := range map[string]struct {
		remote, names string
		status        int
	}{
		"a machine":                         {"10.20.0.21:5000", "", http.StatusOK},
		"somebody else":                     {"10.30.0.21:5000", "", http.StatusForbidden},
		"a machine, by a proxy":             {"10.0.0.2:5000", "10.20.0.21", http.StatusOK},
		"somebody else, by a proxy":         {"10.0.0.2:5000", "10.30.0.21", http.StatusForbidden},
		"somebody who says to be a machine": {"10.30.0.21:5000", "10.20.0.21", http.StatusForbidden},
		"nobody knows who":                  {"@", "", http.StatusForbidden},
	} {
		from := func(r *http.Request) {
			r.RemoteAddr = c.remote
			if c.names != "" {
				r.Header.Set("X-Forwarded-For", c.names)
			}
		}
		served := false
		answer := through(t, from, func(c *gin.Context) { served = true }, middlewares.TrustProxies(proxies), middlewares.MayBoot(machines.Contains))
		check.Equal(t, name, answer.Code, c.status)
		check.Equal(t, name+" is served", served, c.status == http.StatusOK)
	}
}
