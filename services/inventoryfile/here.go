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

package inventoryfile

import (
	"cmp"
	"context"
	"log/slog"
	"net/netip"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/templates"
)

// Service writes down what is here, and has what is here be what a file says.
type Service struct {
	db      *gorm.DB
	log     *slog.Logger
	files   *library.Library
	systems *catalogue.Catalogue
	own     func() []netip.Addr
}

// New makes one. The files are those that Netboot comes with, the systems those that it knows
// how to get, and own is the addresses that this server is at.
func New(gdb *gorm.DB, log *slog.Logger, files *library.Library, systems *catalogue.Catalogue, own func() []netip.Addr) *Service {
	return &Service{db: gdb, log: log, files: files, systems: systems, own: own}
}

// quiet is the log of the services that are asked here. What they do may well be undone again,
// and in the end one line says all of it.
var quiet = slog.New(slog.DiscardHandler)

// Export is all that somebody has set up here, as it is at one moment.
func (s *Service) Export(ctx context.Context) (*File, error) {
	f := &File{Version: Version}
	err := db.Still(ctx, s.db, func(tx *gorm.DB) (err error) {
		here := reader{tx, s.files}
		f.InstallDefaults, err = defaults.Read(tx)
		return cmp.Or(err,
			export(&f.Networks, here.networks), export(&f.Snippets, here.snippets), export(&f.Templates, here.templates),
			export(&f.BootEntries, here.entries), export(&f.Groups, here.groups), export(&f.Machines, here.machines))
	})
	return f, err
}

func export[T any](to *[]T, read func() ([]has[T], error)) error {
	all, err := read()
	*to = make([]T, 0, len(all))
	for _, one := range all {
		if !one.asItCame {
			*to = append(*to, one.is)
		}
	}
	return err
}

// has is something that is here, as a file says it.
type has[T any] struct {
	id uint64
	is T

	// starter is that Netboot came with it, and asItCame that nobody has changed it since. Every
	// server has those, so no file does.
	starter, asItCame bool
}

// reader reads what is here in the words of a file, all of a kind by name.
type reader struct {
	tx    *gorm.DB
	files *library.Library
}

func (r reader) networks() ([]has[Network], error) {
	return rows(r.tx, func(row *models.Network) has[Network] { return has[Network]{id: row.ID, is: networkOf(row)} })
}

func (r reader) snippets() ([]has[Snippet], error) {
	_, came, err := r.starters()
	if err != nil {
		return nil, err
	}
	return rows(r.tx, func(row *models.Snippet) has[Snippet] {
		is := templateOf((*models.Template)(row))
		return has[Snippet]{id: row.ID, is: Snippet(is), starter: row.Starter != "", asItCame: is.isStill(came[row.ID])}
	})
}

func (r reader) templates() ([]has[Template], error) {
	came, _, err := r.starters()
	if err != nil {
		return nil, err
	}
	return rows(r.tx, func(row *models.Template) has[Template] {
		is := templateOf(row)
		return has[Template]{id: row.ID, is: is, starter: row.Starter != "", asItCame: is.isStill(came[row.ID])}
	})
}

// starters is the files that Netboot came with and whose text nobody has changed, by the ID that
// each has here.
func (r reader) starters() (answers, snippets map[uint64]library.File, err error) {
	files, pieces, err := templates.New(r.tx, quiet, r.files).StarterFiles(r.tx.Statement.Context)
	still := func(all []templates.StarterFile) map[uint64]library.File {
		here := map[uint64]library.File{}
		for _, one := range all {
			if one.State == templates.Here {
				here[one.ID] = one.File
			}
		}
		return here
	}
	return still(files), still(pieces), err
}

// isStill reports whether somebody has left the rest of a starter file alone as well.
func (t Template) isStill(file library.File) bool {
	return t.Name == file.Name && t.Comment == file.Comment && t.Format == file.Format
}

func (r reader) entries() ([]has[BootEntry], error) {
	return rows(r.tx.Preload("Template", called), func(row *models.BootEntry) has[BootEntry] {
		return has[BootEntry]{id: row.ID, is: entryOf(row)}
	})
}

