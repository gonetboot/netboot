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

package db_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// shelf and book are enough of a schema to break every rule a database keeps.
type shelf struct {
	ID   uint64
	Name string `gorm:"size:100;uniqueIndex"`
	When *time.Time
}

type book struct {
	ID      uint64
	Title   string `gorm:"size:100"`
	ShelfID uint64
	Shelf   *shelf `gorm:"constraint:OnDelete:RESTRICT"`
}

func shelves(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.EmptyDB(t)
	check.OK(t, gdb.AutoMigrate(&shelf{}, &book{}))
	return gdb
}

func TestOpenRefusesAnEngineItDoesNotKnow(t *testing.T) {
	t.Parallel()
	_, err := db.Open("oracle", "", nil)
	check.Fails(t, err, `"oracle"`)
	_, err = db.Open(db.Postgres, "postgres://db:port/netboot", nil)
	check.Fails(t, err, "port")
	_, err = db.Open(db.MySQL, "netboot", nil)
	check.Fails(t, err, "invalid DSN")
}

func TestEveryEngineSaysTheSameOfAnError(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	check.OK(t, gdb.Create(&shelf{ID: 1, Name: "poems"}).Error)
	check.OK(t, gdb.Create(&book{Title: "one", ShelfID: 1}).Error)

	for name, c := range map[string]struct {
		err error
		is  func(error) bool
	}{
		"a name that is taken":      {gdb.Create(&shelf{Name: "poems"}).Error, db.IsDuplicateKey},
		"a number that is taken":    {gdb.Create(&shelf{ID: 1, Name: "plays"}).Error, db.IsDuplicateKey},
		"a shelf that is not there": {gdb.Create(&book{Title: "two", ShelfID: 9}).Error, db.IsForeignKeyViolation},
		"a shelf with a book on it": {gdb.Delete(&shelf{}, 1).Error, db.IsForeignKeyViolation},
		"nothing by that name":      {gdb.First(&shelf{}, "name = ?", "maps").Error, db.IsNotFound},
	} {
		check.True(t, fmt.Sprintf("%s is seen for what it is: %v", name, c.err), c.is(c.err))
	}
	fault := gdb.Exec("SELECT nothing FROM nowhere").Error
	check.True(t, "a fault in a query is none of these",
		fault != nil && !db.IsDuplicateKey(fault) && !db.IsForeignKeyViolation(fault) && !db.IsNotFound(fault))
}

func TestATimeIsReadBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	now := db.Now()
	check.OK(t, gdb.Create(&shelf{Name: "poems", When: &now}).Error)
	var got shelf
	check.OK(t, gdb.First(&got).Error)
	check.Equal(t, "the time, in the same words", got.When.String(), now.String())
}

func TestInTxKeepsAllOrNothing(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	count := func() (n int64) {
		check.OK(t, gdb.Model(&shelf{}).Count(&n).Error)
		return n
	}

	check.OK(t, db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
		return tx.Create(&shelf{Name: "poems"}).Error
	}))
	check.Equal(t, "shelves after one that worked", count(), int64(1))

	sorry := errors.New("sorry")
	err := db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
		check.OK(t, tx.Create(&shelf{Name: "plays"}).Error)
		return sorry
	})
	check.True(t, "the reason comes back", errors.Is(err, sorry))
	check.Equal(t, "shelves after one that did not", count(), int64(1))
}

func TestInTxJoinsTheOneItIsIn(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	sorry := errors.New("sorry")
	err := db.InTx(t.Context(), gdb, func(outer *gorm.DB) error {
		check.OK(t, db.InTx(t.Context(), outer, func(inner *gorm.DB) error {
			return inner.Create(&shelf{Name: "poems"}).Error
		}))
		return sorry
	})
	check.True(t, "the reason comes back", errors.Is(err, sorry))
	var n int64
	check.OK(t, gdb.Model(&shelf{}).Count(&n).Error)
	check.Equal(t, "shelves, as the inner one went with the outer one", n, int64(0))
}

