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

package testsupport

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"
)

// ErrDatabase is what a database says that was told to fail.
var ErrDatabase = errors.New("the database went away")

// lost is what a database says to a transaction that has to make way for another one. It may
// well succeed when it is tried again, which db.InTx does.
type lost struct{}

func (lost) Error() string    { return "another transaction was in the way" }
func (lost) SQLState() string { return "40001" }

// Faults has a database fail at a statement of the test's choosing.
type Faults struct {
	until atomic.Int64
	loses atomic.Bool
	whose atomic.Int64 // the goroutine whose statements count, or 0 when all do
}

// FaultsIn gives a test the say over when a database fails. Until it says so, none does.
func FaultsIn(t testing.TB, gdb *gorm.DB) *Faults {
	t.Helper()
	f := &Faults{}
	fail := func(tx *gorm.DB) {
		// A query inside another one is only written out, and has no answer to fail with.
		if tx.DryRun {
			return
		}
		if whose := f.whose.Load(); whose != 0 && whose != goroutine() {
			return
		}
		if f.until.Add(-1) != 0 {
			return
		}
		if f.loses.Swap(false) {
			_ = tx.AddError(lost{})
		} else {
			_ = tx.AddError(ErrDatabase)
		}
	}
	on := gdb.Callback()
	for _, err := range []error{
		on.Create().Before("*").Register("test:fail", fail),
		on.Query().Before("*").Register("test:fail", fail),
		on.Update().Before("*").Register("test:fail", fail),
		on.Delete().Before("*").Register("test:fail", fail),
		on.Row().Before("*").Register("test:fail", fail),
		on.Raw().Before("*").Register("test:fail", fail),
	} {
		if err != nil {
			t.Fatalf("have the database fail: %v", err)
		}
	}
	return f
}

// At has the statement fail that is the nth from now, and only that one.
func (f *Faults) At(n int) { f.until.Store(int64(n)) }

// Again has the transaction that the nth statement from now is in be done all over again from
// there, as one is that another was in the way of.
func (f *Faults) Again(n int) {
	f.loses.Store(true)
	f.At(n)
}

// Off has none fail, and reports whether one did.
func (f *Faults) Off() (failed bool) {
	f.loses.Store(false)
	return f.until.Swap(0) <= 0
}

// Each does something with the first statement of it failing, then with the second, and so
// on until none is left to fail. Whatever it does then is done for real. Each failure has to
// be reported by it, and has to leave nothing behind that keeps the last from working.
//
// Only its own statements count. A server that runs beside it has some as well, and so does a
// job that it begins. When one of those failed there was nothing for it to report.
func (f *Faults) Each(t testing.TB, do func() error) {
	t.Helper()
	f.whose.Store(goroutine())
	defer f.whose.Store(0)
	const most = 200
	for n := 1; n < most; n++ {
		f.At(n)
		err := do()
		switch failed := f.Off(); {
		case !failed && err != nil:
			t.Fatalf("after %d failures that were reported, this should have worked: %v", n-1, err)
		case !failed:
			return
		case err == nil:
			t.Fatalf("statement %d failed, and nothing was said of it", n)
		}
	}
	t.Fatalf("this is still not done after %d statements", most)
}

// goroutine is the number of the one that asks for it. Go has that only in its traces, which
// begin with "goroutine 7 [running]:".
func goroutine() int64 {
	trace := make([]byte, 64)
	number, _ := strconv.ParseInt(strings.Fields(string(trace[:runtime.Stack(trace, false)]))[1], 10, 64)
	return number
}
