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

package sso

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/ways"
)

// largestForm is more than services/signin/saml takes of an answer.
const largestForm = 1 << 20

// PostSAMLCallback takes the answer of the SAML provider, which its page has the browser post.
//
// The browser shows nothing of this server with that, as with anything that another site has it
// post. So whoever comes could be anybody who was made to post the answer of somebody else, and
// nobody is signed in yet. They are sent on to where the browser shows who it is.
func (h *Handler) PostSAMLCallback(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, largestForm)
	if err := c.Request.ParseForm(); err != nil {
		h.refuse(c, ways.Back{}, apierr.BadRequest("What your provider sent along can’t be read. Start again.").Because(err))
		return
	}
	ticket, back, err := h.ways.AnswerSAML(c.Request.Context(), c.ClientIP(), c.Request.PostForm)
	if err != nil {
		h.refuse(c, back, err)
		return
	}
	c.Redirect(http.StatusSeeOther, "/api/v1/sso/saml/finish?"+url.Values{"ticket": {ticket}}.Encode())
}
