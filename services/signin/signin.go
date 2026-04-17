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

// Package signin is what signing in with an account from elsewhere comes down to. A provider
// says who somebody is: a directory, an OpenID Connect issuer or a SAML identity provider. It
// never says what they may do here, which is for whoever asked to decide.
//
// What goes wrong has one of four codes. Unauthorized is somebody whom the provider turned
// away, and the only one that is a wrong guess. Forbidden is somebody who is who they say, and
// is kept out for another reason. Unavailable is a provider that could not be asked, which says
// nothing about anybody. BadRequest is an answer to a sign-in that is not open: it was begun
// too long ago, or in another browser.
package signin

// Person is who a provider says somebody is.
type Person struct {
	// Subject is what the provider knows them by for good, whatever else about them changes.
	// An account belongs to this one and not to a name, which somebody else can be given.
	Subject string

	// Provider is what the provider calls itself: an issuer, or an entity ID. Somebody else can
	// have the same Subject at the next one. A directory has no name.
	Provider string

	Username string
	// StandIn is that the provider has no name for them, and Username is what there was instead.
	StandIn  bool
	FullName string

	// Email is what the provider has written down. Not every provider makes sure that it is
	// theirs, so it is no proof of anything.
	Email string

	// Groups are as the provider writes them, which for a directory is their distinguished
	// names.
	Groups []string
}
