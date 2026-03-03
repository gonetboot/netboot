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

package signin_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestOnlyBeingTurnedAwayIsAWrongGuess(t *testing.T) {
	t.Parallel()
	why := errors.New("what the other side said")
	for _, one := range []struct {
		err  error
		code apierr.Code
		says string
	}{
		{signin.WrongPassword(why), apierr.CodeUnauthorized, "That name and that password don’t go together."},
		{signin.KeptOut("Your account is disabled.", why), apierr.CodeForbidden, "Your account is disabled."},
		{signin.Declined("id.example.net", why), apierr.CodeUnauthorized, "id.example.net did not sign you in."},
		{signin.Unproven("id.example.net", why), apierr.CodeUnauthorized, "What came back from id.example.net does not prove who you are."},
		{signin.Unavailable("The directory", why), apierr.CodeUnavailable, "The directory can’t be asked at the moment. Try again in a while."},
		{signin.NotOpen(), apierr.CodeBadRequest, "This sign-in was left for too long, or was begun in another browser. Start it again."},
	} {
		check.Code(t, one.err, one.code)
		said, _ := errors.AsType[*apierr.Error](one.err)
		check.Equal(t, "what a person reads", said.Message, one.says)
		if one.code != apierr.CodeBadRequest {
			check.True(t, "the log says why", errors.Is(one.err, why))
		}
	}
}

func TestSomebodyWhoLeftSaysNothingAboutTheProvider(t *testing.T) {
	t.Parallel()
	left := fmt.Errorf("ask: %w", context.Canceled)
	check.Equal(t, "what is said", signin.Unavailable("The directory", left), left)
	check.Code(t, signin.Unavailable("The directory", context.DeadlineExceeded), apierr.CodeUnavailable)
}

func TestATrialGoesStepByStep(t *testing.T) {
	t.Parallel()
	trial := signin.NewTrial(
		signin.Step{Name: "reach", Title: "The directory"},
		signin.Step{Name: "password", Title: "Their password"},
		signin.Step{Name: "groups", Title: "Which groups they are in"},
	)
	trial.Pass("Reached dc.example.net", "")
	trial.Fail("It would not take that password", "it said no")
	check.Equal(t, "the steps", trial, signin.Trial{
		{Name: "reach", State: signin.Passed, Title: "Reached dc.example.net"},
		{Name: "password", State: signin.Failed, Title: "It would not take that password", Detail: "it said no"},
		{Name: "groups", State: signin.NotReached, Title: "Which groups they are in"},
	})
}
