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

package oidc

import (
	"context"

	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// Try asks the issuer whether it is there and how people are sent to it. Nobody is signed in.
func (i *Issuer) Try(ctx context.Context) signin.Trial {
	trial := signin.NewTrial(
		signin.Step{Name: "reach", Title: "The issuer"},
		signin.Step{Name: "discover", Title: "How people sign in"},
	)
	says, err := i.discover(ctx)
	if err != nil && !ask.Reached(err) {
		trial.Fail(ask.Unreached(i.address.Host, err), ask.Why(err))
		return trial
	}
	trial.Pass("Reached "+i.address.Host, "")
	if err != nil {
		trial.Fail("It does not say how people sign in", ask.Why(err))
		return trial
	}
	trial.Pass("It knows how people sign in", says.oauth.Endpoint.AuthURL)
	return trial
}
