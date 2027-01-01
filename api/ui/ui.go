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

// Package ui serves the web interface, which is compiled into the server.
package ui

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
)

// page is the one page there is. Which of its views is shown, the address says, and the page
// works that out by itself.
const page = "index.html"

// UI is the interface.
type UI struct {
	files fs.FS
	html  []byte
}

// New takes the interface as it was built. Without a page in it, a server answers its API
// and nothing else.
func New(files fs.FS) (*UI, error) {
	html, err := fs.ReadFile(files, page)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return &UI{files: files, html: html}, nil
}

// Built reports whether there is an interface to serve.
func (u *UI) Built() bool { return len(u.html) > 0 }

var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// Policy says where a page may load anything from, which is here. The one script written into
// the page itself, which sets light or dark before anything is drawn, is allowed by what is in
// it, so that no other can be slipped in.
func (u *UI) Policy() string { return u.policy("style-src 'self'") }

func (u *UI) policy(styles string) string {
	scripts := []string{"script-src 'self'"}
	for _, script := range inlineScript.FindAllSubmatch(u.html, -1) {
		sum := sha256.Sum256(script[1])
		scripts = append(scripts, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return strings.Join([]string{
		"default-src 'self'",
		strings.Join(scripts, " "),
		styles,
		"img-src 'self' data:",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// noPage is what the addresses begin with that are for programs. None of them would know what
// to do with a page, and an installer could take it to be its answer file.
var noPage = regexp.MustCompile(`^(api|autoinstall|install)/`)

// Pages reports whether a request is answered with the page, and not with a file or a refusal.
func (u *UI) Pages(r *http.Request) bool {
	name := nameOf(r)
	return u.Built() && reads(r.Method) && !noPage.MatchString(name+"/") && (name == page || !u.has(name) && !meansAFile(name))
}

func nameOf(r *http.Request) string { return strings.TrimPrefix(path.Clean(r.URL.Path), "/") }

// Handle answers whatever address nothing else here answers: a file of the interface, or the
// page, which knows what to show at its own addresses.
func (u *UI) Handle(c *gin.Context) {
	name := nameOf(c.Request)
	switch {
	case u.Pages(c.Request):
		u.sendPage(c)

	case !u.Built(), !reads(c.Request.Method), noPage.MatchString(name + "/"):
		response.Fail(c, apierr.NotFound("There is nothing at this address."))

	case u.has(name):
		// What is in a file under assets is in its name, so it never changes under it.
		if strings.HasPrefix(name, "assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			c.Header("Cache-Control", "no-cache")
		}
		http.ServeFileFS(c.Writer, c.Request, u.files, name)

	default:
		response.Fail(c, apierr.NotFound("There is no file %s.", c.Request.URL.Path))
	}
}

// placeForPass is where the page has the pass for its styles, which it is given when it is sent.
const placeForPass = `<meta property="csp-nonce" nonce="`

// sendPage gives the page a pass that nobody can guess, for the styles that it makes itself:
// the editor of answer files brings its own and puts them into the page. Whatever somebody
// else might get into it has no pass. It is good for this one time, so the page is not kept.
func (u *UI) sendPage(c *gin.Context) {
	pass := rand.Text()
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Security-Policy", u.policy("style-src 'self' 'nonce-"+pass+"'"))
	c.Data(http.StatusOK, "text/html; charset=utf-8", bytes.Replace(u.html, []byte(placeForPass), []byte(placeForPass+pass), 1))
}

// meansAFile reports whether whoever asks for this wants a file and not a page. A browser
// with an old page open asks for that one's scripts, and would try to run the page it was
// sent in their place.
func meansAFile(name string) bool {
	return strings.HasPrefix(name+"/", "assets/") || (!strings.Contains(name, "/") && path.Ext(name) != "")
}

func reads(method string) bool { return method == http.MethodGet || method == http.MethodHead }

func (u *UI) has(name string) bool {
	info, err := fs.Stat(u.files, name)
	return err == nil && !info.IsDir()
}
