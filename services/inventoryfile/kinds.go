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
	"fmt"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/machines"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/templates"
)

// These hand each kind to the service that looks after it, with all that the file says. What the
// file does not say is none, and is handed over as well: otherwise it would stay as it is.

func (a *applying) network(file []Network, on *networks.Service) *lot[Network] {
	return &lot[Network]{
		applying: a, kind: "network", file: file, look: a.here.networks,
		draft: func(id uint64, to Network) (Network, error) {
			row, err := on.Draft(a.ctx, id, to.change())
			return as(networkOf, row, err)
		},
		save: func(id uint64, to Network) error {
			add := func(ctx context.Context, _ networks.Change) (*models.Network, error) {
				return on.Add(ctx, networks.NewNetwork{
					Name: to.Name, Comment: to.Comment, Subnet: to.Subnet, Gateway: to.Gateway, NameServers: to.NameServers,
					Domain: to.Domain, MTU: int(to.MTU), RangeFrom: to.RangeFrom, RangeTo: to.RangeTo,
				})
			}
			return save(a.ctx, id, to.change(), add, on.Change)
		},
		remove: func(id uint64) error { return on.Delete(a.ctx, id) },
		aside: func(was *has[Network], to Network) error {
			// One that only grows or shrinks is in nobody's way for long, and must not forget what
			// it has given out of the addresses that it keeps.
			if was.is.subnet().Overlaps(to.subnet()) {
				return nil
			}
			// Nobody has these addresses, and there are four of them for each network.
			subnet := fmt.Sprintf("240.%d.%d.%d/30", was.id>>14&0xff, was.id>>6&0xff, was.id<<2&0xff)
			_, err := on.Change(a.ctx, was.id, networks.Change{Subnet: &subnet, Gateway: new(""), RangeFrom: new(""), RangeTo: new("")})
			return err
		},
	}
}

func (n Network) change() networks.Change {
	return networks.Change{
		Name: &n.Name, Comment: &n.Comment, Subnet: &n.Subnet, Gateway: &n.Gateway, NameServers: &n.NameServers,
		Domain: &n.Domain, MTU: new(int(n.MTU)), RangeFrom: &n.RangeFrom, RangeTo: &n.RangeTo,
	}
}

func (a *applying) snippet(file []Snippet, on *templates.Service) *lot[Snippet] {
	return &lot[Snippet]{
		applying: a, kind: "snippet", file: file, look: a.here.snippets,
		draft: func(id uint64, to Snippet) (Snippet, error) {
			row, err := on.DraftSnippet(a.ctx, id, Template(to).change())
			return as(func(row *templates.Snippet) Snippet { return Snippet(templateOf((*models.Template)(&row.Snippet))) }, row, err)
		},
		save: func(id uint64, to Snippet) error {
			return save(a.ctx, id, Template(to).change(), on.AddSnippet, on.ChangeSnippet)
		},
		remove: func(id uint64) error { return on.DeleteSnippet(a.ctx, id) },
	}
}

func (a *applying) template(file []Template, on *templates.Service) *lot[Template] {
	return &lot[Template]{
		applying: a, kind: "template", file: file, look: a.here.templates,
		draft: func(id uint64, to Template) (Template, error) {
			row, err := on.Draft(a.ctx, id, to.change())
			return as(func(row *templates.Template) Template { return templateOf(&row.Template) }, row, err)
		},
		save:   func(id uint64, to Template) error { return save(a.ctx, id, to.change(), on.Add, on.Put) },
		remove: func(id uint64) error { return on.Delete(a.ctx, id) },
	}
}

func (t Template) change() templates.Change {
	return templates.Change{Name: &t.Name, Comment: &t.Comment, Format: &t.Format, Body: &t.Body}
}

