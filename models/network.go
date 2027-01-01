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
	"net/netip"
	"time"
)

// Network is a part of the network that machines are on, and what those on it are told.
//
// Nothing points at one. A machine is on the network that its address is of, so there is no
// second thing to keep in step with the address, and no two networks may share one.
type Network struct {
	ID      uint64 `gorm:"column:id;primaryKey"`
	Name    string `gorm:"column:name;size:255;not null;uniqueIndex:uidx_networks_name"`
	Comment string `gorm:"column:comment;type:text;not null"`
	Subnet  Subnet `gorm:"column:subnet;size:18;not null;uniqueIndex:uidx_networks_subnet"`

	// What a machine is told that sets none of these for itself. An MTU of 0 is not told.
	Gateway     IP       `gorm:"column:gateway;size:15"`
	NameServers []string `gorm:"column:name_servers;type:text;serializer:json;not null"`
	Domain      string   `gorm:"column:domain;size:255;not null"`
	MTU         int      `gorm:"column:mtu;not null"`

	// RangeFrom and RangeTo are the addresses that Netboot gives out here, both of them
	// included. Without them it gives out none but those that machines have of their own.
	RangeFrom IP `gorm:"column:range_from;size:15"`
	RangeTo   IP `gorm:"column:range_to;size:15"`

	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table.
func (Network) TableName() string { return "networks" }

// GivesOut reports whether Netboot gives out addresses here to machines without one.
func (n Network) GivesOut() bool { return n.RangeFrom.IsValid() && n.RangeTo.IsValid() }

// InRange reports whether an address is one of those that are given out.
func (n Network) InRange(addr netip.Addr) bool {
	return n.GivesOut() && !addr.Less(n.RangeFrom.Addr) && !n.RangeTo.Less(addr)
}

// LeaseState is how things stand with an address that was given out.
type LeaseState string

// The states.
const (
	LeaseOffered LeaseState = "offered" // held for a moment, while whoever asked decides
	LeaseTaken   LeaseState = "taken"
	// LeaseAside is an address that something else on the network answered to. Nobody is given
	// it for a while, unless no other is left.
	LeaseAside LeaseState = "aside"
)

// Lease is an address that Netboot has given out, until when.
//
// It stays when its time is over, so that a machine that comes back has the address it had.
// The two unique indexes are what keeps two machines off one address: they hold whichever
// server on the database gives it out.
type Lease struct {
	ID        uint64  `gorm:"column:id;primaryKey"`
	NetworkID uint64  `gorm:"column:network_id;not null;uniqueIndex:uidx_leases_network_id_mac,priority:1"`
	Network   Network `gorm:"foreignKey:NetworkID;constraint:OnDelete:CASCADE"`

	Address IP `gorm:"column:address;size:15;not null;uniqueIndex:uidx_leases_address"`
	// MAC is of nobody while the address is set aside.
	MAC MAC `gorm:"column:mac;size:17;uniqueIndex:uidx_leases_network_id_mac,priority:2"`
	// Hostname is what the machine calls itself.
	Hostname string `gorm:"column:hostname;size:255;not null"`

	State     LeaseState `gorm:"column:state;size:16;not null"`
	ExpiresAt time.Time  `gorm:"column:expires_at;not null"`
	CreatedAt time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt time.Time  `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table.
func (Lease) TableName() string { return "leases" }

// Active reports whether the address is still spoken for.
func (l Lease) Active(now time.Time) bool { return l.ExpiresAt.After(now) }
