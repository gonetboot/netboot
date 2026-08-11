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

package testsupport_test

import (
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// A job goes on beside the request that began it, and looks into the database whenever it likes.
func TestOnlyWhatIsTriedHasItsStatementsFail(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	look := func() error { return gdb.Find(&[]models.Network{}).Error }
	tries, beside := 0, make(chan error)
	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		tries++
		go func() { beside <- look() }()
		check.OK(t, <-beside)
		if err := look(); err != nil {
			return err
		}
		return look()
	})
	check.Equal(t, "how often it was tried", tries, 3)
}
