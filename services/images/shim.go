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
	"slices"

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
// everything after that themselves. With a kernel that it does not start it is worse than none,
// because it stops at a message until somebody presses a key.
func shimIn(tree Tree, arch models.Arch, kernel string) string {
	name, known := shims[arch]
	if !known || !is(tree, name, SignedByMicrosoft) || is(tree, kernel, Refused) {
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
func SignedByMicrosoft(file io.ReaderAt) bool {
	p, isProgram := programIn(file)
	return isProgram && (bytes.Contains(p.signatures, signers[0]) || bytes.Contains(p.signatures, signers[1]))
}

// Refused reports whether a kernel is one that no shim starts. Nobody has signed it, or it has a
// section for relocations of which its header does not know. The older ones for PCs are like that,
// signed or not. Their makers never see it, because they start them with GRUB, which does not look.
//
// Some kernels for Arm come packed, and what is true of what is in there nobody can say from
// outside.
func Refused(kernel io.ReaderAt) bool {
	p, isProgram := programIn(kernel)
	return isProgram && (len(p.signatures) == 0 || !p.relocates())
}

// program is what a program for UEFI, of 64 bits, says of itself.
type program struct {
	signatures  []byte // from those who have signed it
	relocations table
	sections    []byte // the header of each, one after another
}

// table is where something begins, and how long it is.
type table struct{ at, size uint32 }

func tableIn(b []byte) table {
	return table{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:])}
}

func programIn(file io.ReaderAt) (p program, isProgram bool) {
	var dos [64]byte
	if _, err := file.ReadAt(dos[:], 0); err != nil || !bytes.HasPrefix(dos[:], []byte("MZ")) {
		return program{}, false
	}
	// Two headers follow each other there. In the second there is a list of tables, of which the
	// fifth has the signatures, and the sixth the relocations. The sections come after that.
	const second, tables = 24, 112
	at := int64(binary.LittleEndian.Uint32(dos[60:]))
	var header [second + tables + 6*8]byte
	if _, err := file.ReadAt(header[:], at); err != nil || !bytes.HasPrefix(header[:], []byte("PE\x00\x00")) {
		return program{}, false
	}
	if binary.LittleEndian.Uint16(header[second:]) != 0x20B {
		return program{}, false
	}
	signatures := tableIn(header[second+tables+4*8:])
	sections, long := binary.LittleEndian.Uint16(header[6:]), binary.LittleEndian.Uint16(header[20:])

	const (
		most = 256 << 10 // bytes. A signature is about ten thousand of them, and there are three at most
		many = 96        // sections, and no program may have more
	)
	return program{
		signatures:  bytesAt(file, int64(signatures.at), min(signatures.size, most)),
		relocations: tableIn(header[second+tables+5*8:]),
		sections:    bytesAt(file, at+second+int64(long), uint32(min(sections, many))*sectionBytes),
	}, true
}

// sectionBytes is how long the header of a section is.
const sectionBytes = 40

// bytesAt is a part of a file, or as much of it as there is.
func bytesAt(file io.ReaderAt, at int64, size uint32) []byte {
	b := make([]byte, size)
	read, _ := file.ReadAt(b, at)
	return b[:read]
}

// relocates reports whether a section for relocations, if there is one, is what the header says of
// them. A shim starts no program of which that is not true.
func (p program) relocates() bool {
	for section := range slices.Chunk(p.sections, sectionBytes) {
		if len(section) < sectionBytes || !bytes.HasPrefix(section, []byte(".reloc\x00\x00")) {
			continue
		}
		size, at := binary.LittleEndian.Uint32(section[8:]), binary.LittleEndian.Uint32(section[12:])
		if at != p.relocations.at || size < p.relocations.size {
			return false
		}
	}
	return true
}
