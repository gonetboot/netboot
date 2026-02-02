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
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

func TestSoManyAtOnceAndNoMore(t *testing.T) {
	t.Parallel()
	l := limits{clients: map[netip.Addr]int{}}
	client := netip.MustParseAddr("10.20.0.21")
	for range atOncePerClient {
		check.True(t, "there is room for it", l.take(client))
	}
	check.True(t, "one client has enough", !l.take(client))
	for range atOnce - atOncePerClient {
		client = client.Next()
		check.True(t, "there is room for another", l.take(client))
	}
	check.True(t, "all have enough", !l.take(client.Next()))

	l.giveBack(client)
	check.Equal(t, "how many are remembered", len(l.clients), atOnce-atOncePerClient)
	check.True(t, "there is room again", l.take(client.Next()))
}
