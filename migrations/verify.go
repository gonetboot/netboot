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
	"strings"

	"gorm.io/gorm"
)

// Verify refuses a database that lacks a table or a column this version reads.
//
// The record says which migrations ran, not what they made. A database that another version
// made can have every migration on record and still lack a column. Without this the server
// starts, says it is healthy, and fails on every page that needs it.
func Verify(gdb *gorm.DB) error {
	missing, err := missing(gdb, tables())
	if err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("this database was made by another version of Netboot, and lacks %s. "+
		"Start the version that made it, or start this one on a new database", strings.Join(missing, ", "))
}

func missing(gdb *gorm.DB, models []any) ([]string, error) {
	var out []string
	for _, model := range models {
		stmt := &gorm.Statement{DB: gdb}
		if err := stmt.Parse(model); err != nil {
			return nil, fmt.Errorf("read the columns of %T: %w", model, err)
		}
		table := stmt.Schema.Table
		if !gdb.Migrator().HasTable(model) {
			out = append(out, "the table "+table)
			continue
		}
		found, err := gdb.Migrator().ColumnTypes(model)
		if err != nil {
			return nil, fmt.Errorf("read the columns of %s: %w", table, err)
		}
		have := make(map[string]bool, len(found))
		for _, column := range found {
			have[column.Name()] = true
		}
		for _, name := range stmt.Schema.DBNames {
			if !have[name] {
				out = append(out, table+"."+name)
			}
		}
	}
	return out, nil
}
