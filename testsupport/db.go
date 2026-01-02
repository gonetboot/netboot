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
	"cmp"
	"context"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/migrations"
)

const (
	// engineVariable says which engine the tests run on: sqlite when it is not set, which
	// needs nothing installed, or postgres, mysql or mariadb, which `make up` starts.
	engineVariable = "TEST_ENGINE"
	// addressVariable is where that engine is, if not where `make up` puts it.
	addressVariable = "TEST_ENGINE_ADDR"
)

// servers is the engines that are servers, as docker-compose.yml starts them.
var servers = map[string]config.Database{
	"postgres": {Engine: db.Postgres, Host: "127.0.0.1", Port: "56432", User: "postgres", Name: "postgres", SSLMode: "disable"},
	"mysql":    {Engine: db.MySQL, Host: "127.0.0.1", Port: "56306", User: "root", Name: "mysql"},
	"mariadb":  {Engine: db.MySQL, Host: "127.0.0.1", Port: "56307", User: "root", Name: "mysql"},
}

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

	name, used := borrow()
	if !used {
		create(t, *server, name)
	}
	t.Cleanup(func() { giveBack(name) })
	gdb := open(t, on(*server, name))
	if used {
		if err := empty(gdb); err != nil {
			t.Fatalf("empty the test database: %v", err)
		}
	} else if err := migrations.Up(t.Context(), gdb, Logger()); err != nil {
		t.Fatalf("make the tables: %v", err)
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
	name := databaseName(t.Name())
	create(t, *server, name)
	t.Cleanup(func() { drop(t, *server, name) })
	return open(t, on(*server, name))
}

// Logger says nothing, for whatever has to be given one.
func Logger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func engineServer(t testing.TB) *config.Database {
	t.Helper()
	name := cmp.Or(os.Getenv(engineVariable), "sqlite")
	if name == "sqlite" {
		return nil
	}
	server, ok := servers[name]
	if !ok {
		t.Fatalf("%s is %q, which is not sqlite, postgres, mysql or mariadb", engineVariable, name)
	}
	if addr := os.Getenv(addressVariable); addr != "" {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("%s: %v", addressVariable, err)
		}
		server.Host, server.Port = host, port
	}
	server.Password = "netboot"
	return &server
}

func on(server config.Database, name string) config.Database {
	server.Name = name
	return server
}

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

// databases is those this package's tests have made on a server and are done with. They are
// used again, because emptying one is quick and making its tables is not.
var databases struct {
	sync.Mutex
	free []string
	made int
}

func borrow() (name string, used bool) {
	databases.Lock()
	defer databases.Unlock()
	if last := len(databases.free) - 1; last >= 0 {
		name = databases.free[last]
		databases.free = databases.free[:last]
		return name, true
	}
	databases.made++
	return databaseName(fmt.Sprint(databases.made)), false
}

func giveBack(name string) {
	databases.Lock()
	defer databases.Unlock()
	databases.free = append(databases.free, name)
}

// databaseName is one that no other package's tests use, which run at the same time. It is
// the same on every run, so what a run leaves behind the next one replaces.
func databaseName(what string) string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	sum := fnv.New64a()
	_, _ = fmt.Fprintln(sum, dir, what)
	return fmt.Sprintf("netboot_test_%x", sum.Sum64())
}

func create(t testing.TB, server config.Database, name string) {
	t.Helper()
	drop(t, server, name)
	onServer(t, server, "CREATE DATABASE "+name)
}

func drop(t testing.TB, server config.Database, name string) {
	t.Helper()
	onServer(t, server, "DROP DATABASE IF EXISTS "+name)
}

func onServer(t testing.TB, server config.Database, statement string) {
	t.Helper()
	gdb := open(t, server)
	if err := gdb.Exec(statement).Error; err != nil {
		t.Fatalf("%s on %s:%s, which make up starts: %v", statement, server.Host, server.Port, err)
	}
}

// empty removes every row.
func empty(gdb *gorm.DB) error {
	all, err := gdb.Migrator().GetTables()
	if err != nil {
		return err
	}
	var tables []string
	for _, table := range all {
		if table != "schema_migrations" {
			tables = append(tables, table)
		}
	}
	if len(tables) == 0 {
		return nil
	}
	if gdb.Name() == db.Postgres {
		return gdb.Exec("TRUNCATE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE").Error
	}
	// One connection for all of it, as the switch is for the connection it is said on.
	return gdb.Connection(func(tx *gorm.DB) error {
		statements := []string{"SET FOREIGN_KEY_CHECKS = 0"}
		for _, table := range tables {
			statements = append(statements, "DELETE FROM "+table)
		}
		for _, statement := range append(statements, "SET FOREIGN_KEY_CHECKS = 1") {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
