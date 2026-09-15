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

//go:build conformance

package conformance

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// Of what Netboot has no answers for, somebody has the image, and answers its installer at the
// machine. The kernel in it has to find the rest of it for that, over the network.

// asking is an image, and what its installer writes when there is somebody to ask, or the system
// that it runs in.
type asking struct {
	image, arch, asks string
	bios              bool // on a PC with one, instead of UEFI
	online            bool // unless not all of it is meant to be in there
	memory            int  // in megabytes, where it takes more than others
}

// somethingElse are images that the server is not told anything of. What Netboot knows more of has
// to do as well, because it is looked for in the same places.
var somethingElse = map[string]asking{
	"alpine":            {image: "alpine-standard-", asks: "localhost login:"},
	"alpine-virt":       {image: "alpine-virt-", asks: "localhost login:"},
	"arch":              {image: "archlinux-", arch: "x86_64", asks: "archiso login:"},
	"debian":            {image: "debian-", asks: "Choose the language to be used"},
	"kali":              {image: "kali-linux-", asks: "Choose the language to be used"},
	"opensuse-15.6":     {image: "openSUSE-Leap-15.6-DVD-", asks: "License Agreement"},
	"opensuse-15.6-net": {image: "openSUSE-Leap-15.6-NET-", asks: "License Agreement", online: true},
	"opensuse-16.1":     {image: "agama-installer.", asks: "Connect to the Agama installer using these URLs:"},
	"rocky":             {image: "Rocky-", asks: "Please make a selection from the above"},
	"ubuntu":            {image: "ubuntu-", asks: "the installer is running on a serial console", memory: 10240},
}

func TestSomethingElse(t *testing.T) {
	for i, name := range slices.Sorted(maps.Keys(somethingElse)) {
		uefi, bios := somethingElse[name], somethingElse[name]
		bios.arch, bios.bios = "x86_64", true
		t.Run(name, func(t *testing.T) { uefi.run(t, name, i+200) })
		t.Run(name+"-bios", func(t *testing.T) { bios.run(t, name+"-bios", i+220) })
	}
}

func (a asking) run(t *testing.T, name string, number int) {
	if a.arch == "" {
		a.arch = eitherArch()
	}
	within := 10 * time.Minute
	if !virtual(a.arch) {
		within *= 6
	}
	image := imageOf(a.image, a.arch)
	if image == "" {
		t.Skipf("there is no %s*.iso for %s in the folder CONFORMANCE_IMAGES", a.image, a.arch)
	}
	t.Parallel()

	s, err := withImages()
	if err != nil {
		t.Fatal(err)
	}
	came, err := s.gets(map[string]any{"system": "other", "name": "Something " + name, "version": "1", "arch": a.arch, "icon": "other", "source": "server", "from": image})
	if err != nil {
		t.Fatal(err)
	}
	kind, err := computerOf(a.arch)
	if err != nil {
		t.Fatal(err)
	}
	at := func(number int) hardware {
		return hardware{
			computer: kind, bios: a.bios, memory: cmp.Or(a.memory, 4096), disks: []disk{{"scsi", 16}}, cutOff: !a.online,
			mac: fmt.Sprintf("52:54:00:4e:42:%02x", number), address: fmt.Sprintf("10.0.2.%d", number),
		}
	}
	add := func(h hardware) uint64 {
		var added machine
		s.ask(t, "POST", "/machines", map[string]any{
			"name": "else-" + strings.ReplaceAll(name, ".", "-"), "boot_entry_id": *came.BootEntryID, "cmdline": "console=" + h.console,
			"interfaces": []any{map[string]any{"name": "eth0", "mac": h.mac, "primary": true}},
		}, &added)
		return added.ID
	}
	double := at(aDouble)
	proof := proofOf(t, a.arch, fmt.Sprintf("%#v", a), sizeOfImage(t, image), s.sentTo(t, double, func() uint64 { return add(double) }))
	proof.skipIfPassed(t)

	h := at(number)
	add(h)
	m := newVM(t, s, h)
	m.on(t)
	for by := time.Now().Add(within); !strings.Contains(m.console(), a.asks); time.Sleep(time.Second) {
		if m.isOff() || m.gaveUp() || time.Now().After(by) {
			t.Fatalf("its installer never wrote %q. The end of its console:\n%s", a.asks, last(40, m.console()))
		}
	}
	t.Logf("it asks, %q", a.asks)
	proof.keep(t)
}