func (r reader) groups() ([]has[Group], error) {
	return rows(r.tx.Preload("BootEntry", called).Preload("Template", called), func(row *models.Group) has[Group] {
		return has[Group]{id: row.ID, is: groupOf(row)}
	})
}

func (r reader) machines() ([]has[Machine], error) {
	tx := r.tx.Preload("Group", called).Preload("BootEntry", called).Preload("Template", called).Preload("Interfaces")
	return rows(tx, func(row *models.Machine) has[Machine] { return has[Machine]{id: row.ID, is: machineOf(row)} })
}

// called has a query bring no more of something than what it is called.
func called(tx *gorm.DB) *gorm.DB { return tx.Select("id", "name") }

func rows[Row any, T thing](tx *gorm.DB, of func(*Row) has[T]) ([]has[T], error) {
	var all []Row
	if err := tx.Find(&all).Error; err != nil {
		return nil, err
	}
	here := make([]has[T], len(all))
	for i := range all {
		here[i] = of(&all[i])
	}
	slices.SortFunc(here, func(a, b has[T]) int { return names.Compare(a.is.called(), b.is.called()) })
	return here, nil
}

func networkOf(row *models.Network) Network {
	return Network{
		Name: row.Name, Comment: row.Comment, Subnet: row.Subnet.String(), Gateway: row.Gateway.String(),
		NameServers: orNil(row.NameServers), Domain: row.Domain, MTU: number(row.MTU),
		RangeFrom: row.RangeFrom.String(), RangeTo: row.RangeTo.String(),
	}
}

func templateOf(row *models.Template) Template {
	return Template{Name: row.Name, Comment: row.Comment, Format: row.Format, Body: row.Body}
}

func entryOf(row *models.BootEntry) BootEntry {
	entry := BootEntry{
		Name: row.Name, Slug: row.Slug, Description: row.Description, Icon: row.Icon, Arch: row.Arch, Method: row.Method,
		Kernel: row.Kernel, Initrds: orNil(row.Initrds), Shim: row.Shim, Cmdline: row.Cmdline, Files: orNil(row.Files),
		WimbootArgs: row.WimbootArgs, Image: row.Image, Script: row.Script, Variables: orNil(row.Variables),
	}
	if row.Template != nil {
		entry.Template = row.Template.Name
	}
	return entry
}

func groupOf(row *models.Group) Group {
	group := Group{Name: row.Name, Description: row.Description, Cmdline: row.Cmdline, Variables: orNil(row.Variables), Paused: row.Paused}
	if row.BootEntry != nil {
		group.BootEntry = row.BootEntry.Name
	}
	if row.Template != nil {
		group.Template = row.Template.Name
	}
	return group
}

func machineOf(row *models.Machine) Machine {
	machine := Machine{
		Name: row.Name, Comment: row.Comment, Stage: row.Stage, Hostname: row.Hostname, Cmdline: row.Cmdline,
		Variables: orNil(row.Variables),
	}
	if row.Group != nil {
		machine.Group = row.Group.Name
	}
	if row.BootEntry != nil {
		machine.BootEntry = row.BootEntry.Name
	}
	if row.Template != nil {
		machine.Template = row.Template.Name
	}
	for _, card := range row.Interfaces {
		machine.Interfaces = append(machine.Interfaces, Interface{
			Name: card.Name, MAC: string(card.MAC), Address: card.Address.String(), Fixed: card.Fixed, Gateway: card.Gateway.String(),
			MTU: number(card.MTU), DNSName: card.DNSName, VLAN: number(card.VLAN), IPv6Address: card.IPv6Address.String(),
			IPv6Prefix: number(card.IPv6Prefix), IPv6Gateway: card.IPv6Gateway.String(),
			Primary: card.Primary && len(row.Interfaces) > 1, // which the only one is without saying so
		})
	}
	slices.SortFunc(machine.Interfaces, func(a, b Interface) int { return names.Compare(a.Name, b.Name) })
	return machine
}

// orNil is what is in a list, and nil for an empty one, so that two that say the same are the
// same.
func orNil[T []string | map[string]string](all T) T {
	if len(all) == 0 {
		return nil
	}
	return all
}
