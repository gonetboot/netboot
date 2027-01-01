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

package migrations

import (
	"fmt"
	"slices"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// tables is every table, each after those it points at.
func tables() []any {
	return []any{
		&models.Setting{},
		&models.User{},
		&models.Place{},
		&models.Session{},
		&models.APIToken{},
		&models.Network{},
		&models.Lease{},
		&models.Template{},
		&models.Snippet{},
		&models.BootEntry{},
		&models.Media{},
		&models.Group{},
		&models.Machine{},
		&models.Interface{},
		&models.Stranger{},
		&models.Install{},
		&models.Event{},
	}
}

// baseline makes every table, from the models as they are now. So a new database has at once what
// later migrations add, and each of those has to look before it adds anything. A database that a
// release has made gets it only from them.
func baseline() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "0001_baseline",
		Migrate: func(tx *gorm.DB) error {
			if tx.Name() == db.MySQL {
				// Said rather than left to the server, whose own may not hold every letter. With
				// _bin two names are the same when they are written the same, as they are on the
				// other engines, and not when they look alike: jose is not josé.
				tx = tx.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin")
			}
			for _, table := range tables() {
				// What a start that was cut short has made already.
				if tx.Migrator().HasTable(table) {
					continue
				}
				if err := tx.Migrator().CreateTable(table); err != nil {
					return fmt.Errorf("make the table for %T: %w", table, err)
				}
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			for _, table := range slices.Backward(tables()) {
				if err := tx.Migrator().DropTable(table); err != nil {
					return fmt.Errorf("remove the table for %T: %w", table, err)
				}
			}
			return nil
		},
	}
}
