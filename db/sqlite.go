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

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	engine "modernc.org/sqlite"
	codes "modernc.org/sqlite/lib"
)

// sqliteDialector is GORM's own SQLite driver on an engine written in Go.
//
// Left alone, GORM's driver uses one written in C. The binaries are built without a C
// compiler, so that they are static and cross-compile, and that one then fails at startup.
type sqliteDialector struct {
	*sqlite.Dialector
}

func openSQLite(dsn string) gorm.Dialector {
	return sqliteDialector{&sqlite.Dialector{DriverName: "sqlite", DSN: dsn}}
}

// Translate turns this engine's errors into GORM's. GORM's own reads the fields of the other
// engine's error, which this one does not have.
func (sqliteDialector) Translate(err error) error {
	e, ok := errors.AsType[*engine.Error](err)
	if !ok {
		return err
	}
	switch e.Code() {
	case codes.SQLITE_CONSTRAINT_UNIQUE, codes.SQLITE_CONSTRAINT_PRIMARYKEY:
		return gorm.ErrDuplicatedKey
	case codes.SQLITE_CONSTRAINT_FOREIGNKEY,
		// How it refuses to delete what another row points at, which it does with a trigger of
		// its own. The schema has none.
		codes.SQLITE_CONSTRAINT_TRIGGER:
		return gorm.ErrForeignKeyViolated
	default:
		return err
	}
}
