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

// Package migrations owns the database schema and the order it was built in.
//
// Migrations are Go functions over a *gorm.DB rather than .sql files, because
// the same schema has to be produced on four engines whose DDL differs. A file
// of SQL would have to be written four times and kept in step; the migrator's
// API is written once and emits what each engine needs.
//
// They are applied automatically at every startup, under a lock. There is
// deliberately no `netboot migrate` command: a second step is a step that gets
// skipped, and a server running against a schema older than its code fails in
// ways that are much harder to diagnose than a slow first boot.
//
// Two rules, and neither has an exception:
//
//   - Never edit a migration that has shipped. It has already run somewhere,
//     and changing it means two installations that ran "the same" migration now
//     have different schemas.
//   - Declare new model columns at the end of the struct, so the order
//     AutoMigrate produces for a fresh database and the order AddColumn
//     produces for an existing one agree.
package migrations

import (
	"fmt"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// tableName is where the applied-migration record lives.
const tableName = "schema_migrations"

// All returns every migration, in the order they must be applied.
//
// Appending to this slice is how the schema changes. The IDs are
// NNNN_short_description and are never renumbered.
func All() []*gormigrate.Migration {
	return []*gormigrate.Migration{
		m0001Baseline(),
	}
}

// Run applies every outstanding migration.
//
// The lock is what makes it safe to call at startup on every replica: several
// servers restarting together would otherwise each try to create the same
// tables, and all but one would fail on a duplicate object — or worse, half
// succeed. With it, one migrates and the rest wait and find nothing to do.
func Run(gdb *gorm.DB) error {
	return withLock(gdb, func() error {
		m := gormigrate.New(gdb, options(gdb), All())
		if err := m.Migrate(); err != nil {
			return fmt.Errorf("apply migrations: %w", err)
		}
		return nil
	})
}

// Pending returns the IDs of migrations that have not been applied.
//
// Logged at startup before they run, so the record of what a server changed
// about its own database exists even if the migration then fails.
func Pending(gdb *gorm.DB) ([]string, error) {
	if !gdb.Migrator().HasTable(tableName) {
		ids := make([]string, 0, len(All()))
		for _, m := range All() {
			ids = append(ids, m.ID)
		}
		return ids, nil
	}

	var applied []string
	if err := gdb.Table(tableName).Pluck("id", &applied).Error; err != nil {
		return nil, fmt.Errorf("read %s: %w", tableName, err)
	}

	seen := make(map[string]struct{}, len(applied))
	for _, id := range applied {
		seen[id] = struct{}{}
	}

	var pending []string
	for _, m := range All() {
		if _, ok := seen[m.ID]; !ok {
			pending = append(pending, m.ID)
		}
	}
	return pending, nil
}

// Rollback reverts the most recently applied migration.
//
// Exported for the test that runs every migration down and back up again. It
// is not wired to a command: rolling back a schema under a running server is
// not something to make convenient.
func Rollback(gdb *gorm.DB) error {
	return withLock(gdb, func() error {
		m := gormigrate.New(gdb, options(gdb), All())
		if err := m.RollbackLast(); err != nil {
			return fmt.Errorf("roll back the last migration: %w", err)
		}
		return nil
	})
}

func options(gdb *gorm.DB) *gormigrate.Options {
	opts := *gormigrate.DefaultOptions
	opts.TableName = tableName
	opts.UseTransaction = supportsTransactionalDDL(gdb)
	return &opts
}

// supportsTransactionalDDL reports whether DDL can be rolled back on this
// engine.
//
// PostgreSQL and SQLite can, so a migration that fails half way leaves nothing
// behind. MySQL and MariaDB commit implicitly on every DDL statement, so
// wrapping a migration in a transaction there does not make it atomic — it just
// makes it look atomic, which is worse, because a failure leaves a partly
// migrated schema that the recorded state says never happened.
func supportsTransactionalDDL(gdb *gorm.DB) bool {
	switch gdb.Dialector.Name() {
	case "postgres", "sqlite":
		return true
	default:
		return false
	}
}
