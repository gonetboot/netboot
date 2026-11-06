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

package signin

import (
	"context"
	"errors"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// Lasts is how long somebody has to sign in at a provider and come back.
const Lasts = 10 * time.Minute

// Untrusted ends the title of a step that nobody got past because of a certificate.
const Untrusted = ask.Untrusted

// WrongPassword is for a name that nobody has as well. Told apart, the two would say who has
// an account.
func WrongPassword(cause error) error {
	return because(cause, apierr.Unauthorized("That name and that password don’t go together."))
}

// KeptOut is somebody whom the provider knows and does not let in for now. It said so when it
// had seen the right password, so this is no guess, and they can be told why.
func KeptOut(why string, cause error) error {
	return because(cause, apierr.Forbidden("%s", why))
}

// Declined is a provider that was asked to sign somebody in and did not.
func Declined(provider string, cause error) error {
	return because(cause, apierr.Unauthorized("%s did not sign you in.", provider))
}

// Unproven is an answer that cannot be relied on: it is not the provider's, or not for this
// server, or not from today.
func Unproven(provider string, cause error) error {
	return because(cause, apierr.Unauthorized("What came back from %s does not prove who you are.", provider))
}

// Unavailable is a provider that could not be asked. Somebody who closed the page meanwhile
// says nothing about the provider, so that stays what it is.
func Unavailable(provider string, cause error) error {
	if errors.Is(cause, context.Canceled) {
		return cause
	}
	return because(cause, apierr.Unavailable("%s can’t be asked at the moment. Try again in a while.", provider))
}

// NotOpen is an answer to a sign-in that nobody here is waiting to finish.
func NotOpen() error {
	return apierr.BadRequest("That took too long, or was started somewhere else. Try again.")
}

// because says why for the log, in no more words than anybody reads there.
func because(cause error, err *apierr.Error) error { return err.Because(ask.Brief(cause)) }
