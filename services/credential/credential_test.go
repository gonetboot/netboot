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

package credential_test

import (
	"testing"

	"github.com/gonetboot/netboot/services/credential"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestACredentialIsKnownForWhatItIs(t *testing.T) {
	t.Parallel()
	one, digest := credential.New(credential.Token)
	check.True(t, "it is a token", credential.Is(one, credential.Token))
	check.True(t, "it is no session", !credential.Is(one, credential.Session))
	check.True(t, "a part of it is none", !credential.Is(one[:len(one)-1], credential.Token))
	check.Equal(t, "what is kept of it", digest, credential.Digest(one))
	check.Lacks(t, digest, one[len(credential.Token):])

	another, other := credential.New(credential.Token)
	check.True(t, "no two are the same", one != another && digest != other)
}
