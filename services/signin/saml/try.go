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

package saml

import (
	"context"
	"strings"

	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// Found is what a provider says of itself, for a page.
type Found struct {
	EntityID     string
	SignIn       string // where people are sent
	Certificates []Certificate
}

// Try reads the provider's metadata anew and says what is in it. Nobody is signed in.
func (p *Provider) Try(ctx context.Context) (signin.Trial, Found) {
	trial := signin.NewTrial(
		signin.Step{Name: "metadata", Title: "Its metadata"},
		signin.Step{Name: "provider", Title: "The provider"},
		signin.Step{Name: "certificate", Title: "Its certificate"},
	)
	raw, err := p.metadata(ctx)
	if err != nil {
		title := "It does not give its metadata"
		if !ask.Reached(err) {
			title = ask.Unreached(p.host, err)
		}
		trial.Fail(title, ask.Why(err))
		return trial, Found{}
	}
	doc, err := open(raw)
	if err != nil {
		trial.Fail("It answers with something that is not metadata", ask.Why(err))
		return trial, Found{}
	}
	trial.Pass("Read its metadata", p.from)

	says, err := doc.describe()
	if err != nil {
		trial.Fail("It describes no provider that people can be sent to", ask.Why(err))
		return trial, Found{}
	}
	trial.Pass("Found "+strings.TrimPrefix(strings.TrimPrefix(says.entity, "https://"), "http://"), "")

	found := Found{EntityID: says.entity, SignIn: says.signIn}
	for _, one := range says.certificates {
		found.Certificates = append(found.Certificates, about(one))
	}
	good, err := says.good()
	if err != nil {
		trial.Fail("It shows no certificate that can be used", ask.Why(err))
		return trial, found
	}
	last := good[0].NotAfter
	for _, one := range good {
		if one.NotAfter.After(last) {
			last = one.NotAfter
		}
	}
	trial.Pass("Its certificate is good until "+day(last), "")
	return trial, found
}
