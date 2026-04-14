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
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"hash/fnv"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

// The databases on a server are shared by all the tests of all packages, whatever run or
// folder these are of. A test takes one that nobody has, and empties it, because that is
// quick and making its tables is not. So a run finds those that the last one has left.

// statements is what the engines say differently. A lock ends with the connection that took
// it, and so with the tests, however they end.
var statements = map[string]struct{ lock, unlock, all, drop string }{
	db.Postgres: {
		lock:   "SELECT pg_try_advisory_lock(hashtextextended('%s', 0))",
		unlock: "SELECT pg_advisory_unlock(hashtextextended('%s', 0))",
		all:    "SELECT datname FROM pg_database WHERE datname LIKE 'netboot\\_test\\_%'",
		drop:   "DROP DATABASE IF EXISTS %s WITH (FORCE)",
	},
	db.MySQL: {
		lock:   "SELECT GET_LOCK('%s', 0)",
		unlock: "SELECT RELEASE_LOCK('%s')",
		all:    "SELECT schema_name FROM information_schema.schemata WHERE schema_name LIKE 'netboot\\_test\\_%'",
		drop:   "DROP DATABASE IF EXISTS %s",
	},
}

const (
	// most is how many databases with the tables of the same code there are, for a server is
	// not quicker with more tests at a time. Whoever wants another waits for one that has ended.
	most = 24
	// patience is how long that takes at most. Tests that have one and want a second could wait
	// for each other for good.
	patience = 10 * time.Second
	// withoutTables ends the name of one that is only there while a test has the one that is
	// called the same without this.
	withoutTables = "_bare"
)

// shared is a database on a server, which one test has at a time.
type shared struct {
	config.Database

	number int
}

var (
	// asking has one test of a package at a time look for one that is free.
	asking sync.Mutex
	// admin is for what is done to databases from outside.
	admin *sql.DB
	// ours is what the tests of this package have now, and the one connection that holds it.
	ours struct {
		sync.Mutex
		locks   *sql.Conn
		numbers map[int]bool
	}
	// last is the number that was given back last, which is the first to look at.
	last atomic.Int64
)

func take(t testing.TB, on config.Database) *shared {
	t.Helper()
	asking.Lock()
	defer asking.Unlock()
	if admin == nil {
		connect(t, on)
	}
	for since := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		for i := range most {
			if n := (int(last.Load()) + i) % most; lock(t, &on, n) {
				return &shared{Database: on, number: n}
			}
		}
		for n := most; time.Since(since) > patience; n++ {
			if lock(t, &on, n) {
				return &shared{Database: on, number: n}
			}
		}
	}
}

func connect(t testing.TB, on config.Database) {
	t.Helper()
	gdb, err := db.Open(on.Engine, on.DSN(), logger.Discard)
	if err == nil {
		admin, err = gdb.DB()
	}
	if err == nil {
		ours.numbers = map[int]bool{}
		ours.locks, err = admin.Conn(context.Background())
	}
	if err != nil {
		t.Fatalf("reach %s on %s:%s, which make up starts: %v", on.Engine, on.Host, on.Port, err)
	}
}

// lock has the server keep the one with this number for a test, unless another has it.
func lock(t testing.TB, on *config.Database, number int) bool {
	t.Helper()
	ours.Lock()
	defer ours.Unlock()
	if ours.numbers[number] {
		return false // for the server, all tests of a package are one
	}
	on.Name = fmt.Sprintf("%s%d", prefix(), number)
	if !locked(t, statements[on.Engine].lock, on.Name) {
		return false
	}
	ours.numbers[number] = true
	return true
}

func (one *shared) giveBack(t testing.TB) {
	t.Helper()
	ours.Lock()
	defer ours.Unlock()
	locked(t, statements[one.Engine].unlock, one.Name)
	delete(ours.numbers, one.number)
	last.Store(int64(one.number))
}

func locked(t testing.TB, statement, name string) (done bool) {
	t.Helper()
	if err := ours.locks.QueryRowContext(context.Background(), fmt.Sprintf(statement, name)).Scan(&done); err != nil {
		t.Fatalf("take the test database %s, or give it back: %v", name, err)
	}
	return done
}

