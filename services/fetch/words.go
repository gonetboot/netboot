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

package fetch

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"syscall"

	"github.com/gonetboot/netboot/apierr"
)

// errBroke is in every error of a file that began to come and did not end.
var errBroke = errors.New("it broke off")

// explain says why a host sent no answer, to somebody who does not care what a connection is
// made of. What the system called it is for the log.
func explain(ctx context.Context, host string, err error) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	if own, ok := errors.AsType[*apierr.Error](err); ok {
		return own // it was not to be connected to
	}
	says := "Nothing could be fetched from %s."
	switch {
	case is[*net.DNSError](err):
		says = "This server can’t find %s. The name may be wrong, or no name server answers."
	case is[*tls.CertificateVerificationError](err):
		says = "%s has a certificate that this server does not trust."
	case errors.Is(err, syscall.ECONNREFUSED):
		says = "%s refused the connection."
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		says = "There is no way from this server to %s."
	case timedOut(err):
		says = "%s does not answer."
	}
	return apierr.Unavailable(says, host).Because(err)
}

func is[T error](err error) bool {
	_, ok := errors.AsType[T](err)
	return ok
}

func timedOut(err error) bool {
	e, ok := errors.AsType[net.Error](err)
	return ok && e.Timeout()
}

// broke is a file that began to come, and stopped.
func broke(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return apierr.Unavailable("The other side closed the connection.").Because(errors.Join(errBroke, err))
}

// silent is a file that began to come, and of which nothing more does.
func silent(response *http.Response) error {
	return apierr.Unavailable("Nothing more came from %s.", response.Request.URL.Hostname()).Because(errBroke)
}

// refusal is an answer that is not the file.
func refusal(response *http.Response) error {
	at, status := response.Request.URL, http.StatusText(response.StatusCode)
	host, code := at.Hostname(), response.StatusCode
	switch code {
	case http.StatusNotFound, http.StatusGone:
		return apierr.Unavailable("%s does not have this file: %s", host, at.Path)
	case http.StatusUnauthorized, http.StatusForbidden:
		return apierr.Unavailable("%s does not let this server have the file (%d %s).", host, code, status)
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return apierr.Unavailable("%s is too busy, and wants to be asked later (%d %s).", host, code, status)
	default:
		return apierr.Unavailable("%s did not send the file, but %d %s.", host, code, status)
	}
}
