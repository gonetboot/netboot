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
	"fmt"
	"time"

	"gorm.io/gorm"
)

// lockName identifies the migration lock. A constant string rather than a
// generated one: every replica has to ask for the same lock, which only works
// if the name does not depend on the process.
const lockName = "netboot:migrate"

// lockID is the same lock for PostgreSQL, which takes an integer rather than a
// name. The value is arbitrary and only has to be stable and unlikely to
// collide with another application sharing the database.
const lockID int64 = 7639201

// lockTimeout bounds how long a replica waits for whichever one is migrating.
//
// Two minutes because a baseline migration against an empty database is the
// slowest this legitimately is, and a replica that gives up early would report
// a startup failure for a server that was working perfectly.
const lockTimeout = 2 * time.Minute

// withLock runs fn while holding an exclusive lock across every process using
// this database.
//
// The mechanism differs per engine and so does what it protects against:
//
//   - PostgreSQL and MySQL have advisory locks, so several replicas starting
//     at once genuinely serialise. This is the case that matters: without it
//     they race to create the same tables and all but one fail.
//   - SQLite has no advisory lock and does not need one. The database is a file
//     that a single process opens, and concurrent writers are already
//     serialised by the database-level write lock.
func withLock(gdb *gorm.DB, fn func() error) error {
	switch gdb.Dialector.Name() {
	case "postgres":
		return withPostgresLock(gdb, fn)
	case "mysql":
		return withMySQLLock(gdb, fn)
	default:
		return fn()
	}
}

// conn takes a single dedicated connection from the pool.
//
// Advisory locks are held by a connection, not by a session or a transaction.
// Running the lock and the migration on whatever connection the pool happens to
// hand out would mean releasing a lock that was never taken, or holding one
// after the work is done — so the connection is pinned for the duration.
func conn(ctx context.Context, gdb *gorm.DB) (*sql.Conn, error) {
	pool, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("obtain connection pool: %w", err)
	}
	c, err := pool.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("reserve a connection for the migration lock: %w", err)
	}
	return c, nil
}

func withPostgresLock(gdb *gorm.DB, fn func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), lockTimeout)
	defer cancel()

	c, err := conn(ctx, gdb)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	// pg_advisory_lock blocks until it is granted, and the context timeout is
	// what stops that being forever.
	if _, err := c.ExecContext(ctx, "SELECT pg_advisory_lock($1)", lockID); err != nil {
		return fmt.Errorf("acquire the migration lock: %w", err)
	}
	defer func() {
		// A fresh context: the one above may already be past its deadline, and
		// failing to release the lock would block every later start until the
		// connection is reaped.
		releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer releaseCancel()
		_, _ = c.ExecContext(releaseCtx, "SELECT pg_advisory_unlock($1)", lockID)
	}()

	return fn()
}

func withMySQLLock(gdb *gorm.DB, fn func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), lockTimeout+30*time.Second)
	defer cancel()

	c, err := conn(ctx, gdb)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	// GET_LOCK returns 1 when granted, 0 on timeout, NULL on error.
	var acquired sql.NullInt64
	err = c.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", lockName, int(lockTimeout.Seconds())).Scan(&acquired)
	if err != nil {
		return fmt.Errorf("acquire the migration lock: %w", err)
	}

	if !acquired.Valid || acquired.Int64 != 1 {
		// Timing out is not automatically a failure. The usual reason is that
		// another replica held the lock and has just finished, in which case
		// there is nothing left to do — so ask, rather than assume either way.
		pending, pendingErr := Pending(gdb)
		if pendingErr != nil {
			return fmt.Errorf("migration lock timed out after %s and the pending set could not be read: %w",
				lockTimeout, pendingErr)
		}
		if len(pending) == 0 {
			return nil
		}
		return fmt.Errorf("migration lock timed out after %s with %d migration(s) still pending: %v",
			lockTimeout, len(pending), pending)
	}

	defer func() {
		releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer releaseCancel()
		_, _ = c.ExecContext(releaseCtx, "SELECT RELEASE_LOCK(?)", lockName)
	}()

	return fn()
}
