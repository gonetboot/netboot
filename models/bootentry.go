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
	"slices"
	"time"
)

// Method is how a machine is handed what it boots, which is what really differs from one
// system to another.
type Method string

// The methods.
const (
	MethodLinux   Method = "linux"   // a kernel and an initrd
	MethodWindows Method = "wimboot" // Windows PE, by way of iPXE's wimboot
	MethodImage   Method = "iso"     // an image, read over the network like a disc
	MethodScript  Method = "ipxe"    // an iPXE script of one's own
)

// Methods is all of them.
var Methods = []Method{MethodLinux, MethodWindows, MethodImage, MethodScript}

// Arch is the kind of processor that something is made for. What is made for another one is
// fetched and then does not start.
type Arch string

// The kinds.
const (
	ArchX8664   Arch = "x86_64"
	ArchAArch64 Arch = "aarch64"
	ArchI386    Arch = "i386"
	ArchARM     Arch = "arm"
)

// Arches is all of them.
var Arches = []Arch{ArchX8664, ArchAArch64, ArchI386, ArchARM}

// WindowsFiles is what Windows PE starts from, in the order that wimboot is given them.
var WindowsFiles = []string{"bootmgr", "bcd", "boot.sdi", "boot.wim"}

// WindowsNeeds are those of them that it does not start without on a processor. The first is for a
// BIOS, which no Arm machine has, and so its images do not have that file either.
func WindowsNeeds(arch Arch) []string {
	if arch == ArchAArch64 {
		return WindowsFiles[1:]
	}
	return WindowsFiles
}

// BootEntry is something that a machine can be told to boot: which files it is, and how they
// are handed over.
type BootEntry struct {
	ID uint64 `gorm:"column:id;primaryKey"`

	// Name is for people: Debian 13. Slug is for paths and for files that are made of what is
	// here, and stays when the name changes: debian-13-x86_64.
	Name        string `gorm:"column:name;size:255;not null;uniqueIndex:uidx_boot_entries_name"`
	Slug        string `gorm:"column:slug;size:255;not null;uniqueIndex:uidx_boot_entries_slug"`
	Description string `gorm:"column:description;type:text;not null"`

	// Icon is the system whose logo it has, or a picture for what is no system.
	Icon   string `gorm:"column:icon;size:32;not null"`
	Arch   Arch   `gorm:"column:arch;size:16;not null"`
	Method Method `gorm:"column:method;size:16;not null"`

	// What it loads. Each is a path on this server or a whole address, and which of them
	// count is up to the method.
	Kernel  string   `gorm:"column:kernel;type:text;not null"`
	Initrds []string `gorm:"column:initrds;type:text;serializer:json;not null"`
	// Shim is a program that vouches for the kernel. Firmware with Secure Boot on starts only what
	// Microsoft has signed, and that is no kernel, but the shim that its makers have.
	Shim    string            `gorm:"column:shim;type:text;not null"`
	Cmdline string            `gorm:"column:cmdline;type:text;not null"`
	Files   map[string]string `gorm:"column:files;type:text;serializer:json;not null"`
	// WimbootArgs is what wimboot is told besides, such as to stop and say what it does.
	WimbootArgs string `gorm:"column:wimboot_args;type:text;not null"`
	Image       string `gorm:"column:image;type:text;not null"`
	Script      string `gorm:"column:script;size:1048576;not null"`

	// TemplateID is the answer file that lets it install by itself, where neither a machine nor
	// its group has another one. Without any it only starts, and may well stop and ask.
	TemplateID *uint64   `gorm:"column:template_id;index:idx_boot_entries_template_id"`
	Template   *Template `gorm:"foreignKey:TemplateID;constraint:OnDelete:RESTRICT"`

	// Variables is what the answer file is told, where a group or a machine does not say
	// otherwise.
	Variables map[string]string `gorm:"column:variables;type:text;serializer:json;not null"`

	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table.
func (BootEntry) TableName() string { return "boot_entries" }

// Lacks names what a machine would need to boot it and it does not have, by its name in the
// API. An entry can be kept before it is finished.
func (e BootEntry) Lacks() []string {
	var lacks []string
	switch e.Method {
	case MethodLinux:
		if e.Kernel == "" {
			lacks = append(lacks, "kernel")
		}
	case MethodWindows:
		for _, name := range WindowsNeeds(e.Arch) {
			if e.Files[name] == "" {
				lacks = append(lacks, name)
			}
		}
	case MethodImage:
		if e.Image == "" {
			lacks = append(lacks, "image")
		}
	case MethodScript:
		if e.Script == "" {
			lacks = append(lacks, "script")
		}
	}
	return slices.Clip(lacks)
}
