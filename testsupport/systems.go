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

package testsupport

import (
	"os"
	"testing"

	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/testsupport/check"
)

// Systems is the list of them that Netboot comes with or, where MANIFEST names a file, the one that
// is in there, as a server would get it. So github.com/gonetboot/manifest has every Netboot that
// was released look at a list before any server has it.
func Systems(t testing.TB) *catalogue.Catalogue {
	t.Helper()
	c := check.Must[*catalogue.Catalogue](t)(catalogue.Load(t.TempDir(), Logger()))
	if path := os.Getenv("MANIFEST"); path != "" {
		check.OK(t, c.Renew(check.Must[[]byte](t)(os.ReadFile(path)))) //nolint:gosec // whoever runs the tests says where it is
	}
	return c
}
