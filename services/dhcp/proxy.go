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

import "log/slog"

// asProxy tells a machine what to boot, and nothing else. Everything but that is between the
// machine and the server that gives it its address, and an answer from here would be that of a
// second one.
func (s *Server) asProxy(log *slog.Logger, p *packet) *reply {
	if !p.wantsToBoot() {
		return nil
	}
	r := &reply{to: p, server: s.o.ServerIP}
	switch p.kind {
	case discover:
		r.kind = offer
	case request:
		// Everybody hears it when a machine takes the address that another server offered.
		if named := p.address(optServer); named.IsValid() && named != s.o.ServerIP {
			return nil
		}
		r.kind = ack
	default:
		return nil
	}
	// This is how a machine tells the answer of a proxy from one with an address in it.
	r.options = appendOption(nil, optVendorClass, []byte("PXEClient"))
	s.boot(log, r)
	return r
}
