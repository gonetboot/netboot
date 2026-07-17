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

// Package response reads every request body and writes every response, so that all of the
// API has one shape.
package response

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
)

// ErrorBody is what a client is sent when something went wrong.
type ErrorBody struct {
	Error     string            `json:"error"`
	Code      apierr.Code       `json:"code"`
	Fields    map[string]string `json:"fields,omitempty"`
	Details   map[string]any    `json:"details,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}

// List is how a list is sent. In an object, so that something can be said beside it.
type List[T any] struct {
	Items []T `json:"items"`
}

// Page is a part of a list, with how long the whole is and which part this is.
type Page[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

// OK sends what was asked for.
func OK(c *gin.Context, body any) { c.JSON(http.StatusOK, body) }

// Created sends what was made.
func Created(c *gin.Context, body any) { c.JSON(http.StatusCreated, body) }

// Accepted sends what was begun and goes on after the answer.
func Accepted(c *gin.Context, body any) { c.JSON(http.StatusAccepted, body) }

// NoContent says it was done, and that there is nothing more to say.
func NoContent(c *gin.Context) { c.Status(http.StatusNoContent) }

// Items sends a whole list. An empty one is [] and never null.
func Items[T any](c *gin.Context, items []T) {
	c.JSON(http.StatusOK, List[T]{Items: notNil(items)})
}

// Paginated sends a part of a list.
func Paginated[T any](c *gin.Context, items []T, total int64, limit, offset int) {
	c.JSON(http.StatusOK, Page[T]{Items: notNil(items), Total: total, Limit: limit, Offset: offset})
}

func notNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

// longestError is how much of an error is in the log, in bytes. Many repeat what was asked for.
const longestError = 1000

// Reason is what went wrong, to a client. One that is not for clients to know goes to the
// log, with the number of the request that the client is given. Why a request was refused is
// on the line that it has in the log anyway.
func Reason(c *gin.Context, err error) *apierr.Error {
	e, said := forClient(err), Cut(err.Error(), longestError)
	if e.Code == apierr.CodeInternal {
		Logger(c).Error("request failed", "error", said)
	} else {
		Note(c, "error", said)
	}
	return e
}

// Fail sends what went wrong, and ends the request.
func Fail(c *gin.Context, err error) {
	e := Reason(c, err)
	if seconds, ok := e.Details[apierr.RetryAfter].(int); ok {
		c.Header("Retry-After", strconv.Itoa(seconds))
	}
	c.AbortWithStatusJSON(e.Status(), ErrorBody{
		Error: e.Message, Code: e.Code, Fields: e.Fields, Details: e.Details, RequestID: RequestID(c),
	})
}

func forClient(err error) *apierr.Error {
	if e, ok := errors.AsType[*apierr.Error](err); ok {
		return e
	}
	switch {
	case db.IsNotFound(err):
		return apierr.NotFound("There is no such thing here.")
	case db.IsDuplicateKey(err):
		return apierr.Conflict("There is one like it already.")
	case db.IsForeignKeyViolation(err):
		return apierr.InUse("Something else still needs it.")
	case errors.Is(err, context.Canceled):
		return apierr.Cancelled()
	case errors.Is(err, context.DeadlineExceeded):
		return apierr.Unavailable("This took too long.")
	}
	return apierr.Internal()
}

// The names of what a request carries with it.
const (
	keyRequestID = "netboot.request_id"
	keyLogger    = "netboot.logger"
	keyMay       = "netboot.may"
)

// Begin gives a request its number and its logger.
func Begin(c *gin.Context, id string, log *slog.Logger) {
	c.Set(keyRequestID, id)
	c.Set(keyLogger, log.With("request_id", id))
}

// Cut is as many bytes of a text as are worth a place in the log. Whoever sends a request can
// make what is in it as long as they like, and there would be room for nothing else.
func Cut(text string, longest int) string {
	if len(text) <= longest {
		return text
	}
	return strings.ToValidUTF8(text[:longest], "") + "…"
}

// Note puts something on every line that a request has in the log from here on.
func Note(c *gin.Context, args ...any) { c.Set(keyLogger, Logger(c).With(args...)) }

// RequestID is the number of a request, which its answer and its log lines share.
func RequestID(c *gin.Context) string { return c.GetString(keyRequestID) }

// Logger is the one for a request.
func Logger(c *gin.Context) *slog.Logger {
	if log, ok := c.Value(keyLogger).(*slog.Logger); ok {
		return log
	}
	return slog.Default()
}
