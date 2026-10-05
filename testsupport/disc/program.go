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

// OldKernel is a kernel for PCs that has been signed, but that no shim starts, because its header
// does not know of the section that it has for relocations.
var OldKernel = program(section{".reloc", 0x3DC0, 0x20}, "Debian Secure Boot CA")

// Program is as much of a program for UEFI as says who has signed it: its headers, and after them
// the names that a real one has in its signatures.
func Program(signers ...string) string {
	return program(section{".text", 0x5000, 0x7D1000}, signers...)
}

// section is one of what a program has in memory.
type section struct {
	name     string
	at, size uint32
}

func program(has section, signers ...string) string {
	const (
		first  = 64
		second = first + 24
		tables = second + 112
		after  = tables + 6*8
	)
	b := make([]byte, after+40)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[60:], first)
	copy(b[first:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[first+6:], 1) // section
	binary.LittleEndian.PutUint16(b[first+20:], after-second)
	binary.LittleEndian.PutUint16(b[second:], 0x20B) // of 64 bits
	copy(b[after:], has.name)
	binary.LittleEndian.PutUint32(b[after+8:], has.size)
	binary.LittleEndian.PutUint32(b[after+12:], has.at)

	signatures := strings.Join(signers, "\x00")
	binary.LittleEndian.PutUint32(b[tables+4*8:], uint32(len(b)))            //nolint:gosec // it is short
	binary.LittleEndian.PutUint32(b[tables+4*8+4:], uint32(len(signatures))) //nolint:gosec // it is short
	return string(b) + signatures
}
