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

// computerAddresses is the addresses of the computer that this runs on, which can change while
// it does.
func computerAddresses(log *slog.Logger) []netip.Addr {
	cards, err := net.InterfaceAddrs()
	if err != nil {
		log.Warn("could not see which addresses this computer has, so they may be offered to machines", "error", err)
	}
	var addrs []netip.Addr
	for _, card := range cards {
		if prefix, err := netip.ParsePrefix(card.String()); err == nil {
			addrs = append(addrs, prefix.Addr())
		}
	}
	return addrs
}

// ownAddresses is where this server is, which nobody else can be: the addresses of the computer,
// and those that machines are told, which a server in a container does not have itself.
func ownAddresses(set *settings.Service, log *slog.Logger) []netip.Addr {
	own, now := computerAddresses(log), set.Now()
	if now.ServerIP.IsValid() {
		own = append(own, now.ServerIP)
	}
	if at, err := url.Parse(now.PublicURL); err == nil {
		if addr, err := netip.ParseAddr(at.Hostname()); err == nil {
			own = append(own, addr)
		}
	}
	return own
}
