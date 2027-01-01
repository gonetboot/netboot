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

package models

import "time"

// Format is the language that an answer file is written in, which is that of the installer
// that reads it.
type Format string

// The formats.
const (
	FormatPreseed   Format = "preseed"    // Debian
	FormatKickstart Format = "kickstart"  // RHEL and its family, and Fedora
	FormatCloudInit Format = "cloud-init" // Ubuntu
	FormatAutoYaST  Format = "autoyast"   // openSUSE and SLES
	FormatUnattend  Format = "unattend"   // Windows
	FormatIgnition  Format = "ignition"   // CoreOS and Flatcar
	FormatOther     Format = "other"      // what Netboot has no directives for
)

// FormatAny is of a snippet that any template can include.
const FormatAny Format = "any"

// Formats is all that a template can be in.
var Formats = []Format{
	FormatPreseed, FormatKickstart, FormatCloudInit, FormatAutoYaST, FormatUnattend, FormatIgnition, FormatOther,
}

// BodySize is the most that a file may hold, which is more than any installer's needs. It is
// a size that every engine has a column for.
const BodySize = 1 << 20

// Template is an answer file before it is filled in for a machine. It is Jinja, which is what
// such files are written in elsewhere too.
type Template struct {
	ID      uint64 `gorm:"column:id;primaryKey"`
	Name    string `gorm:"column:name;size:255;not null;uniqueIndex:uidx_templates_name"`
	Comment string `gorm:"column:comment;type:text;not null"`
	Format  Format `gorm:"column:format;size:16;not null"`
	Body    string `gorm:"column:body;size:1048576;not null"`

	// Starter is the name of the starter file that it was, if it was one. A new version of
	// Netboot brings those up to date that nobody has changed.
	Starter string `gorm:"column:starter;size:255;not null"`

	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table.
func (Template) TableName() string { return "templates" }

// Snippet is a piece that several templates include.
type Snippet struct {
	ID      uint64 `gorm:"column:id;primaryKey"`
	Name    string `gorm:"column:name;size:255;not null;uniqueIndex:uidx_snippets_name"`
	Comment string `gorm:"column:comment;type:text;not null"`
	Format  Format `gorm:"column:format;size:16;not null"`
	Body    string `gorm:"column:body;size:1048576;not null"`
	Starter string `gorm:"column:starter;size:255;not null"`

	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table.
func (Snippet) TableName() string { return "snippets" }
