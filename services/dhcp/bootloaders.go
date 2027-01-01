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

import "slices"

// Bootloader is a program that firmware is sent to run. All of them are iPXE, each built for
// other machines.
type Bootloader struct {
	// Firmware is what machines it is for.
	Firmware string
	// File is where it is in the directory that TFTP sends, and Next another one in there that it
	// loads by itself, if it does.
	File, Next string

	architectures []uint16 // As RFC 4578 numbers them.
}

// bootloaders are all there are, with the names that iPXE's own build gives them. These are
// the ones that use the network driver in the firmware, which works where iPXE has none.
//
// Firmware with Secure Boot on starts nothing but what Microsoft has signed. That is a small
// program, the shim, and it goes on to an iPXE that its makers have signed. A machine does not say
// over DHCP whether Secure Boot is on, and the shim does the same when it is not, so all of those
// get it that there is one for.
var bootloaders = []Bootloader{
	{"BIOS", "ipxe/undionly.kpxe", "", []uint16{0}},
	{"UEFI x86_64", "ipxe/snponly-shim.efi", "ipxe/snponly.efi", []uint16{7, 9}},
	{"UEFI arm64", "ipxe/snponly-arm64-shim.efi", "ipxe/snponly-arm64.efi", []uint16{11}},
	{"UEFI x86 32-bit", "ipxe/snponly-i386.efi", "", []uint16{6}},
	{"UEFI arm 32-bit", "ipxe/snponly-arm32.efi", "", []uint16{10, 8}},
}

// Bootloaders is every one that a machine can be sent, the most common first. A machine whose
// own is not there does not boot.
func Bootloaders() []Bootloader { return slices.Clone(bootloaders) }

// bootFile is what a machine is told to load: the bootloader for its firmware, or the script
// if it runs an iPXE already that can fetch one. To send iPXE to that would have it start itself
// for ever.
//
// A machine that does not say what it is, or says something new, is sent the first one, and
// sure is false. If that does not run, the machine says so on its screen. If it were sent
// nothing, it would say nothing.
func bootFile(p *packet, script string) (file string, sure bool) {
	if p.runsScript() {
		return script, true
	}
	if number, said := p.architecture(); said {
		for _, b := range bootloaders {
			if slices.Contains(b.architectures, number) {
				return b.File, true
			}
		}
	}
	return bootloaders[0].File, false
}
