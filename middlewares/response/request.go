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

package response

import (
	"context"
	"encoding"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

// largestBody is the most a request may carry: the longest answer file, of which JSON makes six
// bytes of one where it has to write a letter as \u003c, and some room for the rest. An image
// that is uploaded is read by its own handler, and not by Bind.
const largestBody = 6*models.BodySize + 1<<20

// Bind reads the body of a request. When it cannot, or whoever sent it may not any more, it
// says why and answers false.
//
// A field that is not one of the request's is refused: whoever misspells one is better told so
// than left to wonder why nothing changed.
func Bind(c *gin.Context, into any) bool {
	body := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, largestBody))
	body.DisallowUnknownFields()
	err := body.Decode(into)
	if err == nil && body.More() {
		err = errors.New("there is more after its end")
	}
	if err != nil {
		Fail(c, whyNot(err))
		return false
	}
	if err := StillMay(c.Request.Context(), c); err != nil {
		Fail(c, err)
		return false
	}
	return true
}

// AskAgain keeps how to ask once more whether whoever a request is from may do what it is for.
func AskAgain(c *gin.Context, may func(ctx context.Context) error) { c.Set(keyMay, may) }

// StillMay asks that, and is why not. It is for when the body of a request is here: how long
// that takes is up to whoever sends it, who may have been stopped meanwhile. Nobody is asked
// about what anybody may do.
func StillMay(ctx context.Context, c *gin.Context) error {
	if may, asked := c.Value(keyMay).(func(context.Context) error); asked {
		return may(ctx)
	}
	return nil
}

func whyNot(err error) *apierr.Error {
	if e, ok := errors.AsType[*apierr.Error](err); ok {
		return e
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return apierr.TooLarge("A request may be %d MB at most.", largestBody>>20)
	}
	if e, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && e.Field != "" {
		wrong := apierr.Fields{}
		wrong.Add(e.Field, "This has to be %s.", kindOf(e))
		if e, ok := errors.AsType[*apierr.Error](wrong.Err()); ok {
			return e
		}
	}
	if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		return apierr.BadRequest("This request has no field called %s.", strings.Trim(name, `"`))
	}
	if errors.Is(err, io.EOF) {
		return apierr.BadRequest("This request needs a body.")
	}
	return apierr.BadRequest("This is not JSON that can be read: %v.", err)
}

// kindOf says what a field takes, in words.
func kindOf(e *json.UnmarshalTypeError) string {
	readsText := reflect.PointerTo(e.Type).Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
	switch kind := e.Type.Kind().String(); {
	case kind == "string", readsText:
		return "text"
	case kind == "bool":
		return "true or false"
	case strings.HasPrefix(kind, "int"), strings.HasPrefix(kind, "uint"), strings.HasPrefix(kind, "float"):
		return "a number"
	case kind == "slice":
		return "a list"
	default:
		return "a set of names and values"
	}
}

// Nullable is a field that null empties. A pointer alone cannot tell that from one that was
// left out, which stays as it is: then To is nothing.
type Nullable[T any] struct{ To **T }

// UnmarshalJSONFrom reads on in the request itself, so that an error says which field it is.
func (n *Nullable[T]) UnmarshalJSONFrom(body *jsontext.Decoder) error {
	n.To = new(*T)
	return jsonv2.UnmarshalDecode(body, n.To)
}

// ID reads the number in the address of a thing. When it is none, it says so and answers
// false.
func ID(c *gin.Context, name string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		Fail(c, apierr.BadRequest("%q is not the number of anything here.", c.Param(name)))
		return 0, false
	}
	return id, true
}

// The parts a long list is sent in.
const (
	usualLimit   = 50
	largestLimit = 500
)

// PageOf reads which part of a list is asked for. Asking for too much gets the most there
// is, and the answer says how much that was.
func PageOf(c *gin.Context) (limit, offset int) {
	limit, offset = usualLimit, 0
	if n, err := strconv.Atoi(c.Query("limit")); err == nil && n > 0 {
		limit = min(n, largestLimit)
	}
	if n, err := strconv.Atoi(c.Query("offset")); err == nil && n > 0 {
		offset = n
	}
	return limit, offset
}
