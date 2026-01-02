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
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"gorm.io/gorm"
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
		return fn(gdb.WithContext(ctx))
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
		if err = gdb.WithContext(ctx).Transaction(fn); !isBusy(err) {
			return err
		}
	}
	return fmt.Errorf("the database was busy %d times over: %w", attempts, err)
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
