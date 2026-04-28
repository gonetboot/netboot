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

package ways_test

import (
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestOnlyThisServerSaysWhySomebodyWasNotSignedIn(t *testing.T) {
	h := start(t)
	is := ways.Refusal{Code: apierr.CodeForbidden, Message: "Somebody else is called <farah> here & there."}
	check.True(t, "nobody comes back from anywhere yet", second(h.SealRefusal(is)) != nil)
	check.Equal(t, "what is in its folder", len(files(t, h.folder)), 0)

	h.save(models.SourceOIDC, issuerAt("https://id.example.net"))
	text := check.Must[string](t)(h.SealRefusal(is))
	check.Lacks(t, text, "farah")
	check.Equal(t, "what it says", check.Must[ways.Refusal](t)(h.OpenRefusal(text)), is)
	sealed := strings.TrimPrefix(h.rows()["oidc_client_secret"], "sealed:")
	for _, other := range []string{"", "nothing", text[:len(text)-3], sealed} {
		is, err := h.OpenRefusal(other)
		check.True(t, "something else is none: "+other, err != nil && is == ways.Refusal{})
	}
	long := check.Must[string](t)(h.SealRefusal(ways.Refusal{Message: strings.Repeat("😀&", 5000)}))
	check.True(t, "a browser keeps the longest", len(long) < 4000)
}
