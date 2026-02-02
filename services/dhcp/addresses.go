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

package dhcp

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"
)

// Addresses gives out addresses, to many machines at once. With neither a grant nor an error
// it has nothing for a machine, which is not answered then: another server on the same
// network may have something.
type Addresses interface {
	// Offer finds an address for a machine, and keeps it for a while in case it is taken.
	Offer(ctx context.Context, r Request) (*Grant, error)

	// Confirm lets a machine have the address it wants, for the first time or for longer. A
	// machine that has to look for another is refused with ErrRefused.
	Confirm(ctx context.Context, r Request) (*Grant, error)

	// Describe is for a machine that has an address and wants to know the rest.
	Describe(ctx context.Context, r Request) (*Grant, error)

	// Forget lets go of what a machine was offered, because it took another server's offer.
	Forget(ctx context.Context, mac net.HardwareAddr) error

	// Release takes back an address that a machine needs no more.
	Release(ctx context.Context, mac net.HardwareAddr, address netip.Addr) error

	// Decline is told that an address is no good, because the machine that got it found
	// somebody else using it.
	Decline(ctx context.Context, mac net.HardwareAddr, address netip.Addr) error
}

// ErrRefused is that a machine cannot have the address it wants, and is to start again.
var ErrRefused = errors.New("the machine cannot have that address")

// Request is what a machine says about itself.
type Request struct {
	MAC net.HardwareAddr

	// On is where it is, as addresses in its network: its relay's, its own, or those of this
	// server where the machine was heard.
	On []netip.Addr

	// Wants is the address it asks for or says it has, if any.
	Wants netip.Addr

	// Named is whether it asks this very server, whose offer it is taking.
	Named bool

	// Hostname is what it calls itself: something without spaces, and not to be trusted.
	Hostname string
}

// Grant is what a machine is told about its network. What is not set is left out.
type Grant struct {
	// Address is what it can have. It is not set for a machine that has one already.
	Address netip.Addr

	// Subnet is the network it is on. Mask is as much of it as the machine is told of, when that
	// is not all of it.
	Subnet netip.Prefix
	Mask   netip.Prefix

	Router      netip.Addr
	NameServers []netip.Addr
	TimeServers []netip.Addr
	Hostname    string
	Domain      string
	MTU         int

	// Lease is how long it can have the address.
	Lease time.Duration
}
