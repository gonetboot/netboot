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

package config

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/gonetboot/netboot/db"
)

// Database is where everything is kept.
type Database struct {
	Engine   string // db.SQLite, db.MySQL or db.Postgres
	Brand    string // which of them it is, for people: MariaDB is one of MySQL's kind
	Host     string
	Port     string
	Name     string // the path of the file on SQLite
	User     string
	Password string
	SSLMode  string // PostgreSQL's

	// MaxOpenConns is how many connections may be open at once.
	MaxOpenConns int
}

// engines is what people call them, and which each one is.
var engines = map[string]struct{ engine, brand string }{
	"sqlite": {db.SQLite, "SQLite"}, "sqlite3": {db.SQLite, "SQLite"},
	"mysql": {db.MySQL, "MySQL"}, "mariadb": {db.MySQL, "MariaDB"},
	"postgres": {db.Postgres, "PostgreSQL"}, "postgresql": {db.Postgres, "PostgreSQL"},
}

func readDatabase(env *reader) Database {
	name := env.word("DB_DRIVER", db.SQLite)
	chosen, known := engines[strings.ToLower(name)]
	if !known {
		env.refuse("DB_DRIVER", name, "sqlite, postgres, mysql or mariadb")
		chosen = engines["sqlite"]
	}
	return Database{
		Engine:       chosen.engine,
		Brand:        chosen.brand,
		Host:         env.word("DB_HOST", "127.0.0.1"),
		Port:         env.word("DB_PORT", map[string]string{db.MySQL: "3306", db.Postgres: "5432"}[chosen.engine]),
		Name:         env.word("DB_NAME", "netboot.db"),
		User:         env.word("DB_USER", ""),
		Password:     env.text("DB_PASSWORD"),
		SSLMode:      env.word("DB_SSLMODE", "prefer"),
		MaxOpenConns: env.number("DB_MAX_OPEN_CONNS", 25, 1),
	}
}

func (d Database) problems() []string {
	if d.Engine == db.SQLite {
		// Against the working directory, which for a service is rarely where anyone thinks.
		if !filepath.IsAbs(d.Name) && strings.ContainsRune(d.Name, filepath.Separator) {
			return []string{fmt.Sprintf("DB_NAME is %q: give the whole path, from the root", d.Name)}
		}
		return nil
	}

	var out []string
	if d.User == "" {
		out = append(out, "DB_USER has to be set")
	}
	// The lock that keeps two servers from migrating at once is held on a connection of its
	// own, while the migrations run on another. With one, the server waits for itself.
	if d.MaxOpenConns < 2 {
		out = append(out, "DB_MAX_OPEN_CONNS has to be at least 2")
	}
	return out
}

// DSN is how the engine's driver is told where to connect.
func (d Database) DSN() string { return d.dsn(d.Password) }

// String is the same with the password hidden, for logs.
func (d Database) String() string {
	if d.Password == "" {
		return d.dsn("")
	}
	return d.dsn("xxxxx")
}

func (d Database) dsn(password string) string {
	switch d.Engine {
	case db.MySQL:
		return fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s&readTimeout=30s&writeTimeout=30s",
			d.User, password, net.JoinHostPort(d.Host, d.Port), d.Name)

	case db.Postgres:
		return (&url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(d.User, password),
			Host:     net.JoinHostPort(d.Host, d.Port),
			Path:     "/" + d.Name,
			RawQuery: url.Values{"sslmode": {d.SSLMode}}.Encode(),
		}).String()

	default:
		// Reads go on during a write with a write-ahead log, a lock is waited for rather
		// than failed on, and SQLite checks foreign keys only for a connection that asks.
		//
		// A transaction takes the lock for writing as it begins. SQLite does not wait for one
		// that has read something by then: it refuses it at once while another program writes,
		// and `netboot apply` is another program to a server.
		return d.Name + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)" +
			"&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	}
}
