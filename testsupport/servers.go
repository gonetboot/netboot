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
// quick and making its tables is not. So there are never more than tests that run at the same
// time, and a run finds those that the last one has left.

// statements is what the engines say differently. A lock ends with the connection that took
// it, and so with the tests, however they end.
var statements = map[string]struct{ lock, all, drop string }{
	db.Postgres: {
		lock: "SELECT pg_try_advisory_lock(hashtextextended('%s', 0))",
		all:  "SELECT datname FROM pg_database WHERE datname LIKE 'netboot\\_test\\_%'",
		drop: "DROP DATABASE IF EXISTS %s WITH (FORCE)",
	},
	db.MySQL: {
		lock: "SELECT GET_LOCK('%s', 0)",
		all:  "SELECT schema_name FROM information_schema.schemata WHERE schema_name LIKE 'netboot\\_test\\_%'",
		drop: "DROP DATABASE IF EXISTS %s",
	},
}

const (
	// many is how many databases of other code may lie about.
	many = 100
	// withoutTables ends the name of one that is only there while a test has the one that is
	// called the same without this.
	withoutTables = "_bare"
)

// pool is what the tests of this package have taken.
var pool struct {
	sync.Mutex
	server *sql.DB
	locks  *sql.Conn
	free   []*shared
	next   int
}

// shared is a database on a server.
type shared struct {
	config.Database

	made bool // it has its tables, which these tests have seen
}

func take(t testing.TB, server config.Database) *shared {
	t.Helper()
	pool.Lock()
	defer pool.Unlock()
	if last := len(pool.free) - 1; last >= 0 {
		one := pool.free[last]
		pool.free = pool.free[:last]
		return one
	}
	if pool.locks == nil {
		connect(t, server)
	}
	for {
		server.Name = fmt.Sprintf("%s%d", prefix(), pool.next)
		pool.next++
		if lock(t, server) {
			return &shared{Database: server}
		}
	}
}

func giveBack(one *shared) {
	pool.Lock()
	defer pool.Unlock()
	pool.free = append(pool.free, one)
}

func connect(t testing.TB, server config.Database) {
	t.Helper()
	gdb, err := db.Open(server.Engine, server.DSN(), logger.Discard)
	if err == nil {
		pool.server, err = gdb.DB()
	}
	if err == nil {
		pool.locks, err = pool.server.Conn(context.Background())
	}
	if err != nil {
		t.Fatalf("reach %s on %s:%s, which make up starts: %v", server.Engine, server.Host, server.Port, err)
	}
}

func lock(t testing.TB, one config.Database) bool {
	t.Helper()
	var ours bool
	query := fmt.Sprintf(statements[one.Engine].lock, one.Name)
	if err := pool.locks.QueryRowContext(context.Background(), query).Scan(&ours); err != nil {
		t.Fatalf("take the test database %s: %v", one.Name, err)
	}
	return ours
}

// withTables opens it. One of an earlier run has its tables already, unless that was stopped
// on the way.
func (one *shared) withTables(t testing.TB) *gorm.DB {
	t.Helper()
	if !one.made && !one.has(t) {
		one.create(t)
	}
	gdb := open(t, one.Database)
	if one.made {
		return gdb
	}
	if migrations.Up(t.Context(), gdb, Logger()) != nil {
		one.create(t)
		gdb = open(t, one.Database)
		if err := migrations.Up(t.Context(), gdb, Logger()); err != nil {
			t.Fatalf("make the tables: %v", err)
		}
	}
	one.made = true
	return gdb
}

func (one *shared) has(t testing.TB) bool {
	t.Helper()
	return slices.Contains(names(t, one.Engine), one.Name)
}

// create makes it anew and without tables. If there are many that other code has made, whose
// tables were others, one that nobody has makes room for it.
func (one *shared) create(t testing.TB) {
	t.Helper()
	one.made = false
	var others []string
	for _, name := range names(t, one.Engine) {
		if !strings.HasPrefix(name, prefix()) {
			others = append(others, name)
		}
	}
	if len(others) > many {
		dropOne(t, one.Engine, others)
	}
	run(t, fmt.Sprintf(statements[one.Engine].drop, one.Name))
	run(t, "CREATE DATABASE "+one.Name)
}

func dropOne(t testing.TB, engine string, names []string) {
	t.Helper()
	pool.Lock()
	defer pool.Unlock()
	for _, name := range names {
		if lock(t, config.Database{Engine: engine, Name: strings.TrimSuffix(name, withoutTables)}) {
			run(t, fmt.Sprintf(statements[engine].drop, name))
			return
		}
	}
}

func names(t testing.TB, engine string) []string {
	t.Helper()
	rows, err := pool.server.QueryContext(t.Context(), statements[engine].all)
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
	if _, err := pool.server.ExecContext(context.Background(), statement); err != nil {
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
