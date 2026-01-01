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

// Package testsupport builds the things a test needs that are awkward to
// construct inline — chiefly a real database.
//
// It is a normal package rather than a _test one, because several test packages
// share it and Go will not let a _test package be imported.
package testsupport

import (
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// Dialect environment variables. The suite runs on SQLite by default, which
// needs nothing installed, and CI re-runs it against each of the other engines
// by setting these. A test that needs an engine whose DSN is not configured
// skips rather than fails, so `go test ./...` works on a laptop with no Docker.
const (
	EnvDialect     = "TEST_DIALECT"
	EnvPostgresDSN = "TEST_POSTGRES_DSN"
	EnvMySQLDSN    = "TEST_MYSQL_DSN"
)

// OpenDB returns a database handle configured exactly as production is.
//
// "Exactly" is the point. A test running against a handle with different
// settings — no error translation, implicit transactions, a different naming
// strategy — tests something the server never does, and the differences it
// misses are the ones that matter.
func OpenDB(t *testing.T) *gorm.DB {
	t.Helper()

	cfg := &gorm.Config{
		// Silent by default: a passing test should print nothing. Raise it by
		// hand when a query is what you are trying to see.
		Logger:                 gormlogger.Default.LogMode(gormlogger.Silent),
		TranslateError:         true,
		SkipDefaultTransaction: true,
		NamingStrategy:         schema.NamingStrategy{SingularTable: false},
		NowFunc:                func() time.Time { return time.Now().UTC() },
	}

	var (
		gdb *gorm.DB
		err error
	)

	switch dialect := os.Getenv(EnvDialect); dialect {
	case "", "sqlite":
		// A file in the test's own temporary directory rather than :memory:.
		// An in-memory database is per-connection unless shared, and the pool
		// opens more than one, so half the queries would run against an empty
		// database. t.TempDir is removed for us when the test ends.
		dsn := t.TempDir() + "/test.db" +
			"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
		gdb, err = gorm.Open(sqlite.Open(dsn), cfg)

	case "postgres":
		dsn := os.Getenv(EnvPostgresDSN)
		if dsn == "" {
			t.Skipf("%s=postgres but %s is unset", EnvDialect, EnvPostgresDSN)
		}
		gdb, err = gorm.Open(postgres.Open(dsn), cfg)

	case "mysql", "mariadb":
		dsn := os.Getenv(EnvMySQLDSN)
		if dsn == "" {
			t.Skipf("%s=%s but %s is unset", EnvDialect, dialect, EnvMySQLDSN)
		}
		gdb, err = gorm.Open(mysql.Open(dsn), cfg)

	default:
		t.Fatalf("unknown %s=%q (want sqlite, postgres, mysql or mariadb)", EnvDialect, dialect)
	}

	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	pool, err := gdb.DB()
	if err != nil {
		t.Fatalf("obtain connection pool: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	// The shared engines are reused across runs, so a test that finds tables
	// left by the last one is testing against state it did not create.
	if os.Getenv(EnvDialect) != "" && os.Getenv(EnvDialect) != "sqlite" {
		ResetSchema(t, gdb)
	}

	return gdb
}

// ResetSchema drops every table in the database.
//
// It loops because tables reference each other and the drop order is not known
// here: each pass removes whatever no longer has a dependent, and the loop ends
// when a pass removes nothing — which either means the database is empty or
// that something is wrong in a way worth failing on rather than spinning over.
func ResetSchema(t *testing.T, gdb *gorm.DB) {
	t.Helper()

	for range 10 {
		all, err := gdb.Migrator().GetTables()
		if err != nil {
			t.Fatalf("list tables: %v", err)
		}

		// SQLite reports its own bookkeeping tables here — sqlite_sequence
		// exists as soon as anything uses AUTOINCREMENT — and they cannot be
		// dropped. Counting them as "remaining" would make every reset fail
		// with a table nobody created.
		tables := make([]string, 0, len(all))
		for _, table := range all {
			if strings.HasPrefix(table, "sqlite_") {
				continue
			}
			tables = append(tables, table)
		}
		if len(tables) == 0 {
			return
		}

		dropped := 0
		for _, table := range tables {
			if err := gdb.Migrator().DropTable(table); err == nil {
				dropped++
			}
		}
		if dropped == 0 {
			t.Fatalf("could not drop remaining tables: %v", tables)
		}
	}
	t.Fatal("schema reset did not converge after 10 passes")
}

// Logger returns a logger that discards everything, for constructing components
// that require one in a test that is not asserting on output.
func Logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(discard{}, nil))
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
