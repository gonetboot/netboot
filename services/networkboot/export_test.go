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

package networkboot

import (
	"context"
	"net/netip"
	"time"
)

// WayOut is what a service finds its own address by.
var WayOut = wayOut

// Secured is where a browser is sent from some host when HTTPS is at a port.
var Secured = secured

// Leaves has the default route of a service leave from wherever a test says.
func (s *Service) Leaves(from func() netip.Addr) {
	s.wayOut = func(context.Context) netip.Addr { return from() }
}

// Hurry has a service look all the time whether its own address is another one.
func (s *Service) Hurry() { s.pace = time.Millisecond }
