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

// Package db holds what differs between the database engines, and how a handle on any of
// them is opened. Nothing outside it asks which engine it is on, except the column types in
// models and the migrations.
package db

import (
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The engines, as GORM names them. MariaDB is MySQL here: it speaks the same protocol and
// takes the same SQL.
const (
	SQLite   = "sqlite"
	MySQL    = "mysql"
	Postgres = "postgres"
)

// Open opens a database the one way this server does. Tests open theirs with it as well, so
// that a query behaves in them as it will in production.
//
// It does not connect: whoever calls it pings, with a deadline of their own.
func Open(engine, dsn string, log logger.Interface) (*gorm.DB, error) {
	dialector, err := dialectorFor(engine, dsn)
	if err != nil {
		return nil, err
	}
	return gorm.Open(dialector, &gorm.Config{
		Logger:  log,
		NowFunc: Now,

		// One error for a duplicate key, whichever engine found it: see IsDuplicateKey.
		TranslateError: true,

		// Writes that belong together are put in a transaction by whoever makes them, and
		// one that stands alone does not need one.
		SkipDefaultTransaction: true,

		// PrepareStmt stays off. GORM keeps one set of statements for all connections, and has
		// everybody wait for whoever asks for a new one first. If that one has no connection yet, and
		// those who wait for it have them all, nobody goes on ever again.
		DisableAutomaticPing: true,
	})
}

func dialectorFor(engine, dsn string) (gorm.Dialector, error) {
	switch engine {
	case SQLite:
		return openSQLite(dsn), nil
	case MySQL:
		return openMySQL(dsn)
	case Postgres:
		return openPostgres(dsn)
	default:
		return nil, fmt.Errorf("there is no database engine called %q", engine)
	}
}

// Now is the time as it is kept: in UTC and in whole milliseconds, which is as fine as every
// engine stores it. A time read back is then the time that was written.
func Now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
