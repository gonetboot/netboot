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

// Package seed puts rows into the database of a test that other parts look after than the
// one it tries: a test of networks needs machines that are on them, and not all that adds a
// machine. What is not said of a row is filled in so that it can be there.
package seed

import (
	"net/netip"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

func save[T any](t testing.TB, gdb *gorm.DB, row *T, changes []func(*T)) *T {
	t.Helper()
	for _, change := range changes {
		change(row)
	}
	if err := gdb.Create(row).Error; err != nil {
		t.Fatalf("add %T: %v", row, err)
	}
	return row
}

// IP is an address that is known to be one.
func IP(text string) models.IP { return models.IP{Addr: netip.MustParseAddr(text)} }

// Settings has this saved on the pages with the settings, by the names that it has there. A server
// that is started before goes by it once it has looked again.
func Settings(t testing.TB, gdb *gorm.DB, saved map[string]string) {
	t.Helper()
	for name, text := range saved {
		save(t, gdb, &models.Setting{Name: name, Value: text}, nil)
	}
}

// Network adds a network of these addresses.
func Network(t testing.TB, gdb *gorm.DB, name, subnet string, changes ...func(*models.Network)) *models.Network {
	t.Helper()
	return save(t, gdb, &models.Network{Name: name, Subnet: models.Subnet{Prefix: netip.MustParsePrefix(subnet)}}, changes)
}

// Lease adds an address that a network has given out, which is somebody's for an hour.
func Lease(
	t testing.TB, gdb *gorm.DB, network *models.Network, address string, mac models.MAC, changes ...func(*models.Lease),
) *models.Lease {
	t.Helper()
	return save(t, gdb, &models.Lease{
		NetworkID: network.ID, Address: IP(address), MAC: mac, State: models.LeaseTaken, ExpiresAt: db.Now().Add(time.Hour),
	}, changes)
}

// Template adds an answer file.
func Template(t testing.TB, gdb *gorm.DB, name string, changes ...func(*models.Template)) *models.Template {
	t.Helper()
	return save(t, gdb, &models.Template{Name: name, Format: models.FormatPreseed, Body: "d-i mirror/country string manual\n"}, changes)
}

// Snippet adds a piece that any file can include.
func Snippet(t testing.TB, gdb *gorm.DB, name string, changes ...func(*models.Snippet)) *models.Snippet {
	t.Helper()
	return save(t, gdb, &models.Snippet{Name: name, Format: models.FormatAny, Body: "echo " + name + "\n"}, changes)
}

// Entry adds something to boot, which starts a kernel and installs nothing.
func Entry(t testing.TB, gdb *gorm.DB, name string, changes ...func(*models.BootEntry)) *models.BootEntry {
	t.Helper()
	return save(t, gdb, &models.BootEntry{
		Name: name, Slug: names.Slug(name), Arch: models.ArchX8664, Method: models.MethodLinux, Kernel: "/media/" + names.Slug(name) + "/vmlinuz",
	}, changes)
}

// Group adds a group.
func Group(t testing.TB, gdb *gorm.DB, name string, changes ...func(*models.Group)) *models.Group {
	t.Helper()
	return save(t, gdb, &models.Group{Name: name}, changes)
}

// Machine adds a machine, which boots from its own disk.
func Machine(t testing.TB, gdb *gorm.DB, name string, changes ...func(*models.Machine)) *models.Machine {
	t.Helper()
	return save(t, gdb, &models.Machine{Name: name, Stage: models.StageProduction, NextBoot: models.BootOwnDisk, Token: "of " + name}, changes)
}

// On gives a machine an interface with this address, which may be empty.
func On(name string, mac models.MAC, address string) func(*models.Machine) {
	return func(m *models.Machine) {
		card := models.Interface{Name: name, MAC: mac, Primary: len(m.Interfaces) == 0}
		if address != "" {
			card.Address = IP(address)
		}
		m.Interfaces = append(m.Interfaces, card)
	}
}

// Install adds an install of a machine, which goes on.
func Install(
	t testing.TB, gdb *gorm.DB, machine *models.Machine, entry *models.BootEntry, changes ...func(*models.Install),
) *models.Install {
	t.Helper()
	return save(t, gdb, &models.Install{MachineID: &machine.ID, BootEntryID: &entry.ID, System: entry.Name, StartedAt: db.Now()}, changes)
}
