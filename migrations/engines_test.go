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
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func pending(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	return check.Must[[]string](t)(migrations.Pending(gdb))
}

func TestUpMakesTheSchemaOnce(t *testing.T) {
	t.Parallel()
	gdb := testsupport.EmptyDB(t)
	check.Equal(t, "what has to be done", pending(t, gdb), []string{"0001_baseline"})

	// As when several servers start on one new database, which no two can on a file.
	servers := 4
	if gdb.Name() == db.SQLite {
		servers = 1
	}
	var wg sync.WaitGroup
	for range servers {
		wg.Go(func() {
			if err := migrations.Up(t.Context(), gdb, testsupport.Logger()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check.Equal(t, "what is left to do", pending(t, gdb), []string(nil))
	check.OK(t, migrations.Verify(gdb))
}

func TestCurrentRefusesTheDatabaseOfAnotherVersion(t *testing.T) {
	t.Parallel()
	gdb := testsupport.EmptyDB(t)
	check.Fails(t, migrations.Current(gdb), "is not up to date")
	check.Equal(t, "what is to be done still", pending(t, gdb), []string{"0001_baseline"})

	check.OK(t, migrations.Up(t.Context(), gdb, testsupport.Logger()))
	check.OK(t, migrations.Current(gdb))
	check.OK(t, gdb.Exec("DROP TABLE leases").Error)
	check.Fails(t, migrations.Current(gdb), "lacks the table leases")
}

// A server that is put back to an older version must not go to work on what it does not know.
// No later version can teach that to the ones before it.
func TestUpRefusesWhatANewerVersionHasChanged(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	check.OK(t, migrations.Up(t.Context(), gdb, testsupport.Logger()))
	check.OK(t, gdb.Exec("INSERT INTO schema_migrations (id) VALUES ('0002_to_come')").Error)
	check.Fails(t, migrations.Up(t.Context(), gdb, testsupport.Logger()), "a newer version")
	check.Fails(t, migrations.Current(gdb), "a newer version")
}

func TestDatabasesOnOneServerDoNotWaitForEachOther(t *testing.T) {
	t.Parallel()
	one, other := testsupport.EmptyDB(t), testsupport.EmptyDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	check.OK(t, migrations.Locked(ctx, one, func() error {
		return migrations.Locked(ctx, other, func() error { return nil })
	}))
}

func TestUpStopsWhenTheServerIsToldTo(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	check.Fails(t, migrations.Up(ctx, testsupport.EmptyDB(t), testsupport.Logger()), "canceled")
}

// A name that an engine keeps for itself works only where somebody thought of quoting it.
func TestNoNameIsOneThatAnEngineKeeps(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	query := map[string]string{
		db.Postgres: "SELECT word FROM pg_get_keywords() WHERE catcode = 'R'",
		db.MySQL:    "SELECT word FROM information_schema.keywords WHERE reserved = 1",
	}[gdb.Name()]
	if query == "" {
		return // SQLite takes any of the others' names, and has no list of its own.
	}
	var kept []string
	if err := gdb.Raw(query).Scan(&kept).Error; err != nil {
		return // MariaDB does not say which of its words it keeps. They are MySQL's.
	}
	check.True(t, "the list is not empty", len(kept) > 50)

	tables := check.Must[[]string](t)(gdb.Migrator().GetTables())
	for _, table := range tables {
		names := []string{table}
		for _, column := range check.Must[[]gorm.ColumnType](t)(gdb.Migrator().ColumnTypes(table)) {
			names = append(names, column.Name())
		}
		for _, name := range names {
			if slices.ContainsFunc(kept, func(word string) bool { return strings.EqualFold(word, name) }) {
				t.Errorf("%s in %s is a word that the engine keeps", name, table)
			}
		}
	}
}
