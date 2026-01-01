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
	"errors"
	"fmt"
	"testing"
)

// The classifier is deliberately narrow: anything it does not recognise is
// fatal, so a real bug surfaces immediately instead of being retried into a
// timeout. This table is that decision written down.
func TestIsRetryable(t *testing.T) {
	retryable := []struct {
		engine string
		err    error
	}{
		{"postgres serialization", errors.New("ERROR: could not serialize access due to concurrent update (SQLSTATE 40001)")},
		{"postgres deadlock", errors.New("ERROR: deadlock detected (SQLSTATE 40P01)")},
		{"mysql deadlock", errors.New("Error 1213: Deadlock found when trying to get lock")},
		{"mysql lock wait", errors.New("Error 1205: Lock wait timeout exceeded; try restarting transaction")},
		{"sqlite busy", errors.New("database is locked")},
		{"sqlite table busy", errors.New("database table is locked: widgets")},
	}

	for _, tc := range retryable {
		t.Run(tc.engine, func(t *testing.T) {
			if !isRetryable(tc.err) {
				t.Errorf("isRetryable(%v) = false, want true", tc.err)
			}
			// Wrapped on the way up through a repository, which is the shape it
			// actually arrives in.
			if !isRetryable(fmt.Errorf("create system: %w", tc.err)) {
				t.Errorf("isRetryable did not see through a wrap of %v", tc.err)
			}
		})
	}

	fatal := []struct {
		name string
		err  error
	}{
		{"nil", nil},
		{"syntax error", errors.New("syntax error at or near \"SELCT\"")},
		{"unique violation", errors.New("duplicate key value violates unique constraint")},
		{"not null", errors.New("null value in column \"name\" violates not-null constraint")},
		{"connection refused", errors.New("dial tcp: connection refused")},
		// A constraint named "deadlock_policy" contains the substring but is
		// not a deadlock. Matching is on the engine's own phrasing, not on the
		// word alone.
		{"unrelated", errors.New("relation \"lock_waits\" does not exist")},
	}

	for _, tc := range fatal {
		t.Run(tc.name, func(t *testing.T) {
			if isRetryable(tc.err) {
				t.Errorf("isRetryable(%v) = true, want false", tc.err)
			}
		})
	}
}
