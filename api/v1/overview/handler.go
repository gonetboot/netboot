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

// Package overview is what the first page shows, and what the menu says beside every page: how
// many there are of everything, and whether each part of this server runs.
package overview

import (
	"net"
	"strconv"
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/overview"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/states"
)

// Handler answers for it.
type Handler struct {
	overview *overview.Service
	networks *networks.Service
	boot     *networkboot.Service
	settings *settings.Service
	port     int // that this server listens on
}

// NewHandler makes one, for a server that listens at an address.
func NewHandler(all *overview.Service, nets *networks.Service, boot *networkboot.Service, set *settings.Service, addr string) *Handler {
	_, text, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(text)
	return &Handler{overview: all, networks: nets, boot: boot, settings: set, port: port}
}

type status struct {
	Me          me          `json:"me"`
	Counts      counts      `json:"counts"`
	HTTP        service     `json:"http"`
	HTTPS       service     `json:"https"` // of the pages
	TFTP        service     `json:"tftp"`
	DHCP        dhcp        `json:"dhcp"`
	Bootloaders bootloaders `json:"bootloaders"`
}

// me is who asks. By that a page finds out that somebody else has signed in in another tab of the
// browser, or that they may do more by now, or less.
type me struct {
	ID   uint64      `json:"id"`
	Role models.Role `json:"role"`
}

type counts struct {
	Machines    int64 `json:"machines"`
	Groups      int64 `json:"groups"`
	Networks    int64 `json:"networks"`
	BootEntries int64 `json:"boot_entries"`
	Media       int64 `json:"media"`
	Templates   int64 `json:"templates"`
}

// bootloaders is what machines are sent first of all.
type bootloaders struct {
	All     int `json:"all"`
	Missing int `json:"missing"`
}

// service is a part of this server that machines ask for something.
type service struct {
	Status listeners.Status `json:"status"`
	Ports  []int            `json:"ports"` // that it listens on
	Why    string           `json:"why"`   // it does not, where it is meant to
}

func newService(state listeners.State) service {
	one := service{Status: state.Status, Ports: []int{}, Why: state.Why}
	for _, addr := range state.Addrs {
		one.Ports = append(one.Ports, int(addr.Port()))
	}
	return one
}

type dhcp struct {
	service

	Mode settings.DHCPMode `json:"mode"`
	// Addresses is how many there are to give out, and InUse how many of them somebody has.
	Addresses int `json:"addresses"`
	InUse     int `json:"in_use"`
}

// some is the first of so many machines.
type some struct {
	Count    int              `json:"count"`
	Machines []states.Machine `json:"machines"`
}

func toSome(of overview.Some) some {
	return some{Count: of.Count, Machines: append([]states.Machine{}, of.Machines...)}
}

type group struct {
	ID        uint64     `json:"id"`
	Name      string     `json:"name"`
	BootEntry *bootEntry `json:"boot_entry"`
	Paused    bool       `json:"paused"` // none of its machines boots from here
	some
	Installed int `json:"installed"` // how many of them are
}

type bootEntry struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

type strangers struct {
	Count int        `json:"count"`
	Items []stranger `json:"items"` // the last to ask first
}

type stranger struct {
	MAC     models.MAC `json:"mac"`
	Address models.IP  `json:"address"`
	Times   int        `json:"times"`
	FirstAt time.Time  `json:"first_at"`
	LastAt  time.Time  `json:"last_at"`
}

type everything struct {
	Machines int `json:"machines"`

	Installing some    `json:"installing"`
	Needing    some    `json:"needing"` // somebody to look after them
	Groups     []group `json:"groups"`
	Alone      some    `json:"alone"` // in no group

	LastInstalled *states.Machine `json:"last_installed"`
	Strangers     strangers       `json:"strangers"`

	Begun   bool `json:"begun"`    // a machine has booted from here
	CanBoot bool `json:"can_boot"` // until then: there is something that one could
}
