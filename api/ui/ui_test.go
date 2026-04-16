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

package ui_test

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/api/ui"
	"github.com/gonetboot/netboot/testsupport/check"
)

const page = `<!doctype html><script>document.documentElement.dataset.bsTheme = "dark"</script><script type="module" src="/assets/js/main-1.js"></script>`

func built() fstest.MapFS {
	return fstest.MapFS{
		"index.html":          {Data: []byte(page)},
		"favicon.svg":         {Data: []byte("<svg/>")},
		"assets/js/main-1.js": {Data: []byte("start()")},
	}
}

func ask(t *testing.T, files fs.FS, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	web, err := ui.New(files)
	check.OK(t, err)
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.NoRoute(web.Handle)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody))
	return recorder
}

func TestWhatIsServedWhere(t *testing.T) {
	t.Parallel()
	const forever, askFirst, never = "public, max-age=31536000, immutable", "no-cache", "no-store"
	for path, want := range map[string]struct {
		status int
		body   string
		cache  string
	}{
		"/":                           {200, page, never},
		"/index.html":                 {200, page, never},
		"/machines/7":                 {200, page, never},
		"/machines/web-1.example.com": {200, page, never},
		"/favicon.svg":                {200, "<svg/>", askFirst},
		"/assets/js/main-1.js":        {200, "start()", forever},
		"/assets/js/main-0.js":        {404, "", ""},
		"/assets":                     {404, "", ""},
		"/robots.txt":                 {404, "", ""},
		"/api":                        {404, "", ""},
		"/api/v1/nothing":             {404, "", ""},
	} {
		got := ask(t, built(), http.MethodGet, path)
		check.Equal(t, path+": status", got.Code, want.status)
		check.Equal(t, path+": how long it is kept", got.Header().Get("Cache-Control"), want.cache)
		if want.status == http.StatusOK {
			check.Equal(t, path+": body", got.Body.String(), want.body)
		} else {
			check.Contains(t, got.Body.String(), `"code":"not_found"`)
		}
	}
	check.Equal(t, "a page is not sent to", ask(t, built(), http.MethodPost, "/machines").Code, http.StatusNotFound)
}

// The styles that a page makes itself need what only the page has that was sent just now.
func TestEachPageHasAPassOfItsOwnForStyles(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{"index.html": {Data: []byte(`<!doctype html><meta property="csp-nonce" nonce="" /><title>Netboot</title>`)}}
	passes := map[string]bool{}
	for range 2 {
		got := ask(t, files, http.MethodGet, "/templates/3")
		_, pass, _ := strings.Cut(got.Header().Get("Content-Security-Policy"), "; style-src 'self' 'nonce-")
		pass, _, _ = strings.Cut(pass, "'; ")
		check.True(t, "nobody guesses it", len(pass) >= 26)
		check.Equal(t, "the page", got.Body.String(), `<!doctype html><meta property="csp-nonce" nonce="`+pass+`" /><title>Netboot</title>`)
		check.Lacks(t, got.Header().Get("Content-Security-Policy"), "unsafe")
		passes[pass] = true
	}
	check.Equal(t, "how many there were", len(passes), 2)
}

func TestAServerWithoutAnInterfaceSaysSo(t *testing.T) {
	t.Parallel()
	web, err := ui.New(fstest.MapFS{".gitkeep": {}})
	check.OK(t, err)
	check.True(t, "there is none", !web.Built())
	check.Equal(t, "status", ask(t, fstest.MapFS{}, http.MethodGet, "/").Code, http.StatusNotFound)
	check.Lacks(t, web.Policy(), "sha256")

	_, err = ui.New(broken{})
	check.Fails(t, err, "broken")
}

type broken struct{}

func (broken) Open(string) (fs.File, error) { return nil, errors.New("broken") }

func TestOnlyTheScriptInThePageMayRunBesideThoseServed(t *testing.T) {
	t.Parallel()
	web, err := ui.New(built())
	check.OK(t, err)
	sum := sha256.Sum256([]byte(`document.documentElement.dataset.bsTheme = "dark"`))
	check.Contains(t, web.Policy(), "script-src 'self' 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"';")
	check.Lacks(t, web.Policy(), "unsafe")
}
