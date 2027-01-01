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
	"syscall"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

// Program writes one for a test to run. Linux runs no file that is still open for writing, and what
// another test starts at that moment would hold it open. That is an error then, or a shell takes
// the real program of that name instead.
func Program(t *testing.T, file, content string) {
	t.Helper()
	syscall.ForkLock.RLock()
	err := os.WriteFile(file, []byte(content), 0o700) //nolint:gosec // it is to be run
	syscall.ForkLock.RUnlock()
	check.OK(t, err)
}
