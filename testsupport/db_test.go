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

	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestEveryTestHasADatabaseOfItsOwn(t *testing.T) {
	t.Parallel()
	one, other := testsupport.OpenDB(t), testsupport.OpenDB(t)
	check.OK(t, one.Exec("CREATE TABLE notes (id INTEGER PRIMARY KEY)").Error)
	t.Cleanup(func() { one.Exec("DROP TABLE notes") })
	check.True(t, "it is there", one.Migrator().HasTable("notes"))
	check.True(t, "the other one does not have it", !other.Migrator().HasTable("notes"))
	check.True(t, "both have their tables", one.Migrator().HasTable("schema_migrations"))
}

func TestADatabaseIsHandedOnEmpty(t *testing.T) {
	// One after another, so that the second gets what the first gave back.
	for range 2 {
		t.Run("", func(t *testing.T) {
			gdb := testsupport.OpenDB(t)
			if !gdb.Migrator().HasTable("marks") {
				check.OK(t, gdb.Exec("CREATE TABLE marks (id INTEGER PRIMARY KEY)").Error)
			}
			var n int64
			check.OK(t, gdb.Table("marks").Count(&n).Error)
			check.Equal(t, "rows", n, int64(0))
			check.OK(t, gdb.Exec("INSERT INTO marks VALUES (1)").Error)
		})
	}
}
