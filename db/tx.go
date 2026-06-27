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

package db

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// attempts is how often a transaction is tried when it keeps losing to others.
const attempts = 5

// sqliteWrites is held by whoever is writing to SQLite, which takes one writer at a time.
//
// Without it the second of two writers sits in the engine's own wait, which polls, and under
// load is the difference between a queue and a server that looks hung. It covers every
// handle in the process, because it stands in for a lock on a file.
var sqliteWrites sync.Mutex

// InTx runs fn in a transaction, and again if it lost to another one. So fn must not do
// anything that cannot be done twice, and must use nothing but tx: on SQLite another
// connection would wait for this one for ever.
//
// Given a handle that is in a transaction already, fn joins that one.
func InTx(ctx context.Context, gdb *gorm.DB, fn func(tx *gorm.DB) error) error {
	if _, joined := gdb.Statement.ConnPool.(gorm.TxCommitter); joined {
		return fn(gdb.WithContext(context.WithValue(ctx, held{}, gdb.Statement.Context.Value(held{}))))
	}
	if gdb.Name() == SQLite {
		sqliteWrites.Lock()
		defer sqliteWrites.Unlock()
	}

	var err error
	for attempt := range attempts {
		if err = pause(ctx, attempt); err != nil {
			return err
		}
		if err = gdb.WithContext(context.WithValue(ctx, held{}, map[string]bool{})).Transaction(fn); !isBusy(err) {
			return err
		}
	}
	return fmt.Errorf("the database was busy %d times over: %w", attempts, err)
}

// Still runs fn on the database as it is at one moment, whatever is written meanwhile. It is for
// what is read out of several tables and has to go together. Nobody waits for it, and it writes
// nothing.
func Still(ctx context.Context, gdb *gorm.DB, fn func(tx *gorm.DB) error) error {
	return gdb.WithContext(ctx).Transaction(fn, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
}

// held is where a transaction keeps which tables it is alone with, in its context.
type held struct{}

// Alone has a transaction be the only one that writes to some tables until it is done. It is for
// a rule that no index can hold: two that look at the same moment would both find it kept.
//
// It comes first in the transaction. MySQL goes on seeing what was there when it first looked.
// Whoever needs several has machines first, which is in all rules that are about more than one
// table: two that took them in another order would wait for each other. One that has a table
// already does not ask for it again.
func Alone(tx *gorm.DB, tables ...string) error {
	has, _ := tx.Statement.Context.Value(held{}).(map[string]bool)
	for _, table := range tables {
		if has[table] {
			continue
		}
		if err := alone(tx, table); err != nil {
			return err
		}
		if has != nil {
			has[table] = true
		}
	}
	return nil
}

func alone(tx *gorm.DB, table string) error {
	switch tx.Name() {
	case Postgres:
		return tx.Exec("LOCK TABLE ? IN SHARE ROW EXCLUSIVE MODE", clause.Table{Name: table}).Error
	case MySQL:
		// This holds every row, and the room for another. Of two that find no row at all, one
		// is made to begin again, which InTx does.
		var rows []int
		return tx.Table(table).Clauses(clause.Locking{Strength: "UPDATE"}).Select("1").Find(&rows).Error
	default:
		return nil // SQLite has one that writes at a time, from where it begins.
	}
}

// pause waits longer before each attempt, and never quite as long as another transaction
// doing the same, or the two would meet again.
func pause(ctx context.Context, attempt int) error {
	if attempt == 0 {
		return ctx.Err()
	}
	longest := 10 * time.Millisecond << attempt
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(longest/2 + rand.N(longest/2)): //nolint:gosec // how long to wait is no secret
		return nil
	}
}
