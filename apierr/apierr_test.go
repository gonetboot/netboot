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

package apierr_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestEveryKindHasItsCodeAndStatus(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		err    *apierr.Error
		code   apierr.Code
		status int
	}{
		{apierr.BadRequest("no"), apierr.CodeBadRequest, http.StatusBadRequest},
		{apierr.Invalid("no"), apierr.CodeInvalid, http.StatusUnprocessableEntity},
		{apierr.Unauthorized("no"), apierr.CodeUnauthorized, http.StatusUnauthorized},
		{apierr.Forbidden("no"), apierr.CodeForbidden, http.StatusForbidden},
		{apierr.NotFound("no"), apierr.CodeNotFound, http.StatusNotFound},
		{apierr.NoMethod("no"), apierr.CodeNoMethod, http.StatusMethodNotAllowed},
		{apierr.Conflict("no"), apierr.CodeConflict, http.StatusConflict},
		{apierr.InUse("no"), apierr.CodeInUse, http.StatusConflict},
		{apierr.TooLarge("no"), apierr.CodeTooLarge, http.StatusRequestEntityTooLarge},
		{apierr.TooMany("no"), apierr.CodeTooMany, http.StatusTooManyRequests},
		{apierr.Unavailable("no"), apierr.CodeUnavailable, http.StatusServiceUnavailable},
		{apierr.Cancelled(), apierr.CodeCancelled, 499},
		{apierr.Internal(), apierr.CodeInternal, http.StatusInternalServerError},
	} {
		check.Equal(t, "code", c.err.Code, c.code)
		check.Equal(t, "status of "+string(c.code), c.err.Status(), c.status)
		check.Equal(t, "code from outside", apierr.CodeOf(fmt.Errorf("save: %w", c.err)), c.code)
	}
	check.Equal(t, "code of any other error", apierr.CodeOf(errors.New("no")), apierr.Code(""))
}

func TestTheCauseIsForTheLog(t *testing.T) {
	t.Parallel()
	cause := errors.New("dial tcp 10.0.0.1: refused")
	err := apierr.Unavailable("The directory does not answer.").Because(cause).With("host", "10.0.0.1")
	check.Equal(t, "for the log", err.Error(), "The directory does not answer. (dial tcp 10.0.0.1: refused)")
	check.Equal(t, "for people", apierr.Message(fmt.Errorf("sign in: %w", err)), "The directory does not answer.")
	check.Equal(t, "for programs", err.Details, map[string]any{"host": "10.0.0.1"})
	check.True(t, "the cause can be found", errors.Is(err, cause))
	check.Equal(t, "any other error", apierr.Message(cause), cause.Error())
}

func TestFieldsAreSaidAllAtOnce(t *testing.T) {
	t.Parallel()
	wrong := apierr.Fields{}
	check.OK(t, wrong.Err())
	wrong.Add("name", "A name is %s.", "needed")
	wrong.Add("name", "And this is not said any more.")
	wrong.Add("mac", "This is no MAC address.")

	err := wrong.Err()
	check.Code(t, err, apierr.CodeInvalid)
	check.Equal(t, "the sentence", err.Error(), "mac: This is no MAC address. name: A name is needed.")
	check.Field(t, err, "name", "needed")
	check.Equal(t, "fields of any other error", apierr.FieldsOf(errors.New("no")), map[string]string(nil))
}
