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

import (
	"cmp"
	"slices"
	"time"

	"gorm.io/gorm"
)

// Stage is what a machine is there for, which people sort them by.
type Stage string

// The stages.
const (
	StageDevelopment Stage = "development"
	StageTesting     Stage = "testing"
	StageStaging     Stage = "staging"
	StageProduction  Stage = "production"
	StageRetired     Stage = "retired"
)

// Stages is all of them, in their order.
var Stages = []Stage{StageDevelopment, StageTesting, StageStaging, StageProduction, StageRetired}

// NextBoot is what a machine is told when it next asks to boot.
type NextBoot string

// What it can be told.
const (
	// BootOwnDisk is to go on to its own disk.
	BootOwnDisk NextBoot = "own_disk"
	// BootSystem is to install or start what it is set to boot. That is done once, and its own
	// disk is next again.
	BootSystem NextBoot = "system"
)

// Machine is a computer that boots from here. It is known by the MACs of its interfaces.
type Machine struct {
	ID      uint64 `gorm:"column:id;primaryKey"`
	Name    string `gorm:"column:name;size:255;not null;uniqueIndex:uidx_machines_name"`
	Comment string `gorm:"column:comment;type:text;not null"`
	Stage   Stage  `gorm:"column:stage;size:16;not null"`

	// Hostname is what it calls itself, where that is not what follows from its name.
	Hostname string `gorm:"column:hostname;size:255;not null"`

	GroupID *uint64 `gorm:"column:group_id;index:idx_machines_group_id"`
	Group   *Group  `gorm:"foreignKey:GroupID;constraint:OnDelete:RESTRICT"`

	// BootEntryID is what it boots, where that is not what its group does.
	BootEntryID *uint64    `gorm:"column:boot_entry_id;index:idx_machines_boot_entry_id"`
	BootEntry   *BootEntry `gorm:"foreignKey:BootEntryID;constraint:OnDelete:RESTRICT"`

	// TemplateID is the answer file that it gets in place of its group's and its boot entry's.
	TemplateID *uint64   `gorm:"column:template_id;index:idx_machines_template_id"`
	Template   *Template `gorm:"foreignKey:TemplateID;constraint:OnDelete:RESTRICT"`

	// Cmdline is added to its boot entry's and its group's, and Variables have the last word.
	Cmdline   string            `gorm:"column:cmdline;type:text;not null"`
	Variables map[string]string `gorm:"column:variables;type:text;serializer:json;not null"`

	NextBoot NextBoot `gorm:"column:next_boot;size:16;not null"`

	// Token is in the address of its answer file, which can hold a password and is given to
	// whoever asks. It cannot be guessed, and is another one for each install.
	Token string `gorm:"column:token;size:64;not null;uniqueIndex:uidx_machines_token"`

	Interfaces []Interface `gorm:"foreignKey:MachineID;constraint:OnDelete:CASCADE"`

	// BootloaderAt is when it last asked for a bootloader, and LastBootAt for its boot script.
	// It does the first over DHCP, which another server may answer.
	BootloaderAt *time.Time `gorm:"column:bootloader_at"`
	LastBootAt   *time.Time `gorm:"column:last_boot_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt    time.Time  `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table.
func (Machine) TableName() string { return "machines" }

// AfterFind puts its interfaces in the order in which they were added. PostgreSQL reads one that was
// changed since after all the others.
func (m *Machine) AfterFind(*gorm.DB) error {
	slices.SortFunc(m.Interfaces, func(a, b Interface) int { return cmp.Compare(a.ID, b.ID) })
	return nil
}

// Boots is what it is set to boot: what it names itself, and otherwise what its group does.
// Both have to have been read with it.
func (m Machine) Boots() *BootEntry {
	if m.BootEntry == nil && m.Group != nil {
		return m.Group.BootEntry
	}
	return m.BootEntry
}

// Asked reports whether it is told to boot that when it next asks, and not its own disk.
func (m Machine) Asked() bool {
	return m.NextBoot == BootSystem && (m.Group == nil || !m.Group.Paused)
}

// Interface is a network card of a machine.
type Interface struct {
	ID        uint64 `gorm:"column:id;primaryKey"`
	MachineID uint64 `gorm:"column:machine_id;not null;uniqueIndex:uidx_interfaces_machine_id_name,priority:1"`

	// Name is what the installed system calls it, such as eno1.
	Name string `gorm:"column:name;size:64;not null;uniqueIndex:uidx_interfaces_machine_id_name,priority:2"`
	// MAC is empty for a card that is not there yet.
	MAC MAC `gorm:"column:mac;size:17;uniqueIndex:uidx_interfaces_mac"`

	// Address is its own, and none is whatever it is given. Fixed says that the installed
	// system is told to use it, and does not ask for it.
	Address IP   `gorm:"column:address;size:15;uniqueIndex:uidx_interfaces_address"`
	Fixed   bool `gorm:"column:fixed;not null"`

	// These are the network's where they are not set.
	Gateway IP  `gorm:"column:gateway;size:15"`
	MTU     int `gorm:"column:mtu;not null"`

	DNSName string `gorm:"column:dns_name;size:255;not null"`
	VLAN    int    `gorm:"column:vlan;not null"`

	IPv6Address IP  `gorm:"column:ipv6_address;size:45"`
	IPv6Prefix  int `gorm:"column:ipv6_prefix;not null"`
	IPv6Gateway IP  `gorm:"column:ipv6_gateway;size:45"`

	// Primary is the one that it boots over, and that its hostname belongs to.
	Primary bool `gorm:"column:is_primary;not null"`
}

// TableName is the name of the table.
func (Interface) TableName() string { return "interfaces" }

// Stranger is a machine that asked to boot, and that nobody has added. All that is known of
// it is what it said. It is taken off when it is added, or when somebody says to forget it.
type Stranger struct {
	MAC     MAC       `gorm:"column:mac;size:17;primaryKey"`
	Address IP        `gorm:"column:address;size:45"`
	Times   int       `gorm:"column:times;not null"`
	FirstAt time.Time `gorm:"column:first_at;not null"`
	LastAt  time.Time `gorm:"column:last_at;not null;index:idx_strangers_last_at"`
}

// TableName is the name of the table.
func (Stranger) TableName() string { return "strangers" }
