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

package directory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-ldap/ldap/v3"

	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// activeDirectory is what the codes mean that Active Directory adds to its result 49. Those
// that have words for the person themself it only gives to somebody who knows the password.
var activeDirectory = map[string]struct{ means, toThem string }{
	"525": {"nobody has that name", ""},
	"52e": {"the password is wrong", ""},
	"530": {"they can’t sign in at this time", "The directory does not let you in at this time of day."},
	"531": {"they can’t sign in from here", "The directory does not let you in from here."},
	"532": {"the password has expired", "Your password has expired. Change it, then sign in again."},
	"533": {"the account is disabled", "Your account in the directory is disabled."},
	"701": {"the account has expired", "Your account in the directory has expired."},
	"773": {"the password has to be changed first", "Your password has to be changed before you can sign in here."},
	"775": {"the account is locked", ""},
}

// subCode is what stands behind "data" when Active Directory says, for example, "80090308:
// LdapErr: DSID-0C090447, comment: AcceptSecurityContext error, data 52e, v4563".
func subCode(err error) string {
	_, after, _ := strings.Cut(err.Error(), ", data ")
	code, _, _ := strings.Cut(after, ",")
	return code
}

// said is what the directory answered, or why it did not, without the password that it was sent.
func (d *Directory) said(err error, password string) string {
	return ask.Clean(d.answered(err), password)
}

func (d *Directory) answered(err error) string {
	answer, _ := errors.AsType[*ldap.Error](err)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Sprintf("Nothing came back on port %s in %.0f seconds", d.port, d.wait.Seconds())
	case answer == nil:
		return ask.Why(err)
	case answer.ResultCode >= ldap.ErrorNetwork: // which the library says, and not the directory
		return ask.Why(answer.Err)
	}
	code := subCode(answer)
	if known, ok := activeDirectory[code]; ok {
		return fmt.Sprintf("LDAP result %d: %s, %s", answer.ResultCode, code, known.means)
	}
	text := fmt.Sprintf("LDAP result %d: %s", answer.ResultCode, strings.ToLower(ldap.LDAPResultCodeMap[answer.ResultCode]))
	if more := ask.Cut(answer.Err.Error()); more != "" {
		text += ", " + more
	}
	return text
}
