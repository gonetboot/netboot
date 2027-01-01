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
	"strings"

	"gorm.io/gorm"
)

// escapes makes text mean itself in a LIKE: somebody looking for web_1 means the underscore.
// The escape character is one that every engine reads the same way, which a backslash is not.
var escapes = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// Containing narrows a query to the rows with text in any of the columns, whatever its case.
//
// SQLite folds the case of ASCII only, so there a name in another alphabet is found as it was
// written.
func Containing(gdb *gorm.DB, text string, columns ...string) *gorm.DB {
	like := " LIKE ? ESCAPE '!'"
	switch gdb.Name() {
	case Postgres:
		like = " ILIKE ? ESCAPE '!'"
	case MySQL:
		// The tables tell letters apart by how they are written: see migrations.
		like = " COLLATE utf8mb4_unicode_ci" + like
	}
	pattern := "%" + escapes.Replace(text) + "%"

	conditions := make([]string, len(columns))
	values := make([]any, len(columns))
	for i, column := range columns {
		conditions[i], values[i] = column+like, pattern
	}
	return gdb.Where("("+strings.Join(conditions, " OR ")+")", values...)
}
