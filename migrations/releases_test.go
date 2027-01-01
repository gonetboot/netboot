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

package migrations_test

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// A database of the first release has somebody's machines in it by now, and every later version has
// to carry that over. In testdata is what that release told each engine, with a row or two in every
// table. It never changes.
//
// A column or an index that a model has got and no migration adds is missing here. A new database
// has it, because that is made from the models.
func TestADatabaseOfTheFirstReleaseIsCarriedOver(t *testing.T) {
	t.Parallel()
	fresh := testsupport.EmptyDB(t)
	check.OK(t, migrations.Up(t.Context(), fresh, testsupport.Logger()))
	want := schema(t, fresh)

	gdb := testsupport.EmptyDB(t)
	file := check.Must[[]byte](t)(os.ReadFile(filepath.Join("testdata", "1.0.0", gdb.Name()+".sql")))
	for said := range strings.SplitSeq(strings.TrimSuffix(string(file), ";\n"), ";\n") {
		check.OK(t, gdb.Exec(said).Error)
	}
	before := rows(t, gdb)
	check.True(t, "no table is empty", !slices.ContainsFunc(before, func(row string) bool { return strings.HasSuffix(row, " 0") }))

	check.OK(t, migrations.Up(t.Context(), gdb, testsupport.Logger()))
	check.Equal(t, "the tables, which are those of a new one", schema(t, gdb), want)
	after := rows(t, gdb)
	for _, row := range before {
		check.True(t, "it still has "+row, slices.Contains(after, row))
	}
}

// tables is all but the record of the migrations, which has another row after each.
func tables(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	names := check.Must[[]string](t)(gdb.Migrator().GetTables())
	names = slices.DeleteFunc(names, func(name string) bool { return name == "schema_migrations" || strings.HasPrefix(name, "sqlite_") })
	slices.Sort(names)
	return names
}

// rows is each table with how many it has.
func rows(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	var all []string
	for _, table := range tables(t, gdb) {
		var number int64
		check.OK(t, gdb.Table(table).Count(&number).Error)
		all = append(all, fmt.Sprintf("%s %d", table, number))
	}
	return all
}

// schema is each column and each index, in words that two databases of one engine have in common.
func schema(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	var all []string
	for _, table := range tables(t, gdb) {
		for _, column := range check.Must[[]gorm.ColumnType](t)(gdb.Migrator().ColumnTypes(table)) {
			length, _ := column.Length()
			if length == math.MaxInt64 {
				length = 0 // SQLite has none, and its driver says this once there is a row.
			}
			nullable, _ := column.Nullable()
			all = append(all, fmt.Sprintf("%s.%s %s %d null=%t", table, column.Name(), strings.ToLower(column.DatabaseTypeName()), length, nullable))
		}
		for _, index := range check.Must[[]gorm.Index](t)(gdb.Migrator().GetIndexes(table)) {
			unique, _ := index.Unique()
			all = append(all, fmt.Sprintf("%s has %s of %s unique=%t", table, cmp.Or(index.Name(), "an index"), strings.Join(index.Columns(), ", "), unique))
		}
	}
	slices.Sort(all)
	return all
}
