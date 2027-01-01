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

package media

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
)

// toAnswer is how long an answer to an upload may take. What the server gives every answer is
// long over by the end of one.
const toAnswer = 30 * time.Second

// image is the body of a request, which can be waited for as long as something comes.
type image struct {
	io.Reader
	*http.ResponseController
	request *gin.Context
}

// StillMay is why whoever sends it may not any more.
func (i image) StillMay(ctx context.Context) error { return response.StillMay(ctx, i.request) }

// PutImage takes the image of a system that was added as one to be uploaded. The body is the
// image itself. The answer comes once all of it is here, and what is made of it then, the
// system says.
func (h *Handler) PutImage(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	if c.Request.ContentLength < 0 {
		response.Fail(c, apierr.BadRequest("This request has to say in its header how long its body is."))
		return
	}
	connection := http.NewResponseController(c.Writer)
	err := h.media.Receive(c.Request.Context(), id, c.Request.ContentLength, image{c.Request.Body, connection, c})
	_ = connection.SetWriteDeadline(time.Now().Add(toAnswer)) // What is no connection has none.
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