// withTables opens it. One of an earlier test has its tables already, unless that was stopped
// on the way.
func (one *shared) withTables(t testing.TB) *gorm.DB {
	t.Helper()
	if slices.Contains(names(t, one.Engine), one.Name) {
		gdb := open(t, one.Database)
		if migrations.Up(t.Context(), gdb, Logger()) == nil {
			return gdb
		}
	}
	one.create(t)
	gdb := open(t, one.Database)
	if err := migrations.Up(t.Context(), gdb, Logger()); err != nil {
		t.Fatalf("make the tables: %v", err)
	}
	return gdb
}

// create makes it anew and without tables. Where as many are of other code, whose tables were
// others, one that nobody has makes room for it.
func (one *shared) create(t testing.TB) {
	t.Helper()
	var others []string
	for _, name := range names(t, one.Engine) {
		if !strings.HasPrefix(name, prefix()) {
			others = append(others, name)
		}
	}
	if len(others) >= most {
		dropOne(t, one.Engine, others)
	}
	run(t, fmt.Sprintf(statements[one.Engine].drop, one.Name))
	run(t, "CREATE DATABASE "+one.Name)
}

func dropOne(t testing.TB, engine string, names []string) {
	t.Helper()
	ours.Lock()
	defer ours.Unlock()
	for _, name := range names {
		if locked(t, statements[engine].lock, strings.TrimSuffix(name, withoutTables)) {
			run(t, fmt.Sprintf(statements[engine].drop, name))
			locked(t, statements[engine].unlock, strings.TrimSuffix(name, withoutTables))
			return
		}
	}
}

func names(t testing.TB, engine string) []string {
	t.Helper()
	rows, err := admin.QueryContext(t.Context(), statements[engine].all)
	if err != nil {
		t.Fatalf("read which test databases there are: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("read which test databases there are: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read which test databases there are: %v", err)
	}
	return names
}

func run(t testing.TB, statement string) {
	t.Helper()
	if _, err := admin.ExecContext(context.Background(), statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// prefix begins the names of those with the tables that this code makes. It is another one as
// soon as anything in that code is.
var prefix = sync.OnceValue(func() string {
	root, err := os.Getwd() // of a test is the folder of its package
	if err != nil {
		panic(err)
	}
	for !strings.HasSuffix(root, string(filepath.Separator)) {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		root = filepath.Dir(root)
	}
	sum := fnv.New32a()
	for _, part := range []string{"db", "migrations", "models"} {
		files, _ := filepath.Glob(filepath.Join(root, part, "*.go"))
		for _, file := range files {
			if !strings.HasSuffix(file, "_test.go") {
				code, _ := os.ReadFile(file) //nolint:gosec // found above
				_, _ = sum.Write(code)
			}
		}
	}
	return fmt.Sprintf("netboot_test_%08x_", sum.Sum32())
})

// empty removes every row, and has the numbers begin at 1 again.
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
	// One connection for all of it, as the switches are for the connection they are said on.
	return gdb.Connection(func(tx *gorm.DB) error {
		// MySQL tells what it knew yesterday if it is not told to look. MariaDB always looks, and
		// takes what is only for MySQL 8 as a comment.
		if err := tx.Exec("SET FOREIGN_KEY_CHECKS = 0 /*!80000 , information_schema_stats_expiry = 0 */").Error; err != nil {
			return err
		}
		var counted []string
		if err := tx.Raw("SELECT table_name FROM information_schema.tables " +
			"WHERE table_schema = DATABASE() AND auto_increment > 1").Scan(&counted).Error; err != nil {
			return err
		}
		// To truncate a table makes it anew, which takes longer than to delete what is in it.
		var statements []string
		for _, table := range tables {
			how := "DELETE FROM "
			if slices.Contains(counted, table) {
				how = "TRUNCATE "
			}
			statements = append(statements, how+table)
		}
		for _, statement := range append(statements, "SET FOREIGN_KEY_CHECKS = 1") {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
