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

// Outcome is how an install ended.
type Outcome string

// The outcomes.
const (
	// OutcomeNone is of one that has not ended, or that nothing has been heard of since.
	OutcomeNone     Outcome = ""
	OutcomeFinished Outcome = "finished"
	OutcomeStopped  Outcome = "stopped"
	// OutcomeReplaced is of one that somebody decided against: to begin again, or not to.
	OutcomeReplaced Outcome = "replaced"
)

// Install is one time that a machine was installed. How long the ones of a system took here
// is what says how long the next one will.
type Install struct {
	ID uint64 `gorm:"column:id;primaryKey"`

	// Machine and BootEntry may be deleted, and then what was installed that day still counts.
	MachineID   *uint64    `gorm:"column:machine_id;index:idx_installs_machine_id"`
	Machine     *Machine   `gorm:"foreignKey:MachineID;constraint:OnDelete:SET NULL"`
	BootEntryID *uint64    `gorm:"column:boot_entry_id;index:idx_installs_boot_entry_id"`
	BootEntry   *BootEntry `gorm:"foreignKey:BootEntryID;constraint:OnDelete:SET NULL"`

	// System is what was installed, as it was called then.
	System string `gorm:"column:system_name;size:255;not null"`

	// How far it came, a step after another. A machine says nothing of itself but by what it
	// asks for, so each is when it asked.
	BootloaderAt *time.Time `gorm:"column:bootloader_at"`
	StartedAt    time.Time  `gorm:"column:started_at;not null;index:idx_installs_started_at"` // its boot script
	AnsweredAt   *time.Time `gorm:"column:answered_at"`                                       // its answer file
	// EndedAt is when it said how that went. It is nothing for one that somebody said had
	// finished, because nobody knows when.
	EndedAt     *time.Time `gorm:"column:ended_at"`
	RestartedAt *time.Time `gorm:"column:restarted_at"` // it asked to boot again

	Outcome Outcome `gorm:"column:outcome;size:16;not null"`
	// Reason is why it stopped, in the words of the installer.
	Reason string `gorm:"column:reason;type:text;not null"`
}

// TableName is the name of the table.
func (Install) TableName() string { return "installs" }

// Took is how long it took, for one that has ended.
func (i Install) Took() time.Duration {
	if i.EndedAt == nil {
		return 0
	}
	return i.EndedAt.Sub(i.StartedAt)
}
