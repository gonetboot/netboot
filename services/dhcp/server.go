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
	"log/slog"
	"net/netip"
	"slices"
)

const (
	ethernet  = 1
	macLength = 6
)

// asServer gives a machine an address, if there is one for it. A machine that boots is told
// what to boot with it, in an ordinary answer: one that says it is from PXE would have the
// firmware ask once more, on another port.
func (s *Server) asServer(ctx context.Context, log *slog.Logger, p *packet, at arrival) *reply {
	// A machine is known by its MAC, and other hardware has none.
	if p.htype != ethernet || len(p.mac) != macLength {
		return nil
	}
	addresses := s.o.Addresses
	r := s.request(p, at)
	var grant *Grant
	var err error
	answer := ack
	switch p.kind {
	case discover:
		answer = offer
		grant, err = addresses.Offer(ctx, r)
	case request:
		if p.address(optServer).IsValid() && !r.Named {
			note(log, "could not forget an offer", addresses.Forget(ctx, p.mac))
			return nil
		}
		grant, err = addresses.Confirm(ctx, r)
		if errors.Is(err, ErrRefused) {
			return &reply{to: p, kind: nak, server: s.refusing(p)}
		}
	case inform:
		grant, err = addresses.Describe(ctx, r)
	case release:
		if p.has.IsValid() {
			note(log, "could not take back an address", addresses.Release(ctx, p.mac, p.has))
		}
		return nil
	case decline:
		if address := p.address(optRequestedAddress); address.IsValid() {
			note(log, "could not set an address aside", addresses.Decline(ctx, p.mac, address))
		}
		return nil
	default:
		return nil
	}

	switch {
	case err != nil:
		note(log, "could not answer", err)
		return nil
	case grant == nil:
		s.nothing(ctx, log, p)
		return nil
	}
	given := &reply{to: p, kind: answer, server: s.reachable(p, grant.Subnet, at), address: grant.Address, options: grant.options()}
	if p.wantsToBoot() && p.kind != inform {
		s.boot(log, given)
	}
	return given
}

func note(log *slog.Logger, what string, err error) {
	if err != nil {
		log.Warn(what, "error", err)
	}
}

// request is what a machine says about itself, and where it is.
func (s *Server) request(p *packet, at arrival) Request {
	r := Request{MAC: p.mac, Wants: p.has, Hostname: p.hostname()}
	if wants := p.address(optRequestedAddress); wants.IsValid() {
		r.Wants = wants
	}
	if named := p.address(optServer); p.kind == request && named.IsValid() {
		r.Named = named == s.o.ServerIP || slices.Contains(addressesOn(0), named)
	}
	switch {
	case p.relay.IsValid():
		r.On = []netip.Addr{p.relay}
	case p.has.IsValid():
		// It may ask from far away, past routers that this server knows nothing of.
		r.On = []netip.Addr{p.has}
	default:
		r.On = addressesOn(at.on)
	}
	return r
}

// reachable is the address that a machine is to reach this server at: the one that this
// computer has on the same network, if it is on it.
func (s *Server) reachable(p *packet, network netip.Prefix, at arrival) netip.Addr {
	if !p.relay.IsValid() && !network.Contains(s.o.ServerIP) {
		for _, addr := range addressesOn(at.on) {
			if network.Contains(addr) {
				return addr
			}
		}
	}
	return s.o.ServerIP
}

// refusing is the address that a machine is refused from, which is the one it asked.
func (s *Server) refusing(p *packet) netip.Addr {
	if named := p.address(optServer); named.IsValid() {
		return named
	}
	return s.o.ServerIP
}

// nothing is for a machine that there is no address for. Anything can ask on a network that
// others give out addresses on, but one that wants to boot is waiting for this server.
func (s *Server) nothing(ctx context.Context, log *slog.Logger, p *packet) {
	if !p.wantsToBoot() {
		log.Debug("there is no address for a machine")
		return
	}
	log.Info("a machine wants to boot, and there is no address for it")
	if s.o.NoAddress != nil && p.isFirst() {
		s.o.NoAddress(ctx, p.mac)
	}
}
