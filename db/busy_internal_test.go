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
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestIsBusy(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"nothing":                       {nil, false},
		"any other error":               {errors.New("no"), false},
		"PostgreSQL, one after another": {&pgconn.PgError{Code: "40001"}, true},
		"PostgreSQL, a deadlock":        {fmt.Errorf("save: %w", &pgconn.PgError{Code: "40P01"}), true},
		"PostgreSQL, a duplicate":       {&pgconn.PgError{Code: "23505"}, false},
		"MySQL, a deadlock":             {&mysql.MySQLError{Number: 1213}, true},
		"MySQL, waited too long":        {&mysql.MySQLError{Number: 1205}, true},
		"MySQL, a duplicate":            {&mysql.MySQLError{Number: 1062}, false},
		"MariaDB, changed since":        {&mysql.MySQLError{Number: 1020}, true},
	} {
		if got := isBusy(c.err); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func memory(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := Open(SQLite, "file:"+t.TempDir()+"/busy.db", logger.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if pool, err := gdb.DB(); err == nil {
			_ = pool.Close()
		}
	})
	return gdb
}

func TestInTxTriesAgainWhenItLost(t *testing.T) {
	t.Parallel()
	gdb, tries := memory(t), 0
	err := InTx(t.Context(), gdb, func(*gorm.DB) error {
		if tries++; tries < 3 {
			return &mysql.MySQLError{Number: 1213}
		}
		return nil
	})
	if err != nil || tries != 3 {
		t.Errorf("%d tries and %v, want 3 and none", tries, err)
	}
}

func TestInTxGivesUpInTheEnd(t *testing.T) {
	t.Parallel()
	gdb, tries := memory(t), 0
	err := InTx(t.Context(), gdb, func(*gorm.DB) error {
		tries++
		return &mysql.MySQLError{Number: 1213}
	})
	if !isBusy(err) || tries != attempts {
		t.Errorf("%d tries and %v, want %d and the last reason", tries, err, attempts)
	}
}

func TestInTxStopsWaitingWhenItsContextIsDone(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
	defer cancel()
	err := InTx(ctx, memory(t), func(*gorm.DB) error { return &mysql.MySQLError{Number: 1213} })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v, want that the time was up", err)
	}
}

func TestSQLiteSaysWhenItIsBusy(t *testing.T) {
	t.Parallel()
	dsn := "file:" + t.TempDir() + "/busy.db"
	open := func() *gorm.DB {
		gdb, err := Open(SQLite, dsn, logger.Discard)
		if err != nil {
			t.Fatal(err)
		}
		return gdb
	}
	one, other := open(), open()
	if err := one.Exec("CREATE TABLE t (n INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	err := one.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("INSERT INTO t VALUES (1)").Error; err != nil {
			return err
		}
		if err := other.Exec("INSERT INTO t VALUES (2)").Error; !isBusy(err) {
			t.Errorf("%v, want that it is busy", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
