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

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	engine "modernc.org/sqlite"
	codes "modernc.org/sqlite/lib"
)

// IsNotFound reports whether a query for one row found none.
func IsNotFound(err error) bool { return errors.Is(err, gorm.ErrRecordNotFound) }

// IsDuplicateKey reports whether a write was refused because a row like it is there already.
func IsDuplicateKey(err error) bool { return errors.Is(err, gorm.ErrDuplicatedKey) }

// IsForeignKeyViolation reports whether a write was refused because it would leave a row
// pointing at one that is not there, which is mostly a delete of something still in use.
func IsForeignKeyViolation(err error) bool {
	// PostgreSQL has a code of its own for that delete since version 18, which GORM does not know.
	const restrictViolation = "23001"
	return errors.Is(err, gorm.ErrForeignKeyViolated) || stateOf(err) == restrictViolation
}

// stateOf is PostgreSQL's code for what went wrong, and empty for an error of another engine.
func stateOf(err error) string {
	if e, ok := errors.AsType[interface {
		error
		SQLState() string
	}](err); ok {
		return e.SQLState()
	}
	return ""
}

// isBusy reports whether a transaction lost to another one and may well succeed if it is
// tried again. Anything else is a fault in the statement, and trying it again would only
// delay the news.
func isBusy(err error) bool {
	const serializationFailure, deadlockDetected = "40001", "40P01"
	if state := stateOf(err); state != "" {
		return state == serializationFailure || state == deadlockDetected
	}
	if e, ok := errors.AsType[*mysql.MySQLError](err); ok {
		// The last is MariaDB's, for a row that somebody else changed since this one first looked.
		const lockWaitTimeout, deadlock, changedSince = 1205, 1213, 1020
		return e.Number == lockWaitTimeout || e.Number == deadlock || e.Number == changedSince
	}
	if e, ok := errors.AsType[*engine.Error](err); ok {
		// The low byte is the error, and what is above it says which kind of it.
		primary := e.Code() & 0xff
		return primary == codes.SQLITE_BUSY || primary == codes.SQLITE_LOCKED
	}
	return false
}
