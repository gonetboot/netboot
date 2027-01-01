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

// Package testsupport makes what a test needs and would be long about making itself, which
// is a real database above all.
package testsupport

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/migrations"
)

// OpenDB gives a test a database of its own, with every table and no rows.
func OpenDB(t testing.TB) *gorm.DB {
	t.Helper()
	server := engineServer(t)
	if server == nil {
		file := filepath.Join(t.TempDir(), "netboot.db")
		if err := os.WriteFile(file, sqliteWithSchema(t), 0o600); err != nil {
			t.Fatalf("write the test database: %v", err)
		}
		return open(t, config.Database{Engine: db.SQLite, Name: file})
	}

	one := take(t, *server)
	t.Cleanup(func() { one.giveBack(t) })
	gdb := one.withTables(t)
	if err := empty(gdb); err != nil {
		t.Fatalf("empty the test database: %v", err)
	}
	return gdb
}

// EmptyDB gives a test a database of its own without any tables, for a test about those.
func EmptyDB(t testing.TB) *gorm.DB {
	t.Helper()
	server := engineServer(t)
	if server == nil {
		return open(t, config.Database{Engine: db.SQLite, Name: filepath.Join(t.TempDir(), "netboot.db")})
	}
	one := take(t, *server)
	t.Cleanup(func() { one.giveBack(t) })
	// It is another one beside that, or whatever this test makes would be handed on with it.
	beside := shared{Database: one.Database}
	beside.Name += withoutTables
	beside.create(t)
	t.Cleanup(func() { run(t, fmt.Sprintf(statements[beside.Engine].drop, beside.Name)) })
	return open(t, beside.Database)
}

// Logger says nothing, for whatever has to be given one.
func Logger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func open(t testing.TB, cfg config.Database) *gorm.DB {
	t.Helper()
	dsn := cfg.DSN()
	if cfg.Engine == db.SQLite {
		// What a test writes need not survive a power cut.
		dsn += "&_pragma=synchronous(OFF)"
	}
	gdb, err := db.Open(cfg.Engine, dsn, logger.Discard)
	if err != nil {
		t.Fatalf("open the test database: %v", err)
	}
	pool, err := gdb.DB()
	if err != nil {
		t.Fatalf("open the test database: %v", err)
	}
	// Many packages are tested at once, and share what connections the server allows.
	pool.SetMaxOpenConns(8)
	t.Cleanup(func() { _ = pool.Close() })
	return gdb
}

// sqliteWithSchema is the file of a database with every table. It is made once for all the
// tests of a package, because copying it takes a hundredth of the time of making it.
var sqliteSchema = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "netboot-test")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	file := filepath.Join(dir, "netboot.db")
	gdb, err := db.Open(db.SQLite, config.Database{Engine: db.SQLite, Name: file}.DSN(), logger.Discard)
	if err != nil {
		return nil, err
	}
	pool, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	if err := migrations.Up(context.Background(), gdb, Logger()); err != nil {
		_ = pool.Close()
		return nil, err
	}
	// Closing puts what is in the write-ahead log into the file.
	if err := pool.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(file) //nolint:gosec // made above
})

func sqliteWithSchema(t testing.TB) []byte {
	t.Helper()
	file, err := sqliteSchema()
	if err != nil {
		t.Fatalf("make the tables: %v", err)
	}
	return file
}
