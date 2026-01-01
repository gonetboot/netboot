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

// Package models holds the GORM structs and pure per-row methods.
//
// No queries live here. A model that knows how to load itself is a model that
// every package can query from, and the rule that services own their tables
// stops meaning anything.
//
// Widget is the example resource shipped with the skeleton. Rename it to your
// first real resource, or delete it along with services/widgets, api/v1/widgets
// and its line in migrations/0001_baseline.go.
package models

import "time"

// Widget is the example resource.
//
// Every column carries an explicit gorm column tag and every model declares
// TableName, so a Go field rename cannot silently rename a column.
type Widget struct {
	ID          uint64 `gorm:"column:id;primaryKey;autoIncrement"                          json:"id"`
	Name        string `gorm:"column:name;size:255;not null;uniqueIndex:uidx_widgets_name" json:"name"`
	Description string `gorm:"column:description;type:text"                                json:"description"`

	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName is declared explicitly so a Go field rename cannot silently rename
// a table.
func (Widget) TableName() string { return "widgets" }
