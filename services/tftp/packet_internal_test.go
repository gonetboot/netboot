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
	"strings"
	"testing"
	"time"
)

// What a client sends can be anything at all. What is read from it has to be all that is in
// it, and what is agreed on because of it has to stay within bounds.
func FuzzReadRequest(f *testing.F) {
	for _, packet := range []string{
		"",
		"\x00\x01",
		"\x00\x01\x00\x00",
		"\x00\x01a.efi\x00octet\x00",
		"\x00\x01a.efi\x00octet",
		"\x00\x01a.efi\x00octet\x00blksize\x001468\x00tsize\x000\x00",
		"\x00\x01a.efi\x00OCTET\x00BLKSIZE\x0099999999999999999999\x00timeout\x00-1\x00",
		"\x00\x01a.efi\x00octet\x00blksize\x00",
		"\x00\x01\x00\x00\x00\x00\x00\x00",
		"\x00\x02a.efi\x00netascii\x00",
	} {
		f.Add([]byte(packet))
	}
	f.Fuzz(func(t *testing.T, packet []byte) {
		r, err := readRequest(packet)
		if err != nil {
			return
		}
		var again strings.Builder
		again.Write(packet[:2])
		again.WriteString(r.name + "\x00" + r.mode + "\x00")
		for _, o := range r.options {
			again.WriteString(o.name + "\x00" + o.value + "\x00")
		}
		if again.String() != string(packet) {
			t.Errorf("%q was read as %+v", packet, r)
		}
		block, wait, confirmed := agree(r, 1)
		if block < usualBlock || block > fullBlock || wait < time.Second || wait > longestWait || len(confirmed) > 3 {
			t.Errorf("%q led to blocks of %d, a wait of %v and %v", packet, block, wait, confirmed)
		}
	})
}
