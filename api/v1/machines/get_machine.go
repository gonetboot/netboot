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
	"maps"
	"math"
	"slices"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/machines"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/variables"
)

// GetMachine is one of them.
func (h *Handler) GetMachine(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	row, err := h.machines.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toMachine(row, middlewares.SeesSecrets(c)))
}

// machine is all there is to say of one.
type machine struct {
	listed

	Comment string       `json:"comment"`
	Stage   models.Stage `json:"stage"`
	// Hostname is what it was told to call itself, and nothing where that follows from its
	// name. FQDN is what it calls itself in the end, with its domain.
	Hostname string `json:"hostname"`
	FQDN     string `json:"fqdn"`

	Group *group `json:"group"`
	// BootEntry is what it boots, and OwnChoice whether it names that itself, and does not go
	// by its group.
	BootEntry *bootEntry      `json:"boot_entry"`
	OwnChoice bool            `json:"own_choice"`
	NextBoot  models.NextBoot `json:"next_boot"`

	Cmdline string `json:"cmdline"`
	// Variables is those that whoever asks may read, and HiddenVariables the names of the rest.
	Variables       map[string]string `json:"variables"`
	HiddenVariables []string          `json:"hidden_variables"`
	// Told is all that its answer file is told, by whoever has the last word on each.
	Told []told `json:"told"`

	Interfaces []card `json:"interfaces"`

	Install      *install   `json:"install"`
	BootloaderAt *time.Time `json:"bootloader_at"`
	LastBootAt   *time.Time `json:"last_boot_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func toMachine(m *machines.One, secrets bool) machine {
	row := &m.Plan.Machine
	shown, hidden := variables.Shown(row.Variables, secrets)
	fqdn, _ := m.Plan.Values()["fqdn"].(string)
	return machine{
		listed: listed(m.Machine), Comment: row.Comment, Stage: row.Stage, Hostname: row.Hostname, FQDN: fqdn,
		Group: toGroup(m), BootEntry: toBootEntry(m), OwnChoice: row.BootEntryID != nil, NextBoot: row.NextBoot,
		Cmdline: row.Cmdline, Variables: shown, HiddenVariables: hidden, Told: toTold(m.Plan.Variables, secrets),
		Interfaces: toCards(m.Plan), Install: toInstall(m.Last), BootloaderAt: row.BootloaderAt, LastBootAt: row.LastBootAt,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

type group struct {
	named
	Paused  bool   `json:"paused"`
	Cmdline string `json:"cmdline"`
	// Others is how many are in it besides this one, and OthersInstalled how many of those are
	// installed.
	Others          int `json:"others"`
	OthersInstalled int `json:"others_installed"`
}

func toGroup(m *machines.One) *group {
	row := m.Plan.Machine.Group
	if row == nil {
		return nil
	}
	g := &group{ID: row.ID, Name: row.Name, Paused: row.Paused, Cmdline: row.Cmdline, Others: len(m.Others)}
	for _, other := range m.Others {
		if other.State == states.Installed {
			g.OthersInstalled++
		}
	}
	return g
}

type bootEntry struct {
	named
	Method models.Method `json:"method"`
	// Lacks is what it is not finished without, whether or not the machine is to boot it.
	Lacks    []string `json:"lacks"`
	Template *named   `json:"template"`
	// UsualMinutes is about how long an install takes here, and nothing before one has ended.
	UsualMinutes *int `json:"usual_minutes"`
}

func toBootEntry(m *machines.One) *bootEntry {
	row := &m.Plan.Entry
	if m.BootEntryID == nil {
		return nil
	}
	e := &bootEntry{ID: row.ID, Name: row.Name, Method: row.Method, Lacks: append([]string{}, row.Lacks()...)}
	if answers := m.Plan.Answers; answers != nil {
		e.Template = &named{ID: answers.ID, Name: answers.Name}
	}
	if m.Usual > 0 {
		e.UsualMinutes = new(max(1, int(math.Round(m.Usual.Minutes()))))
	}
	return e
}

// told is a variable, and who says so. One that whoever asks may not read has no value here.
type told struct {
	Name   string           `json:"name"`
	Value  string           `json:"value"`
	Hidden bool             `json:"hidden"`
	From   variables.Source `json:"from"`
}

func toTold(all map[string]variables.Value, secrets bool) []told {
	list := make([]told, 0, len(all))
	for _, name := range slices.Sorted(maps.Keys(all)) {
		one := told{Name: name, Value: all[name].Value, From: all[name].From}
		if variables.Secret(name) && !secrets {
			one.Value, one.Hidden = "", true
		}
		list = append(list, one)
	}
	return list
}

// card is one of its interfaces. The gateway and the MTU are nothing where it has those of its
// network.
type card struct {
	Name        string     `json:"name"`
	MAC         models.MAC `json:"mac"`
	Address     models.IP  `json:"address"`
	Fixed       bool       `json:"fixed"`
	Gateway     models.IP  `json:"gateway"`
	MTU         int        `json:"mtu"`
	DNSName     string     `json:"dns_name"`
	VLAN        int        `json:"vlan"`
	IPv6Address models.IP  `json:"ipv6_address"`
	IPv6Prefix  int        `json:"ipv6_prefix"`
	IPv6Gateway models.IP  `json:"ipv6_gateway"`
	Primary     bool       `json:"primary"`
	// Network is what its address is of, if anybody has said something of that.
	Network *network `json:"network"`
}

type network struct {
	named
	Subnet models.Subnet `json:"subnet"`
}

func toCards(p *plan.Plan) []card {
	// A plan has filled in what the network says.
	own := make(map[uint64]models.Interface, len(p.Cards))
	for _, row := range p.Machine.Interfaces {
		own[row.ID] = row
	}
	cards := make([]card, len(p.Cards))
	for i, planned := range p.Cards {
		row := own[planned.ID]
		cards[i] = card{
			Name: row.Name, MAC: row.MAC, Address: row.Address, Fixed: row.Fixed, Gateway: row.Gateway, MTU: row.MTU,
			DNSName: row.DNSName, VLAN: row.VLAN, IPv6Address: row.IPv6Address, IPv6Prefix: row.IPv6Prefix, IPv6Gateway: row.IPv6Gateway,
			Primary: planned.Primary,
		}
		if on := planned.Network; on != nil {
			cards[i].Network = &network{ID: on.ID, Name: on.Name, Subnet: on.Subnet}
		}
	}
	return cards
}

// install is the last one of a machine: how far it came, a step after another.
type install struct {
	System       string         `json:"system"`
	Outcome      models.Outcome `json:"outcome"`
	Reason       string         `json:"reason"`
	BootloaderAt *time.Time     `json:"bootloader_at"`
	StartedAt    time.Time      `json:"started_at"`
	AnsweredAt   *time.Time     `json:"answered_at"`
	EndedAt      *time.Time     `json:"ended_at"`
	RestartedAt  *time.Time     `json:"restarted_at"`
}

func toInstall(row *models.Install) *install {
	if row == nil {
		return nil
	}
	return &install{
		System: row.System, Outcome: row.Outcome, Reason: row.Reason, BootloaderAt: row.BootloaderAt,
		StartedAt: row.StartedAt, AnsweredAt: row.AnsweredAt, EndedAt: row.EndedAt, RestartedAt: row.RestartedAt,
	}
}
