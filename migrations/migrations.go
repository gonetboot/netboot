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

// Package migrations is the database schema, and how a database gets to it.
//
// Migrations are Go rather than SQL, because the same schema has to come out on four engines
// whose SQL for it differs. They run at every start. There is no command for it: a step of
// its own is a step that gets forgotten, and then a server runs on a schema older than its
// code.
//
// One that has been released is never changed. It has run somewhere, and two databases that
// ran the same migration would no longer be the same.
package migrations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
)

// record is the table that says which migrations have run.
const record = "schema_migrations"

func all() []*gormigrate.Migration {
	return []*gormigrate.Migration{
		baseline(),
	}
}

// Up brings the database to the schema this version needs, and checks that it got there. One
// that a newer version has changed is refused: what that made of it is not known here.
//
// Servers that start together take turns: the first does the work, and the others find
// nothing left to do. One that is told to stop meanwhile finishes what it has begun, because
// not every engine can undo half of it.
func Up(ctx context.Context, gdb *gorm.DB, log *slog.Logger) error {
	return locked(ctx, gdb, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		pending, err := Pending(gdb)
		if err != nil {
			return err
		}
		if len(pending) > 0 {
			log.Info("bringing the database up to date", "migrations", pending)
			if err := gormigrate.New(gdb, options(gdb), all()).Migrate(); err != nil {
				return fmt.Errorf("bring the database up to date: %w", err)
			}
		}
		return Current(gdb)
	})
}

// Pending is the migrations that have not run, in the order they will.
func Pending(gdb *gorm.DB) ([]string, error) {
	ran := map[string]bool{}
	if gdb.Migrator().HasTable(record) {
		var ids []string
		if err := gdb.Table(record).Pluck("id", &ids).Error; err != nil {
			return nil, fmt.Errorf("read which migrations have run: %w", err)
		}
		for _, id := range ids {
			ran[id] = true
		}
	}
	var pending []string
	for _, m := range all() {
		if !ran[m.ID] {
			pending = append(pending, m.ID)
		}
	}
	return pending, nil
}

// Current refuses a database that is not as this version has it. By itself it is for a command
// beside a server, which must not change what that one is running on.
func Current(gdb *gorm.DB) error {
	pending, err := Pending(gdb)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return errors.New("this database is not up to date with this version of Netboot. Starting the server brings it there")
	}
	if err := Verify(gdb); err != nil {
		return err
	}
	var ran int64
	if err := gdb.Table(record).Count(&ran).Error; err != nil {
		return fmt.Errorf("read which migrations have run: %w", err)
	}
	if int(ran) > len(all()) { // All that this version knows have, so the others are not among them.
		return errors.New("a newer version of Netboot has changed this database. " +
			"Start that one, or start this one on a copy of the database from before")
	}
	return nil
}

func options(gdb *gorm.DB) *gormigrate.Options {
	return &gormigrate.Options{
		TableName:    record,
		IDColumnName: "id",
		IDColumnSize: 255,
		// A migration that fails halfway leaves nothing behind where that can be had. MySQL
		// ends the transaction at every CREATE TABLE, so there it would only look that way.
		UseTransaction: gdb.Name() != db.MySQL,
	}
}