func (a *applying) entry(file []BootEntry, on *entries.Service) *lot[BootEntry] {
	change := func(e BootEntry) entries.Change {
		return entries.Change{
			Name: &e.Name, Slug: &e.Slug, Description: &e.Description, Icon: &e.Icon, Arch: &e.Arch, Method: &e.Method,
			Kernel: &e.Kernel, Initrds: &e.Initrds, Shim: &e.Shim, Cmdline: &e.Cmdline, Files: &e.Files, WimbootArgs: &e.WimbootArgs,
			Image: &e.Image, Script: &e.Script, Variables: &e.Variables,
			TemplateID: new(a.templates.refer(the("boot entry", e.called()), "template", e.Template)),
		}
	}
	return &lot[BootEntry]{
		applying: a, kind: "boot entry", file: file, look: a.here.entries,
		draft: func(id uint64, to BootEntry) (BootEntry, error) {
			row, err := on.Draft(a.ctx, id, change(to))
			return as(entryOf, row, err)
		},
		save:   func(id uint64, to BootEntry) error { return save(a.ctx, id, change(to), on.Add, on.Put) },
		remove: func(id uint64) error { return on.Delete(a.ctx, id) },
		keep: func(to *BootEntry, is BootEntry) {
			if to.Slug == "" {
				to.Slug = is.Slug
			}
		},
		aside: func(was *has[BootEntry], _ BootEntry) error {
			_, err := on.Put(a.ctx, was.id, entries.Change{Slug: new(fmt.Sprintf("aside-%d", was.id))})
			return err
		},
	}
}

func (a *applying) group(file []Group, on *groups.Service) *lot[Group] {
	change := func(g Group) groups.Change {
		return groups.Change{
			Name: &g.Name, Description: &g.Description, Cmdline: &g.Cmdline, Variables: &g.Variables, Paused: &g.Paused,
			BootEntryID: new(a.entries.refer(the("group", g.called()), "boot_entry", g.BootEntry)),
			TemplateID:  new(a.templates.refer(the("group", g.called()), "template", g.Template)),
		}
	}
	return &lot[Group]{
		applying: a, kind: "group", file: file, look: a.here.groups,
		draft: func(id uint64, to Group) (Group, error) {
			row, err := on.Draft(a.ctx, id, change(to))
			return as(groupOf, row, err)
		},
		save:   func(id uint64, to Group) error { return save(a.ctx, id, change(to), on.Add, on.Put) },
		remove: func(id uint64) error { return on.Delete(a.ctx, id) },
	}
}

// machine is all of the machines. They are not put in one at a time, because each can have what
// another one had.
func (a *applying) machine(file []Machine) *lot[Machine] {
	return &lot[Machine]{
		applying: a, kind: "machine", file: file, look: a.here.machines,
		keep: func(to *Machine, is Machine) {
			switch {
			case to.Interfaces == nil:
				to.Interfaces = is.Interfaces
			case len(to.Interfaces) == 1 && len(is.Interfaces) == 1 && strings.TrimSpace(to.Interfaces[0].Name) == "":
				to.Interfaces = slices.Clone(to.Interfaces)
				to.Interfaces[0].Name = is.Interfaces[0].Name
			}
		},
	}
}

func (m Machine) change(group, entry, file *uint64) machines.Change {
	m.Stage = cmp.Or(m.Stage, models.StageProduction)
	cards := make([]machines.Card, len(m.Interfaces))
	for i, card := range m.Interfaces {
		cards[i] = machines.Card{
			Name: card.Name, MAC: card.MAC, Address: card.Address, Fixed: card.Fixed, Gateway: card.Gateway, MTU: int(card.MTU),
			DNSName: card.DNSName, VLAN: int(card.VLAN), IPv6Address: card.IPv6Address, IPv6Prefix: int(card.IPv6Prefix),
			IPv6Gateway: card.IPv6Gateway, Primary: card.Primary,
		}
	}
	return machines.Change{
		Name: &m.Name, Comment: &m.Comment, Stage: &m.Stage, Hostname: &m.Hostname, GroupID: &group, BootEntryID: &entry,
		TemplateID: &file, Cmdline: &m.Cmdline, Variables: &m.Variables, Cards: &cards,
	}
}

// as is what a service gives, in the words of a file.
func as[Row, T any](of func(*Row) T, row *Row, err error) (is T, _ error) {
	if err == nil {
		is = of(row)
	}
	return is, err
}

// save changes what has an ID, and adds what has none.
func save[Change, Row any](
	ctx context.Context, id uint64, to Change,
	add func(context.Context, Change) (*Row, error), change func(context.Context, uint64, Change) (*Row, error),
) (err error) {
	if id == 0 {
		_, err = add(ctx, to)
	} else {
		_, err = change(ctx, id, to)
	}
	return err
}
