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

package media

import (
	"os"
	"path/filepath"

	"github.com/gonetboot/netboot/services/dhcp"
)

// Bootloader is a program that machines load before they load a system.
type Bootloader struct {
	File string // in the folder that machines fetch from
	For  string // which machines load it
	Here bool

	// Windows is set for what is only loaded before Windows. All others are what a machine is
	// sent first of all, and without its own it boots nothing.
	Windows bool
}

// Bootloaders is all that there should be, the most common first.
func (s *Store) Bootloaders() []Bootloader {
	var all []Bootloader
	for _, b := range dhcp.Bootloaders() {
		all = append(all, Bootloader{File: b.File, For: b.Firmware})
		if b.Next != "" {
			all = append(all, Bootloader{File: b.Next, For: b.Firmware})
		}
	}
	all = append(all,
		Bootloader{File: "ipxe/wimboot", For: "Windows on x86_64", Windows: true},
		Bootloader{File: "ipxe/wimboot.arm64", For: "Windows on arm64", Windows: true},
	)
	for i := range all {
		info, err := os.Stat(filepath.Join(s.Media, all[i].File))
		all[i].Here = err == nil && info.Size() > 0
	}
	return all
}
