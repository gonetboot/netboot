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

// EventKind is what happened.
type EventKind string

// What can happen.
const (
	EventAdded     EventKind = "added"      // somebody added the machine
	EventToInstall EventKind = "to_install" // somebody asked for it to be installed
	EventToStart   EventKind = "to_start"   // or to be started from what does not install
	EventBooted    EventKind = "booted"     // it fetched its boot script
	EventStarted   EventKind = "started"    // it began installing
	EventFinished  EventKind = "finished"   // it finished installing, or somebody said that it had
	EventStopped   EventKind = "stopped"    // it stopped, or could not be told what to boot
	EventOwnDisk   EventKind = "own_disk"   // it was sent to its own disk, or somebody asked for that
	EventStranger  EventKind = "stranger"   // a machine that nobody has added asked to boot
)

// Event is something that happened to a machine. There can be millions, and pages show the
// last of a machine, of a kind, or of both. So the indexes for these end with the id, and have
// them in order.
type Event struct {
	ID   uint64    `gorm:"column:id;primaryKey;index:idx_events_machine_id,priority:2;index:idx_events_kind,priority:2;index:idx_events_machine_id_kind,priority:3"`
	At   time.Time `gorm:"column:happened_at;not null;index:idx_events_happened_at"`
	Kind EventKind `gorm:"column:kind;size:16;not null;index:idx_events_kind,priority:1;index:idx_events_machine_id_kind,priority:2"`

	// MachineID is nothing for a machine that nobody has added, which is known by its MAC.
	MachineID *uint64  `gorm:"column:machine_id;index:idx_events_machine_id,priority:1;index:idx_events_machine_id_kind,priority:1"`
	Machine   *Machine `gorm:"foreignKey:MachineID;constraint:OnDelete:CASCADE"`
	MAC       MAC      `gorm:"column:mac;size:17"`
	// Address is the one it asked from.
	Address IP `gorm:"column:address;size:45"`

	// Person is who did it, and System what was installed or started, as each was called then:
	// both may be gone by the time somebody reads this.
	Person string `gorm:"column:person;size:255;not null"`
	System string `gorm:"column:system_name;size:255;not null"`
	// Detail is why, in a sentence, or the disk that something was installed onto.
	Detail string `gorm:"column:detail;type:text;not null"`
	// Seconds is how long an install took that has finished.
	Seconds int `gorm:"column:seconds;not null"`
}

// TableName is the name of the table.
func (Event) TableName() string { return "events" }
