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

// Group is machines that boot the same, set in one place. It has no group above it, so what
// a machine has is its own, or its group's, or its boot entry's, or this server's, and there
// is never a longer way to go to find out.
type Group struct {
	ID          uint64 `gorm:"column:id;primaryKey"`
	Name        string `gorm:"column:name;size:255;not null;uniqueIndex:uidx_machine_groups_name"`
	Description string `gorm:"column:description;type:text;not null"`

	// BootEntryID is what its machines boot that do not name something themselves.
	BootEntryID *uint64    `gorm:"column:boot_entry_id;index:idx_machine_groups_boot_entry_id"`
	BootEntry   *BootEntry `gorm:"foreignKey:BootEntryID;constraint:OnDelete:RESTRICT"`

	// TemplateID is the answer file that its machines get in place of their boot entry's.
	TemplateID *uint64   `gorm:"column:template_id;index:idx_machine_groups_template_id"`
	Template   *Template `gorm:"foreignKey:TemplateID;constraint:OnDelete:RESTRICT"`

	// Cmdline is added to the boot entry's, and Variables to its variables.
	Cmdline   string            `gorm:"column:cmdline;type:text;not null"`
	Variables map[string]string `gorm:"column:variables;type:text;serializer:json;not null"`

	// Paused sends all of them to their own disks, whatever each of them is set to.
	Paused bool `gorm:"column:paused;not null"`

	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table. The plain word is one that MySQL keeps for itself.
func (Group) TableName() string { return "machine_groups" }
