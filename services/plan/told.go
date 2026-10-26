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

package plan

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/variables"
)

// Told is a value that some machines have, and who says so.
type Told struct {
	Value string
	From  variables.Source
	// Of is what the group or the boot entry is called that says it.
	Of       string
	Machines []string
}

// FromNetboot is what nobody has said: it is on the page of the machine or on that of its network.
const FromNetboot variables.Source = "netboot"

// few is how many machines are told of with what only they have, such as their addresses.
const few = 20

// Told is what the machines have that get an answer file, by the names that it says it with. What
// somebody has set is there for all of them, and what Netboot knows by itself for the first few.
func (s *Service) Told(ctx context.Context, file uint64) (map[string][]Told, error) {
	tx := s.db.WithContext(ctx)
	var machines []models.Machine
	if err := answers.With(tx).Preload("Interfaces").Find(&machines).Error; err != nil {
		return nil, err
	}
	var networks []models.Network
	if err := tx.Find(&networks).Error; err != nil {
		return nil, err
	}
	site, err := defaults.Read(tx)
	if err != nil {
		return nil, err
	}
	machines = slices.DeleteFunc(machines, func(m models.Machine) bool {
		gets := answers.For(&m, m.Boots()).File
		return gets == nil || gets.ID != file
	})
	slices.SortFunc(machines, func(a, b models.Machine) int { return names.Compare(a.Name, b.Name) })

	all := map[string][]Told{}
	for i := range machines {
		m := &machines[i]
		p := Plan{Machine: *m, Cards: cards(m.Interfaces, networks), Entry: *m.Boots(), Variables: said(site, m.Boots(), m)}
		from := map[variables.Source]string{variables.FromBootEntry: p.Entry.Name}
		if m.Group != nil {
			from[variables.FromGroup] = m.Group.Name
		}
		for name, v := range p.Variables {
			all[name] = with(all[name], Told{Value: v.Value, From: v.From, Of: from[v.From]}, m.Name)
		}
		if i >= few {
			continue
		}
		for name, value := range known(p.Values()) {
			if _, set := p.Variables[name]; !set {
				all[name] = with(all[name], Told{Value: value, From: FromNetboot}, m.Name)
			}
		}
	}
	return all, nil
}

// with adds a machine to those that have the same.
func with(all []Told, one Told, machine string) []Told {
	at := slices.IndexFunc(all, func(t Told) bool { return t.Value == one.Value && t.From == one.From && t.Of == one.Of })
	if at < 0 {
		one.Machines = []string{machine}
		return append(all, one)
	}
	all[at].Machines = append(all[at].Machines, machine)
	return all
}

// known is what can be shown of all that a template is told: single values, and those of its first
// card and its boot entry, as primary.ip_address.
func known(values map[string]any) map[string]string {
	all := map[string]string{}
	add := func(name string, value any) {
		switch value := value.(type) {
		case string, int, bool:
			all[name] = fmt.Sprint(value)
		case []string:
			all[name] = strings.Join(value, " ")
		}
	}
	for name, value := range values {
		add(name, value)
	}
	for _, name := range []string{"primary", "boot_entry", "group"} {
		of, _ := values[name].(map[string]any)
		for part, value := range of {
			add(name+"."+part, value)
		}
	}
	maps.DeleteFunc(all, func(_, value string) bool { return value == "" })
	return all
}