func TestInTxDoesNothingOnceItsContextIsDone(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := db.InTx(ctx, gdb, func(*gorm.DB) error {
		t.Error("this should not have run")
		return nil
	})
	check.True(t, "it says why", errors.Is(err, context.Canceled))
}

func TestManyWritersAtOnceAllGetTheirTurn(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	check.OK(t, gdb.Create(&shelf{ID: 1, Name: "0"}).Error)

	const writers = 20
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			// Reads what is there and writes one more, which only comes out right when no
			// two do it at once.
			if err := db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
				if err := tx.Exec("UPDATE shelves SET id = id WHERE id = 1").Error; err != nil {
					return err
				}
				var s shelf
				if err := tx.First(&s, 1).Error; err != nil {
					return err
				}
				var n int
				if _, err := fmt.Sscan(s.Name, &n); err != nil {
					return err
				}
				return tx.Model(&s).Update("name", fmt.Sprint(n+1)).Error
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var s shelf
	check.OK(t, gdb.First(&s, 1).Error)
	check.Equal(t, "the count", s.Name, fmt.Sprint(writers))
}

// A page is mostly checked against what is there before any of it is written, and another program
// may be writing for seconds.
func TestOneThatReadsFirstWaitsForAnotherProgramThatWrites(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	connect(t, gdb, 2)

	// InTx has those of one program take turns. This one stands for another program, and so it
	// does without.
	writes, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- gdb.Transaction(func(tx *gorm.DB) error {
			err := tx.Create(&shelf{Name: "poems"}).Error
			close(writes)
			time.Sleep(100 * time.Millisecond)
			return err
		})
	}()
	<-writes

	tries := 0
	check.OK(t, db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
		tries++
		var n int64
		if err := tx.Model(&shelf{}).Count(&n).Error; err != nil {
			return err
		}
		return tx.Create(&shelf{Name: "plays"}).Error
	}))
	check.OK(t, <-done)
	check.Equal(t, "how often it was tried", tries, 1)
}

func TestOneThatIsAloneKeepsARuleThatNoIndexHolds(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	const writers = 8
	connect(t, gdb, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			// The rule is that there is one shelf at most.
			if err := db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
				if err := db.Alone(tx, "shelves"); err != nil {
					return err
				}
				var n int64
				if err := tx.Model(&shelf{}).Count(&n).Error; err != nil || n > 0 {
					return err
				}
				return tx.Create(&shelf{Name: fmt.Sprint(i)}).Error
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var n int64
	check.OK(t, gdb.Model(&shelf{}).Count(&n).Error)
	check.Equal(t, "shelves", n, int64(1))
}

// Somebody asks for something that nobody has asked for yet, while others have every connection. When
// those then ask for the same, they must not wait for the one that waits for them.
func TestNobodyWaitsForWhoeverHasNoConnection(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	const connections = 3
	pool := check.Must[*sql.DB](t)(gdb.DB())
	pool.SetMaxOpenConns(connections)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ask := func(on *gorm.DB) error { return on.Where("name = ?", "poems").Find(&[]shelf{}).Error }

	var has, all sync.WaitGroup
	has.Add(connections)
	goOn, said := make(chan struct{}), make(chan error, connections+1)
	for range connections {
		all.Go(func() {
			said <- db.Still(ctx, gdb, func(tx *gorm.DB) error {
				has.Done()
				<-goOn
				return ask(tx)
			})
		})
	}
	has.Wait()
	all.Go(func() { said <- ask(gdb.WithContext(ctx)) })
	for pool.Stats().WaitCount == 0 && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	close(goOn)
	all.Wait()
	for range connections + 1 {
		check.OK(t, <-said)
	}
}

// Somebody else can change a row between when it is looked at and when it is taken. MySQL shows it
// as it is by then to whoever takes it, and MariaDB has them begin again.
func TestARowThatIsTakenIsAsItIsByThen(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	if gdb.Name() == db.SQLite {
		t.Skip("there, nobody else writes meanwhile")
	}
	connect(t, gdb, 2)
	check.OK(t, gdb.Create(&shelf{ID: 1, Name: "poems"}).Error)
	var taken shelf
	changed := false
	check.OK(t, db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
		var seen shelf
		if err := tx.First(&seen, 1).Error; err != nil {
			return err
		}
		if !changed {
			changed = true
			check.OK(t, gdb.Model(&shelf{ID: 1}).Update("name", "plays").Error)
		}
		taken = shelf{}
		return tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&taken, 1).Error
	}))
	check.Equal(t, "what it is called", taken.Name, "plays")
}

