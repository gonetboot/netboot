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

package disc

import (
	"encoding/binary"
	"strings"
)

// Shim is what the makers of most systems have Microsoft sign, so that firmware starts it.
var Shim = Program("Microsoft Windows UEFI Driver Publisher", "Microsoft Corporation UEFI CA 2011")

// Program is as much of a program for UEFI as says who has signed it: its headers, and after them
// the names that a real one has in its signatures.
func Program(signers ...string) string {
	const (
		first  = 64
		second = first + 24
		table  = second + 112 + 4*8 // the fifth
	)
	program := make([]byte, table+8)
	copy(program, "MZ")
	binary.LittleEndian.PutUint32(program[60:], first)
	copy(program[first:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(program[second:], 0x20B) // of 64 bits

	signatures := strings.Join(signers, "\x00")
	binary.LittleEndian.PutUint32(program[table:], uint32(len(program)))      //nolint:gosec // it is short
	binary.LittleEndian.PutUint32(program[table+4:], uint32(len(signatures))) //nolint:gosec // it is short
	return string(program) + signatures
}
