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
	"context"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func pending(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	return check.Must[[]string](t)(migrations.Pending(gdb))
}

func TestUpMakesTheSchemaOnce(t *testing.T) {
	t.Parallel()
	gdb := testsupport.EmptyDB(t)
	check.Equal(t, "what has to be done", pending(t, gdb), []string{"0001_baseline"})

	// As when several servers start on one new database, which no two can on a file.
	servers := 4
	if gdb.Name() == db.SQLite {
		servers = 1
	}
	var wg sync.WaitGroup
	for range servers {
		wg.Go(func() {
			if err := migrations.Up(t.Context(), gdb, testsupport.Logger()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check.Equal(t, "what is left to do", pending(t, gdb), []string(nil))
	check.OK(t, migrations.Verify(gdb))
}

func TestUpStopsWhenTheServerIsToldTo(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	check.Fails(t, migrations.Up(ctx, testsupport.EmptyDB(t), testsupport.Logger()), "canceled")
}
