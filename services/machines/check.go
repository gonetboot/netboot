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

package machines

import (
	"net/netip"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/variables"
)

// draft is a machine as somebody wants it, on its way to be kept.
type draft struct {
	models.Machine
	want  *[]Card // nothing leaves it the ones that it has
	wrong apierr.Fields
}

// under puts what is wrong with a part of something with what is wrong with all of it.
func under(all apierr.Fields, place string, part apierr.Fields) {
	for field, why := range part {
		all[place+field] = why
	}
}

// others is all that a machine cannot have because another one does, and what there is for it
// to choose from. It is read once for as many as are added at a time, and each of these is
// written into it. So it is said as well when two of them want the same.
type others struct {
	book    *networks.Book
	groups  map[uint64]string
	entries map[uint64]bool

	names     map[string]owner
	hostnames map[string]string // whose they are, as are the rest
	macs      map[models.MAC]string
	addresses map[netip.Addr]string
}

// owner is a machine that has a name already.
type owner struct {
	name, group string
	added       bool // together with whoever wants it
}

// others is everybody but one machine.
func (s *Service) others(tx *gorm.DB, but uint64) (*others, error) {
	o := &others{
		groups: map[uint64]string{}, entries: map[uint64]bool{}, names: map[string]owner{}, hostnames: map[string]string{},
		macs: map[models.MAC]string{}, addresses: map[netip.Addr]string{},
	}
	var groups []models.Group
	if err := tx.Select("id", "name").Find(&groups).Error; err != nil {
		return nil, err
	}
	for _, group := range groups {
		o.groups[group.ID] = group.Name
	}
	var entries []uint64
	if err := tx.Model(&models.BootEntry{}).Pluck("id", &entries).Error; err != nil {
		return nil, err
	}
	for _, id := range entries {
		o.entries[id] = true
	}

	var machines []models.Machine
	if err := tx.Select("id", "name", "hostname", "group_id").Where("id <> ?", but).Find(&machines).Error; err != nil {
		return nil, err
	}
	for i := range machines {
		machine := &machines[i]
		is := owner{name: machine.Name}
		if machine.GroupID != nil {
			is.group = o.groups[*machine.GroupID]
		}
		o.names[strings.ToLower(machine.Name)] = is
		o.hostnames[strings.ToLower(names.Hostname(machine))] = machine.Name
	}
	var err error
	if o.book, err = s.networks.Read(tx); err != nil {
		return nil, err
	}
	for _, card := range o.book.Cards {
		if card.MachineID != but {
			o.has(card.Machine, card.MAC, card.Address, card.IPv6Address)
		}
	}
	return o, nil
}

// has writes down that a machine has a card with these.
func (o *others) has(name string, mac models.MAC, addresses ...models.IP) {
	if mac != "" {
		o.macs[mac] = name
	}
	for _, address := range addresses {
		if address.IsValid() {
			o.addresses[address.Addr] = name
		}
	}
}

// read makes of a draft what is to be kept of it, and says all that is wrong with it.
func (o *others) read(d *draft) {
	d.Name = names.Clean(d.wrong, "name", d.Name)
	d.Comment = names.Comment(d.wrong, "comment", d.Comment)
	d.Cmdline = variables.Cmdline(d.wrong, "cmdline", d.Cmdline)
	d.Variables = variables.Clean(d.wrong, "variables", d.Variables)
	if !slices.Contains(models.Stages, d.Stage) {
		d.wrong.Add("stage", "A stage is one of development, testing, staging, production and retired.")
	}
	if d.GroupID != nil && o.groups[*d.GroupID] == "" {
		d.wrong.Add("group_id", "This group is not here.")
	}
	if d.BootEntryID != nil && !o.entries[*d.BootEntryID] {
		d.wrong.Add("boot_entry_id", "This boot entry is not here.")
	}
	o.readNames(d)
	if d.want != nil {
		o.readCards(d, *d.want)
	}

	o.names[strings.ToLower(d.Name)] = owner{name: d.Name, added: true}
	o.hostnames[strings.ToLower(names.Hostname(&d.Machine))] = d.Name
	for _, card := range d.Interfaces {
		o.has(d.Name, card.MAC, card.Address, card.IPv6Address)
		if card.Address.IsValid() {
			o.book.Take(card.Address.Addr)
		}
	}
}

// readNames sees to it that a machine has a name and a hostname that no other one has.
func (o *others) readNames(d *draft) {
	if is, taken := o.names[strings.ToLower(d.Name)]; taken {
		switch {
		case is.added:
			d.wrong.Add("name", "%s is in this list twice.", is.name)
		case is.group != "":
			d.wrong.Add("name", "%s is already a machine, in %s.", is.name, is.group)
		default:
			d.wrong.Add("name", "%s is already a machine.", is.name)
		}
	}

	d.Hostname = strings.TrimSpace(d.Hostname)
	called := names.Hostname(&d.Machine)
	whose := o.hostnames[strings.ToLower(called)]
	switch {
	case d.Hostname != "" && !names.IsHostname(d.Hostname):
		d.wrong.Add("hostname", "A hostname is letters, digits and hyphens, such as web01 or web01.example.net.")
	case d.Hostname != "" && whose != "":
		d.wrong.Add("hostname", "%s has this one.", whose)
	case d.Hostname != "":
	case names.Slug(d.Name) == "", !names.IsHostname(called):
		d.wrong.Add("name", "No hostname can be made of this. It takes letters from a to z or digits, or a hostname of its own.")
	case whose != "":
		d.wrong.Add("name", "%s calls itself %s already. This one needs another name, or a hostname of its own.", whose, called)
	}
}
