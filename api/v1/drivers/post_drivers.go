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

package drivers

import (
	"cmp"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/drivers"
)

const (
	silence  = 2 * time.Minute  // after which an upload is given up
	toAnswer = 30 * time.Second // What the server gives every answer is long over by the end of one.
)

// left is a driver that was not taken.
type left struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

// PostDrivers takes the drivers in some files, which are the parts of a form: archives, images of
// discs, or the files of a driver themselves.
func (h *Handler) PostDrivers(c *gin.Context) {
	if err := h.media.Store.Enough(c.Request.ContentLength); err != nil {
		response.Fail(c, err)
		return
	}
	connection := http.NewResponseController(c.Writer)
	c.Request.Body = patient{c.Request.Body, connection}
	form, err := c.Request.MultipartReader()
	if err != nil {
		response.Fail(c, apierr.BadRequest("This request has to be a form with files in it, which is called multipart/form-data."))
		return
	}
	ids, not, err := h.drivers.Receive(c.Request.Context(), func() (drivers.Part, error) {
		for {
			part, err := form.NextPart()
			switch {
			case errors.Is(err, io.EOF):
				return drivers.Part{}, cmp.Or(response.StillMay(c.Request.Context(), c), io.EOF)
			case err != nil:
				return drivers.Part{}, noForm(err)
			case part.FileName() != "":
				return drivers.Part{Name: part.FileName(), Reader: field{part}}, nil
			}
		}
	})
	_ = connection.SetWriteDeadline(time.Now().Add(toAnswer)) // What is no connection has none.
	if err != nil {
		response.Fail(c, err)
		return
	}
	all, err := h.drivers.All()
	if err != nil {
		response.Fail(c, err)
		return
	}
	answer := struct {
		Added []driver `json:"added"`
		Left  []left   `json:"left_out"`
	}{shown(slices.DeleteFunc(all, func(d drivers.Driver) bool { return !slices.Contains(ids, d.ID) })), make([]left, len(not))}
	for i, one := range not {
		answer.Left[i] = left(one)
	}
	response.Created(c, answer)
}

// field is a file in a form.
type field struct{ io.Reader }

func (f field) Read(buffer []byte) (int, error) {
	n, err := f.Reader.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		err = noForm(err)
	}
	return n, err
}

// noForm is what is wrong with a form, unless the connection is what ended it.
func noForm(err error) error {
	if e, known := errors.AsType[*apierr.Error](err); known {
		return e
	}
	return apierr.BadRequest("This is no form that can be read: %v.", err)
}

// patient is the body of a request, which is waited for as long as something comes.
type patient struct {
	io.ReadCloser
	connection *http.ResponseController
}

func (p patient) Read(buffer []byte) (int, error) {
	_ = p.connection.SetReadDeadline(time.Now().Add(silence))
	n, err := p.ReadCloser.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		err = apierr.Unavailable("The upload broke off.").Because(err)
	}
	return n, err
}
