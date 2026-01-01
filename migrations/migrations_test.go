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

package migrations_test

import (
	"testing"

	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/testsupport"
)

// TestUpDownUp runs every migration forward, all the way back, and forward
// again. A Rollback that does not undo its Migrate fails here rather than on
// the day somebody needs it.
func TestUpDownUp(t *testing.T) {
	gdb := testsupport.OpenDB(t)

	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify after migrate: %v", err)
	}
	if pending, err := migrations.Pending(gdb); err != nil || len(pending) != 0 {
		t.Fatalf("pending after migrate = %v, %v", pending, err)
	}

	for range migrations.All() {
		if err := migrations.Rollback(gdb); err != nil {
			t.Fatalf("rollback: %v", err)
		}
	}
	if missing := migrations.MissingTables(gdb); len(missing) == 0 {
		t.Fatal("rolling everything back left every table in place")
	}

	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	if err := migrations.Verify(gdb); err != nil {
		t.Fatalf("verify after re-migrate: %v", err)
	}
}
