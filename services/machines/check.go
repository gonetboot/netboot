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
	"cmp"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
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

// draftOf is a machine that is here with a change made to it.
func draftOf(machine models.Machine, change Change) draft {
	change.put(&machine)
	return draft{Machine: machine, want: change.Cards, wrong: apierr.Fields{}}
}

// newDraft is one that is not here yet. It boots from its own disk until somebody says
// otherwise.
func newDraft(want Change) draft {
	want.Cards = cmp.Or(want.Cards, &[]Card{{}})
	return draftOf(models.Machine{Stage: models.StageProduction, NextBoot: models.BootOwnDisk, Token: installs.NewToken()}, want)
}

// check makes of drafts what is to be kept of them, and says all that is wrong with them. Each
// is looked at beside the others and beside every other machine here. Where there can be several
// of them, what is wrong with one is said with its place before the field.
func (s *Service) check(tx *gorm.DB, all []draft, several bool) error {
	instead := make(map[uint64]bool, len(all))
	for i := range all {
		instead[all[i].ID] = true
	}
	others, err := s.others(tx, instead)
	if err != nil {
		return err
	}
	for i := range all {
		if all[i].want == nil {
			others.hasCards(&all[i].Machine)
		}
	}
	for i := range all {
		others.read(&all[i])
	}
	// Those that name an address have taken it by now, so nobody else here is given it.
	wrong := apierr.Fields{}
	for i := range all {
		others.give(&all[i])
		place := ""
		if several {
			place = fmt.Sprintf("machines.%d.", i)
		}
		under(wrong, place, all[i].wrong)
	}
	return wrong.Err()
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
	book           *networks.Book
	groups         map[uint64]string
	entries, files map[uint64]bool

	names     map[string]owner  // by what the address of their page has
	hostnames map[string]string // whose they are, as are the rest
	macs      map[models.MAC]string
	addresses map[netip.Addr]string
}

// owner is a machine that has a name already.
type owner struct {
	name, group string
	added       bool // together with whoever wants it
}

// others is every machine but those that are to be something else instead.
func (s *Service) others(tx *gorm.DB, instead map[uint64]bool) (*others, error) {
	o := &others{
		groups: map[uint64]string{}, names: map[string]owner{}, hostnames: map[string]string{}, macs: map[models.MAC]string{},
		addresses: map[netip.Addr]string{},
	}
	var groups []models.Group
	if err := tx.Select("id", "name").Find(&groups).Error; err != nil {
		return nil, err
	}
	for _, group := range groups {
		o.groups[group.ID] = group.Name
	}
	var err error
	if o.entries, err = here(tx, &models.BootEntry{}); err != nil {
		return nil, err
	}
	if o.files, err = here(tx, &models.Template{}); err != nil {
		return nil, err
	}

	var machines []models.Machine
	if err := tx.Select("id", "name", "hostname", "group_id").Find(&machines).Error; err != nil {
		return nil, err
	}
	for i := range machines {
		machine := &machines[i]
		if instead[machine.ID] {
			continue
		}
		is := owner{name: machine.Name}
		if machine.GroupID != nil {
			is.group = o.groups[*machine.GroupID]
		}
		o.names[names.Path(machine.Name)] = is
		o.hostnames[strings.ToLower(names.Hostname(machine))] = machine.Name
	}
	if o.book, err = s.networks.Read(tx); err != nil {
		return nil, err
	}
	for _, card := range o.book.Cards {
		if !instead[card.MachineID] {
			o.has(card.Machine, card.MAC, card.Address, card.IPv6Address)
		}
	}
	return o, nil
}

// here is all that there is of a kind, by the ID.
func here(tx *gorm.DB, of any) (map[uint64]bool, error) {
	var ids []uint64
	if err := tx.Model(of).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	all := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		all[id] = true
	}
	return all, nil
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

// hasCards writes down the cards that a machine has.
func (o *others) hasCards(machine *models.Machine) {
	for _, card := range machine.Interfaces {
		o.has(machine.Name, card.MAC, card.Address, card.IPv6Address)
		if card.Address.IsValid() {
			o.book.Take(card.Address.Addr)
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
	if d.TemplateID != nil && !o.files[*d.TemplateID] {
		d.wrong.Add("template_id", "This answer file is not here.")
	}
	o.readNames(d)
	if d.want != nil {
		o.readCards(d, *d.want)
	}

	o.names[names.Path(d.Name)] = owner{name: d.Name, added: true}
	o.hostnames[strings.ToLower(names.Hostname(&d.Machine))] = d.Name
	o.hasCards(&d.Machine)
}

// hasIt says that a machine has the name already which another one was to have, or one that is
// so much like it that their pages could not be told apart.
func (o owner) hasIt(name string) string {
	same := strings.EqualFold(o.name, name)
	is := o.name + " is already a machine"
	switch {
	case o.added && same:
		is = o.name + " is in this list twice"
	case o.added:
		is = o.name + " is in this list too"
	case o.group != "":
		is += ", in " + o.group
	}
	if !same {
		is += ", and " + names.OneAddress
	}
	return is
}

// readNames sees to it that a machine has a name and a hostname that no other one has.
func (o *others) readNames(d *draft) {
	if is, taken := o.names[names.Path(d.Name)]; taken {
		d.wrong.Add("name", "%s.", is.hasIt(d.Name))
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
