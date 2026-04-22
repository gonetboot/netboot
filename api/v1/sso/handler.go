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

// Package sso is signing in at a provider: being sent there with OpenID Connect or SAML, and
// coming back. What answers here is only ever followed by a browser that goes from page to
// page, so all of it ends on one of this server's: where somebody wanted to go, or the sign-in
// page, which says why not.
package sso

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/ways"
)

// Handler answers for it.
type Handler struct {
	ways     *ways.Service
	accounts *accounts.Service
}

// NewHandler makes one.
func NewHandler(service *ways.Service, people *accounts.Service) *Handler {
	return &Handler{ways: service, accounts: people}
}

// What a browser is given to show that it is the one that set out. It is brought back only to
// here.
const (
	oidcCookie = "netboot_oidc"
	samlCookie = "netboot_saml"
	cookiePath = "/api/v1/sso/"
)

// signInPage is where somebody goes who did not get in.
const signInPage = "/login"

// wanted is what somebody asks for on the sign-in page along with being sent to their provider.
func wanted(c *gin.Context) ways.Back {
	return ways.Back{Next: pageOf(c.Query("next")), Remember: c.Query("remember") == "true"}
}

// pageOf is a page of this server, for whatever an address says somebody wants to go to.
// Anybody can write such an address and have others follow it. So it is looked at the way that
// browsers would read it, some of which take a backslash for a slash and leave out what they
// cannot show, and what is not surely a path of this server is none.
func pageOf(next string) string {
	const start, longest = "/", 1000
	if len(next) > longest || strings.ContainsFunc(next, func(r rune) bool { return r <= ' ' || r > '~' || r == '\\' || r == '"' }) {
		return start
	}
	at, err := url.Parse(next)
	if err != nil || at.Scheme != "" || at.Host != "" || at.User != nil {
		return start
	}
	path := at.Path // without its escapes
	odd := func(r rune) bool { return r < ' ' || r == 0x7f || r == '\\' }
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "//") || strings.Contains(path+"/", "/../") || strings.ContainsFunc(path, odd) {
		return start
	}
	if strings.HasPrefix(path, "/api/") { // which is no page
		return start
	}
	return at.String()
}

// elsewhere sends a browser on that has reached this server at another address than the one that
// people are sent back to, and reports whether it did. What it is given to show it would not
// bring back there. It is done once: where a proxy has this server see another address than
// browsers do, there is no end to it otherwise.
func (h *Handler) elsewhere(c *gin.Context, source models.Source) bool {
	const been = "here"
	at := h.ways.SentBackTo(source)
	if at == "" || strings.EqualFold(at, middlewares.Address(c)) || c.Query(been) != "" {
		return false
	}
	back := wanted(c)
	query := url.Values{"next": {back.Next}, been: {"true"}}
	if back.Remember {
		query.Set("remember", "true")
	}
	c.Redirect(http.StatusSeeOther, at+c.Request.URL.Path+"?"+query.Encode())
	return true
}

// letIn signs somebody in whom their provider has vouched for, and brings them to where they
// wanted to go.
func (h *Handler) letIn(c *gin.Context, who accounts.Outsider, back ways.Back) {
	signed, err := h.accounts.LetIn(c.Request.Context(), who, back.Remember, accounts.Client{Address: c.ClientIP(), Browser: c.Request.UserAgent()})
	if err != nil {
		h.refuse(c, back, err)
		return
	}
	middlewares.SetSession(c, signed)
	c.Redirect(http.StatusSeeOther, back.Next)
}

// refuse brings somebody back to the sign-in page, which says why they are there again.
func (h *Handler) refuse(c *gin.Context, back ways.Back, err error) {
	why := response.Reason(c, err)
	if text, err := h.ways.SealRefusal(ways.Refusal{Code: why.Code, Message: why.Message}); err == nil {
		middlewares.SetRefusal(c, text)
	}
	to := signInPage
	if back.Next != "" && back.Next != "/" {
		to += "?" + url.Values{"next": {back.Next}}.Encode()
	}
	c.Redirect(http.StatusSeeOther, to)
}
