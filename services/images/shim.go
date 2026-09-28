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

package images

import (
	"bytes"
	"encoding/binary"
	"io"

	"github.com/gonetboot/netboot/models"
)

// shims is what a machine with UEFI starts an image from, whose names are fixed. There is an iPXE
// that starts with Secure Boot on for these two architectures and no other.
var shims = map[models.Arch]string{
	models.ArchX8664:   "EFI/BOOT/BOOTX64.EFI",
	models.ArchAArch64: "EFI/BOOT/BOOTAA64.EFI",
}

// shimIn is the program in an image of Linux that vouches for its kernel where Secure Boot is on.
//
// Something is called so in every image that starts with UEFI, and in some that is the loader
// itself. What Microsoft has signed for whoever makes a Linux is always their shim: they sign
// everything after that themselves. With a kernel that they have not signed it is worse than none,
// because it stops at a message until somebody presses a key.
func shimIn(tree Tree, arch models.Arch, kernel string) string {
	name, known := shims[arch]
	if !known || !is(tree, name, SignedByMicrosoft) || is(tree, kernel, Unsigned) {
		return ""
	}
	return name
}

// is asks something about a program in an image. One that cannot be read is nothing.
func is(tree Tree, name string, what func(io.ReaderAt) bool) bool {
	program, err := tree.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = program.Close() }()
	return what(program)
}

// signers is the two certificates that Microsoft signs with whatever is not Windows.
var signers = [][]byte{[]byte("Microsoft Corporation UEFI CA 2011"), []byte("Microsoft UEFI CA 2023")}

// SignedByMicrosoft reports whether a program says so. Whether that is true is for the firmware to
// find out, which also knows what Microsoft has taken back.
func SignedByMicrosoft(program io.ReaderAt) bool {
	signatures, _ := signaturesOf(program)
	return bytes.Contains(signatures, signers[0]) || bytes.Contains(signatures, signers[1])
}

// Unsigned reports whether it is a program that nobody has signed. Some kernels for Arm come
// packed, and what is true of what is in there nobody can say from outside.
func Unsigned(program io.ReaderAt) bool {
	signatures, isProgram := signaturesOf(program)
	return isProgram && len(signatures) == 0
}

// signaturesOf is what a program for UEFI has in it from those who have signed it.
func signaturesOf(program io.ReaderAt) (signatures []byte, isProgram bool) {
	var dos [64]byte
	if _, err := program.ReadAt(dos[:], 0); err != nil || !bytes.HasPrefix(dos[:], []byte("MZ")) {
		return nil, false
	}
	// Two headers follow each other there. In the second, as it is in programs of 64 bits, there
	// is a list of tables, of which the fifth has the signatures. It says where in the file that
	// is, and how long.
	const second, tables = 24, 112
	var header [second + tables + 5*8]byte
	if _, err := program.ReadAt(header[:], int64(binary.LittleEndian.Uint32(dos[60:]))); err != nil || !bytes.HasPrefix(header[:], []byte("PE\x00\x00")) {
		return nil, false
	}
	if binary.LittleEndian.Uint16(header[second:]) != 0x20B {
		return nil, false
	}
	table := header[second+tables+4*8:]
	from, size := binary.LittleEndian.Uint32(table), binary.LittleEndian.Uint32(table[4:])

	const most = 256 << 10 // bytes. A signature is about ten thousand of them, and there are three at most
	signatures = make([]byte, min(size, most))
	read, _ := program.ReadAt(signatures, int64(from))
	return signatures[:read], true
}
