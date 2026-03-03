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

import "github.com/gonetboot/netboot/services/signin"

// Read is where people would be sent, after what an issuer says of itself.
func (i *Issuer) Read(document []byte) (authorize string, err error) {
	says, err := i.read(document)
	if err != nil {
		return "", err
	}
	return says.oauth.Endpoint.AuthURL, nil
}

// PersonOf is who somebody is, after what is said of them.
func (i *Issuer) PersonOf(said map[string]any) signin.Person { return i.person(said) }

// PersonWith is the same with what the issuer answered when it was asked for more.
func (i *Issuer) PersonWith(said map[string]any, answer []byte) (signin.Person, error) {
	err := i.add(said, answer)
	return i.person(said), err
}
