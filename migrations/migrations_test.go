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

package migrations

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
)

// file is a database without tables. The engines that are servers are for the tests in
// engines_test.go, which can use testsupport.
func file(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := config.Database{Engine: db.SQLite, Name: filepath.Join(t.TempDir(), "n.db")}.DSN()
	gdb, err := db.Open(db.SQLite, dsn, logger.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if pool, err := gdb.DB(); err == nil {
			_ = pool.Close()
		}
	})
	return gdb
}

type lamp struct {
	ID    uint64
	Watts int
	Color string
}

func TestMissingNamesTablesAndColumns(t *testing.T) {
	t.Parallel()
	gdb := file(t)
	models := []any{&lamp{}}
	if got, err := missing(gdb, models); err != nil || len(got) != 1 || got[0] != "the table lamps" {
		t.Errorf("%v and %v, want the table", got, err)
	}
	if err := gdb.Exec("CREATE TABLE lamps (id INTEGER PRIMARY KEY, color TEXT, old TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if got, err := missing(gdb, models); err != nil || len(got) != 1 || got[0] != "lamps.watts" {
		t.Errorf("%v and %v, want the column", got, err)
	}
	if _, err := missing(gdb, []any{"no model"}); err == nil {
		t.Error("something that is no model should be refused")
	}
}

func TestAMigrationThatFailsIsNotOnRecord(t *testing.T) {
	t.Parallel()
	gdb := file(t)
	sorry := errors.New("sorry")
	broken := []*gormigrate.Migration{{ID: "broken", Migrate: func(tx *gorm.DB) error {
		if err := tx.Exec("CREATE TABLE half (n INTEGER)").Error; err != nil {
			return err
		}
		return sorry
	}}}
	if err := gormigrate.New(gdb, options(gdb), broken).Migrate(); !errors.Is(err, sorry) {
		t.Fatalf("%v, want the reason", err)
	}
	if gdb.Migrator().HasTable("half") {
		t.Error("what it had done should have gone with it")
	}
}
