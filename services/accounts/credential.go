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

package accounts

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// How each kind of credential begins, so that one that turns up somewhere it should not be is
// known for what it is, by people and by the scanners that look for them.
const (
	SessionPrefix = "nbs_"
	TokenPrefix   = "nba_"
)

// credentialBytes is how much of a credential is random. Nobody guesses 32 bytes.
const credentialBytes = 32

// NewCredential makes one, with the digest that is kept of it.
func NewCredential(prefix string) (credential, digest string) {
	random := make([]byte, credentialBytes)
	_, _ = rand.Read(random) // It never fails.
	credential = prefix + base64.RawURLEncoding.EncodeToString(random)
	return credential, digestOf(credential)
}

// digestOf is what is kept of a credential. It is quick, unlike what is kept of a password,
// because it is asked for with every request, and there is nothing to guess.
func digestOf(credential string) string {
	sum := sha256.Sum256([]byte(credential))
	return hex.EncodeToString(sum[:])
}

// shaped reports whether this could be a credential of a kind, before anything is looked up.
func shaped(credential, prefix string) bool {
	random, ok := strings.CutPrefix(credential, prefix)
	return ok && len(random) == base64.RawURLEncoding.EncodedLen(credentialBytes)
}
