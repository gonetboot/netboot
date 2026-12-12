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
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
)

// lockFor is how long to wait for another server that is migrating. Longer than any
// migration takes, or a server would give up on one that is working perfectly.
const lockFor = 2 * time.Minute

// locks take and release one lock that every server on a database has to agree on, so the
// name and the number are fixed. On MySQL it would be one of all the databases there, which
// have nothing to do with each other, so its name says which: by a part of its sum, because a
// lock's name has 64 characters at most. SQLite has none and needs none: its database is a file
// that one server opens.
var locks = map[string]struct{ take, release string }{
	db.Postgres: {"SELECT pg_advisory_lock(7639201)", "SELECT pg_advisory_unlock(7639201)"},
	db.MySQL: {
		fmt.Sprintf("SELECT GET_LOCK(CONCAT('netboot:migrate:', LEFT(SHA2(DATABASE(), 256), 48)), %d)", int(lockFor.Seconds())),
		"SELECT RELEASE_LOCK(CONCAT('netboot:migrate:', LEFT(SHA2(DATABASE(), 256), 48)))",
	},
}

// locked runs fn while no other server on the same database is running it.
//
// The lock belongs to a connection, so it is taken on one that is set aside for it. On one
// from the pool, the release could end up on another and do nothing.
func locked(ctx context.Context, gdb *gorm.DB, fn func() error) error {
	lock, needed := locks[gdb.Name()]
	if !needed {
		return fn()
	}

	pool, err := gdb.DB()
	if err != nil {
		return fmt.Errorf("take the migration lock: %w", err)
	}
	waiting, cancel := context.WithTimeout(ctx, lockFor)
	defer cancel()
	conn, err := pool.Conn(waiting)
	if err != nil {
		return fmt.Errorf("take the migration lock: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if err := take(waiting, conn, gdb.Name(), lock.take); err != nil {
		return fmt.Errorf("take the migration lock: %w", err)
	}
	defer func() {
		// The one above may have run out, and a lock that is kept stops every later start.
		releasing, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(releasing, lock.release)
	}()
	return fn()
}

func take(ctx context.Context, conn *sql.Conn, engine, query string) error {
	if engine == db.Postgres {
		_, err := conn.ExecContext(ctx, query)
		return err
	}
	// MySQL answers 1 when the lock is taken, 0 when it waited in vain, and null for an error.
	var taken sql.NullInt64
	if err := conn.QueryRowContext(ctx, query).Scan(&taken); err != nil {
		return err
	}
	if taken.Int64 != 1 {
		return errors.New("another server has held it all this time")
	}
	return nil
}
