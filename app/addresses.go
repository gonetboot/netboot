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

package app

import (
	"log/slog"
	"net"
	"net/netip"
	"net/url"

	"github.com/gonetboot/netboot/services/settings"
)

// ownAddresses is where this server is: the addresses of the computer it runs on, and the one
// that machines are told, which a server in a container does not have itself. Both can change
// while it runs.
func ownAddresses(set *settings.Service, log *slog.Logger) func() []netip.Addr {
	return func() []netip.Addr {
		var own []netip.Addr
		add := func(addr netip.Addr, err error) {
			if err == nil {
				own = append(own, addr)
			}
		}
		if at, err := url.Parse(set.Now().PublicURL); err == nil {
			add(netip.ParseAddr(at.Hostname()))
		}
		cards, err := net.InterfaceAddrs()
		if err != nil {
			log.Warn("could not see which addresses this computer has, so they may be offered to machines", "error", err)
		}
		for _, card := range cards {
			prefix, err := netip.ParsePrefix(card.String())
			add(prefix.Addr(), err)
		}
		return own
	}
}
