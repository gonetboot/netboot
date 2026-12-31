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
	"github.com/gonetboot/netboot/testsupport/seed"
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
	var first uint64
	for range 2 {
		t.Run("", func(t *testing.T) {
			gdb := testsupport.OpenDB(t)
			var n int64
			check.OK(t, gdb.Model(&models.Group{}).Count(&n).Error)
			check.Equal(t, "rows", n, int64(0))
			number := seed.Group(t, gdb, "Storage").ID
			if first == 0 {
				first = number // which is not 1 on a node of a cluster
			}
			check.Equal(t, "the number of the first", number, first)
		})
	}
}

func TestWhatATestMakesInAnEmptyDatabaseIsNotHandedOn(t *testing.T) {
	for range 2 {
		t.Run("", func(t *testing.T) {
			gdb := testsupport.EmptyDB(t)
			check.Equal(t, "tables", len(check.Must[[]string](t)(gdb.Migrator().GetTables())), 0)
			check.OK(t, gdb.Exec("CREATE TABLE marks (id INTEGER PRIMARY KEY)").Error)
		})
	}
	gdb := testsupport.OpenDB(t)
	check.True(t, "one with tables has them", gdb.Migrator().HasTable(&models.Group{}))
	check.True(t, "and no others", !gdb.Migrator().HasTable("marks"))
}
