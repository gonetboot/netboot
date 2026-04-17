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
	"encoding/json"
	"mime"
	"slices"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// complete asks the issuer for the claims that its token leaves out. Some put no more into one
// than whom it is about. A role follows from the groups, and somebody would lose theirs because
// the issuer is down, so nobody signs in without an answer that is needed. A name or an email
// address is no reason to keep somebody out.
func (i *Issuer) complete(ctx context.Context, said claims, address, access string) error {
	missing := i.missing(said)
	if address == "" || len(missing) == 0 {
		return nil
	}
	err := i.more(ctx, said, address, access)
	if err != nil && !slices.ContainsFunc(i.needs, func(name string) bool { return slices.Contains(missing, name) }) {
		i.log.Warn("an issuer could not say what its token leaves out", "missing", missing, "error", err)
		return nil
	}
	return err
}

func (i *Issuer) more(ctx context.Context, said claims, address, access string) error {
	answer, kind, err := ask.GetWith(ctx, i.client, address, access)
	if err != nil {
		return i.unavailable("ask what its token leaves out", ask.Without(err, access))
	}
	if kind, _, _ := mime.ParseMediaType(kind); kind == "application/jwt" {
		return apierr.Unavailable("%s signs or encrypts its UserInfo, and this server does not read that. "+
			"It has to be turned off there.", i.address.Host)
	}
	if err := i.add(said, answer); err != nil {
		return i.unavailable("read what its token leaves out", err)
	}
	return nil
}

// missing is which of the claims that are of use here a token leaves out.
func (i *Issuer) missing(said claims) []string {
	return slices.DeleteFunc(append(slices.Clone(i.needs), "name", "email"), said.has)
}

// add takes from an answer what a token leaves out, and nothing else. The two have to be about
// the same subject for that.
func (i *Issuer) add(said claims, answer []byte) error {
	var more claims
	if err := json.Unmarshal(answer, &more); err != nil {
		return ask.Odd("the answer is not to be read: %v", err)
	}
	missing := i.missing(said)
	switch more.text("sub") {
	case "":
		return ask.Odd("the answer does not say whom it is about")
	case said.text("sub"):
	default:
		// Some issuers know somebody by another subject there. That must keep nobody out.
		i.log.Warn("an issuer’s UserInfo is about another subject than its token, so it is not used", "missing", missing)
		return nil
	}
	for _, name := range missing {
		said[name] = more[name]
		if name == "email" { // Whether it is proven is for whoever names it to say.
			said["email_verified"] = more["email_verified"]
		}
	}
	return nil
}
