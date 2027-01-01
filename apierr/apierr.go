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

// Package apierr is what a client can be told went wrong.
//
// Services return these, and nothing in between translates them, so that the same thing gets
// the same answer everywhere. What an error says is a whole sentence, because a page shows it
// as it is. The code is for programs, which branch on it: add as many as it takes, and never
// have one mean something else.
package apierr

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// Code says what kind of thing went wrong.
type Code string

// The codes.
const (
	CodeBadRequest   Code = "bad_request"
	CodeInvalid      Code = "invalid"
	CodeUnauthorized Code = "unauthorized"
	CodeForbidden    Code = "forbidden"
	CodeNotFound     Code = "not_found"
	CodeNoMethod     Code = "method_not_allowed"
	CodeConflict     Code = "conflict"
	CodeInUse        Code = "in_use"
	CodeTooLarge     Code = "too_large"
	CodeTooMany      Code = "too_many_requests"
	CodeCancelled    Code = "cancelled"
	CodeUnavailable  Code = "unavailable"
	CodeInternal     Code = "internal"

	// CodePasswordChange is a request from somebody who has to choose a password first.
	CodePasswordChange Code = "password_change_required"
)

// clientClosedRequest is no official status. It is nginx's for a client that hung up, which
// is neither a success nor a fault of the server's.
const clientClosedRequest = 499

var statuses = map[Code]int{
	CodeBadRequest:   http.StatusBadRequest,
	CodeInvalid:      http.StatusUnprocessableEntity,
	CodeUnauthorized: http.StatusUnauthorized,
	CodeForbidden:    http.StatusForbidden,
	CodeNotFound:     http.StatusNotFound,
	CodeNoMethod:     http.StatusMethodNotAllowed,
	CodeConflict:     http.StatusConflict,
	CodeInUse:        http.StatusConflict,
	CodeTooLarge:     http.StatusRequestEntityTooLarge,
	CodeTooMany:      http.StatusTooManyRequests,
	CodeCancelled:    clientClosedRequest,
	CodeUnavailable:  http.StatusServiceUnavailable,
	CodeInternal:     http.StatusInternalServerError,

	CodePasswordChange: http.StatusForbidden,
}

// RetryAfter is the detail that says how many seconds to wait before trying again. It is sent
// as the header of that name too.
const RetryAfter = "retry_after"

// Error is something a client can be told about, in a sentence for people.
type Error struct {
	Code    Code
	Message string

	// Fields is what is wrong with each field of the request, by its name in the request.
	Fields map[string]string

	// Details is what a program may need beyond the code.
	Details map[string]any

	// cause is for the log. A client is never shown it.
	cause error
}

// Error is the sentence with its cause, for the log.
func (e *Error) Error() string {
	if e.cause != nil {
		return e.Message + " (" + e.cause.Error() + ")"
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.cause }

// Status is the HTTP status that goes with it.
func (e *Error) Status() int { return statuses[e.Code] }

// Because keeps what led to it, for the log.
func (e *Error) Because(cause error) *Error {
	e.cause = cause
	return e
}

// With adds a detail for programs.
func (e *Error) With(name string, value any) *Error {
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details[name] = value
	return e
}

func newError(code Code, format string, args []any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// BadRequest is a request that makes no sense: no JSON, or a letter where a number goes.
func BadRequest(format string, args ...any) *Error { return newError(CodeBadRequest, format, args) }

// Invalid is a request that makes sense and cannot be done as it stands. What is wrong with
// a field of it is better said with Fields.
func Invalid(format string, args ...any) *Error { return newError(CodeInvalid, format, args) }

// Unauthorized is a request from somebody who has not said who they are.
func Unauthorized(format string, args ...any) *Error { return newError(CodeUnauthorized, format, args) }

// Forbidden is a request from somebody who may not do this.
func Forbidden(format string, args ...any) *Error { return newError(CodeForbidden, format, args) }

// PasswordChange is a request from somebody whose password was chosen by somebody else, who
// can do nothing before they have chosen their own.
func PasswordChange() *Error {
	return newError(CodePasswordChange, "Choose a password of your own first.", nil)
}

// NotFound is a request about something that is not there.
func NotFound(format string, args ...any) *Error { return newError(CodeNotFound, format, args) }

// Conflict is a request that does not go with how things are, such as a name that is taken.
func Conflict(format string, args ...any) *Error { return newError(CodeConflict, format, args) }

// InUse is a request to remove what something else still needs.
func InUse(format string, args ...any) *Error { return newError(CodeInUse, format, args) }

// TooLarge is a request bigger than this server takes.
func TooLarge(format string, args ...any) *Error { return newError(CodeTooLarge, format, args) }

// TooMany is a request from somebody who has made too many.
func TooMany(format string, args ...any) *Error { return newError(CodeTooMany, format, args) }

// Unavailable is a request that something this server depends on could not answer.
func Unavailable(format string, args ...any) *Error { return newError(CodeUnavailable, format, args) }

// Cancelled is a request that nobody is waiting for any more.
func Cancelled() *Error { return newError(CodeCancelled, "The request was given up on.", nil) }

// Internal is a request that failed for a reason a client cannot do anything about, which
// the log has.
func Internal() *Error { return newError(CodeInternal, "Something went wrong on the server.", nil) }

// NoMethod is a request to do something with an address that it does not do.
func NoMethod(format string, args ...any) *Error { return newError(CodeNoMethod, format, args) }

// Fields collects what is wrong with a request, by the field it is about, so that a form can
// say all of it at once and each where it belongs.
type Fields map[string]string

// Add says what is wrong with a field. The first thing said about one stands: what comes
// after is mostly a consequence.
func (f Fields) Add(name, format string, args ...any) {
	if _, said := f[name]; !said {
		f[name] = fmt.Sprintf(format, args...)
	}
}

// Err is nothing when nothing was said, and an Invalid otherwise.
func (f Fields) Err() error {
	if len(f) == 0 {
		return nil
	}
	sentences := make([]string, 0, len(f))
	for _, name := range slices.Sorted(maps.Keys(f)) {
		sentences = append(sentences, name+": "+f[name])
	}
	return &Error{Code: CodeInvalid, Message: strings.Join(sentences, " "), Fields: f}
}

// CodeOf is the code of an error, and nothing for one that is not for clients.
func CodeOf(err error) Code {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	return ""
}

// FieldsOf is what an error says is wrong with each field.
func FieldsOf(err error) map[string]string {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Fields
	}
	return nil
}

// Message is the sentence in an error for whoever reads it: a client's, without the cause,
// and any other as it is.
func Message(err error) string {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Message
	}
	return err.Error()
}
