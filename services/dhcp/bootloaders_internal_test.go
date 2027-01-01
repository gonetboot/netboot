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

import (
	"maps"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

func TestTheBootloaderGoesByTheArchitecture(t *testing.T) {
	t.Parallel()
	const script = "http://10.20.0.5:8080/boot.ipxe"
	firmware := func(more map[byte]string) map[byte]string {
		options := map[byte]string{optVendorClass: "PXEClient"}
		maps.Copy(options, more)
		return options
	}
	for name, c := range map[string]struct {
		options map[byte]string
		file    string
		sure    bool
	}{
		"BIOS":                        {firmware(map[byte]string{optArchitecture: "\x00\x00"}), "ipxe/undionly.kpxe", true},
		"UEFI, 32 bits":               {firmware(map[byte]string{optArchitecture: "\x00\x06"}), "ipxe/snponly-i386.efi", true},
		"UEFI":                        {firmware(map[byte]string{optArchitecture: "\x00\x07"}), "ipxe/snponly-shim.efi", true},
		"UEFI, by its other number":   {firmware(map[byte]string{optArchitecture: "\x00\x09"}), "ipxe/snponly-shim.efi", true},
		"XScale":                      {firmware(map[byte]string{optArchitecture: "\x00\x08"}), "ipxe/snponly-arm32.efi", true},
		"Arm, 32 bits":                {firmware(map[byte]string{optArchitecture: "\x00\x0a"}), "ipxe/snponly-arm32.efi", true},
		"Arm":                         {firmware(map[byte]string{optArchitecture: "\x00\x0b"}), "ipxe/snponly-arm64-shim.efi", true},
		"the first of several":        {firmware(map[byte]string{optArchitecture: "\x00\x0b\x00\x07"}), "ipxe/snponly-arm64-shim.efi", true},
		"only said in its class":      {map[byte]string{optVendorClass: "PXEClient:Arch:00007:UNDI:003016"}, "ipxe/snponly-shim.efi", true},
		"said there and nothing else": {map[byte]string{optVendorClass: "PXEClient:Arch:00011"}, "ipxe/snponly-arm64-shim.efi", true},
		"said twice":                  {map[byte]string{optVendorClass: "PXEClient:Arch:00000:UNDI:003001", optArchitecture: "\x00\x07"}, "ipxe/snponly-shim.efi", true},
		"cut short":                   {map[byte]string{optVendorClass: "PXEClient:Arch:00007", optArchitecture: "\x07"}, "ipxe/snponly-shim.efi", true},

		"a new one":             {firmware(map[byte]string{optArchitecture: "\x00\xff"}), "ipxe/undionly.kpxe", false},
		"none":                  {firmware(nil), "ipxe/undionly.kpxe", false},
		"nonsense in its class": {map[byte]string{optVendorClass: "PXEClient:Arch:many:UNDI"}, "ipxe/undionly.kpxe", false},
		"too much in its class": {map[byte]string{optVendorClass: "PXEClient:Arch:65536:UNDI"}, "ipxe/undionly.kpxe", false},

		"iPXE":                          {firmware(map[byte]string{optArchitecture: "\x00\x07", optUserClass: "iPXE"}), script, true},
		"iPXE, with a length before it": {firmware(map[byte]string{optUserClass: "\x04iPXE"}), script, true},
		"iPXE, among others":            {firmware(map[byte]string{optUserClass: "\x04home\x04IPXE"}), script, true},
		"iPXE, by its own options":      {firmware(map[byte]string{optArchitecture: "\x00\x00", optIPXE: "\x10\x01\x02\x13\x01\x01"}), script, true},
		"iPXE, whose own are not whole": {firmware(map[byte]string{optArchitecture: "\x00\x00", optIPXE: "\x10\x01\x02\x13"}), script, true},
		"iPXE that has only HTTPS":      {firmware(map[byte]string{optArchitecture: "\x00\x00", optUserClass: "iPXE", optIPXE: "\x10\x01\x02\x14\x01\x01"}), script, true},
		"iPXE that has neither":         {firmware(map[byte]string{optArchitecture: "\x00\x00", optUserClass: "iPXE", optIPXE: "\x10\x01\x02\x15\x01\x01"}), "ipxe/undionly.kpxe", true},
		"what only looks like it":       {firmware(map[byte]string{optArchitecture: "\x00\x07", optUserClass: "gPXE"}), "ipxe/snponly-shim.efi", true},
	} {
		p := &packet{options: map[byte][]byte{}}
		for code, value := range c.options {
			p.options[code] = []byte(value)
		}
		file, sure := bootFile(p, script)
		check.Equal(t, name, file, c.file)
		check.Equal(t, name+": whether that is sure", sure, c.sure)
	}
}

func TestEveryBootloaderIsListedOnce(t *testing.T) {
	t.Parallel()
	files := map[string]bool{}
	for _, b := range Bootloaders() {
		check.True(t, b.File+" has words to it", b.Firmware != "")
		files[b.File] = true
		if b.Next != "" {
			// That is how iPXE's shim finds it, and nobody can tell it another name.
			check.Equal(t, "what "+b.File+" loads", b.Next, strings.Replace(b.File, "-shim.efi", ".efi", 1))
			files[b.Next] = true
		}
	}
	check.Equal(t, "how many files there are", len(files), 7)
	check.Equal(t, "the most common", Bootloaders()[0].Firmware, "BIOS")
	Bootloaders()[0].File = "changed"
	check.Equal(t, "what is sent, whatever is done to the list", Bootloaders()[0].File, "ipxe/undionly.kpxe")
}
