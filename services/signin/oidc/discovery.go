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
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// signatures are the algorithms that take a key which only the issuer has. The others take the
// client secret, or nothing at all.
var signatures = []string{
	oidc.RS256, oidc.RS384, oidc.RS512, oidc.PS256, oidc.PS384, oidc.PS512, oidc.ES256, oidc.ES384, oidc.ES512, oidc.EdDSA,
}

// discovery is what an issuer says of itself.
type discovery struct {
	issuer     string
	algorithms []string
	oauth      oauth2.Config
	keys       oidc.KeySet
	userinfo   string // where to ask for what a token leaves out, if there is such an address
}

// discover asks the issuer for that.
func (i *Issuer) discover(ctx context.Context) (*discovery, error) {
	raw, err := ask.Get(ctx, i.client, i.address.JoinPath(".well-known", "openid-configuration").String())
	if err != nil {
		return nil, err
	}
	return i.read(raw)
}

func (i *Issuer) read(raw []byte) (*discovery, error) {
	var says struct {
		Issuer     string   `json:"issuer"`
		Authorize  string   `json:"authorization_endpoint"`
		Token      string   `json:"token_endpoint"`
		Keys       string   `json:"jwks_uri"`
		UserInfo   string   `json:"userinfo_endpoint"`
		Algorithms []string `json:"id_token_signing_alg_values_supported"`
	}
	if err := json.Unmarshal(raw, &says); err != nil {
		return nil, ask.Odd("what it says of itself is not to be read: %v", err)
	}
	// People leave out the slash at the end, or add one. A token has to have it as it is here.
	if strings.TrimSuffix(says.Issuer, "/") != strings.TrimSuffix(i.address.String(), "/") {
		return nil, ask.Odd("it says that it is %q, and not %q", says.Issuer, i.address)
	}
	named := []string{says.Authorize, says.Token, says.Keys}
	if says.UserInfo != "" { // It can do without.
		named = append(named, says.UserInfo)
	}
	for _, address := range named {
		switch at, ok := ask.OnTheWeb(address); {
		case !ok:
			return nil, ask.Odd("it names %q, which is not an address", address)
		case i.address.Scheme == "https" && at.Scheme != "https":
			return nil, ask.Odd("it names %s, which is not encrypted", address)
		}
	}
	algorithms := slices.DeleteFunc(slices.Clone(signatures), func(known string) bool { return !slices.Contains(says.Algorithms, known) })
	if len(algorithms) == 0 && len(says.Algorithms) > 0 {
		return nil, ask.Odd("it signs with nothing but %s, which takes a key that is not only its own", strings.Join(says.Algorithms, ", "))
	}

	d := &discovery{issuer: says.Issuer, algorithms: algorithms, oauth: i.oauth, userinfo: says.UserInfo}
	d.oauth.Endpoint = oauth2.Endpoint{AuthURL: says.Authorize, TokenURL: says.Token}
	// The keys are asked for when there is something to check, and again when one is missing.
	d.keys = oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), i.client), says.Keys)
	return d, nil
}