func TestATransactionAsksForATableOnlyOnce(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	faults := testsupport.FaultsIn(t, gdb)
	check.OK(t, db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
		check.OK(t, db.Alone(tx, "shelves"))
		faults.At(1)
		return db.InTx(t.Context(), tx, func(joined *gorm.DB) error { return db.Alone(joined, "shelves") })
	}))
	check.True(t, "it did not ask again", !faults.Off())

	// The next one does, but for SQLite, where there is nothing to ask for.
	asks := gdb.Name() != db.SQLite
	err := db.InTx(t.Context(), gdb, func(tx *gorm.DB) error {
		faults.At(1)
		return db.Alone(tx, "shelves")
	})
	check.Equal(t, "whether it asked, and said that it did not get it", []bool{faults.Off(), err != nil}, []bool{asks, asks})
}

func TestWhatIsReadStillIsOfOneMoment(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	count := func(tx *gorm.DB) (n int64) {
		check.OK(t, tx.Model(&shelf{}).Count(&n).Error)
		return n
	}
	check.OK(t, db.Still(t.Context(), gdb, func(tx *gorm.DB) error {
		check.Equal(t, "shelves", count(tx), int64(0))
		check.OK(t, db.InTx(t.Context(), gdb, func(other *gorm.DB) error {
			return other.Create(&shelf{Name: "poems"}).Error
		}))
		check.Equal(t, "shelves, with another one since", count(tx), int64(0))
		return nil
	}))
	check.Equal(t, "shelves afterwards", count(gdb), int64(1))
}

// connect opens connections beforehand. It takes longer than what some tests do with one, and
// those would never do it at the same time.
func connect(t *testing.T, gdb *gorm.DB, n int) {
	t.Helper()
	pool := check.Must[*sql.DB](t)(gdb.DB())
	pool.SetMaxIdleConns(n)
	open := make([]*sql.Conn, n)
	for i := range open {
		open[i] = check.Must[*sql.Conn](t)(pool.Conn(t.Context()))
	}
	for _, conn := range open {
		check.OK(t, conn.Close())
	}
}

func TestContaining(t *testing.T) {
	t.Parallel()
	gdb := shelves(t)
	for _, name := range []string{"Web 1", "web_2", "web%3", "web!4", "mail"} {
		check.OK(t, gdb.Create(&shelf{Name: name}).Error)
	}
	for text, want := range map[string][]string{
		"WEB":     {"Web 1", "web!4", "web%3", "web_2"},
		"b_":      {"web_2"},
		"b%":      {"web%3"},
		"b!":      {"web!4"},
		"nothing": nil,
	} {
		var got []string
		check.OK(t, db.Containing(gdb.Model(&shelf{}), text, "name", "name").Order("LOWER(name)").Pluck("name", &got).Error)
		slicesEqual(t, text, got, want)
	}
}

// slicesEqual compares names whatever their order, which engines do not agree on for signs.
func slicesEqual(t *testing.T, what string, got, want []string) {
	t.Helper()
	seen := map[string]bool{}
	for _, name := range got {
		seen[name] = true
	}
	wanted := map[string]bool{}
	for _, name := range want {
		wanted[name] = true
	}
	check.Equal(t, what, seen, wanted)
}
