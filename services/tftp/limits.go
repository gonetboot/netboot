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

package tftp

import (
	"net/netip"
	"sync"
)

const (
	atOnce          = 512
	atOncePerClient = 32
)

// limits counts what is under way. To ask costs a client one packet. To answer costs this
// server a socket, an open file and a goroutine, for as long as it takes to give up on
// somebody who never says another word.
type limits struct {
	mu      sync.Mutex
	all     int
	clients map[netip.Addr]int
}

// take counts one in, if there is room for it.
func (l *limits) take(client netip.Addr) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.all >= atOnce || l.clients[client] >= atOncePerClient {
		return false
	}
	l.all++
	l.clients[client]++
	return true
}

// giveBack counts it out again.
func (l *limits) giveBack(client netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all--
	if l.clients[client]--; l.clients[client] == 0 {
		delete(l.clients, client)
	}
}
