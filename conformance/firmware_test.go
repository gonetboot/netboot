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
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// boot is a machine that starts on a network, and what is there.
type boot struct {
	net string // the first three numbers of that network
	mac string
	// firmware is uefi with Secure Boot on, unless something else is here: open, which is that with
	// Secure Boot off, uefi32 or bios, which know nothing of iPXE either, or ipxe, which is a BIOS
	// with a network card that has iPXE on it.
	firmware string
	mode     string // what Netboot does about DHCP
	other    bool   // there is a DHCP server already, which knows nothing of booting
	router   bool   // the machine is behind one that passes DHCP on
	until    string // what is to appear on its console, or in the log of the server
}

// What the networks and the machines on them are. The server knows all but the last.
const (
	lan    = "10.99.0" // gives out nothing: a machine has its own address there or none
	far    = "10.98.0" // is behind a router
	guests = "10.97.0" // gives out addresses to whoever asks
	cutOff = "10.96.0" // leads nowhere and has no name server

	toInstall = "52:54:00:aa:00:01" // on lan at .50, and waits to install Debian
	farAway   = "52:54:00:aa:00:02" // the same on far
	aloneAt   = "52:54:00:aa:00:03" // and on cutOff
	isDone    = "52:54:00:aa:00:04" // boots from its own disk
	stranger  = "52:54:00:aa:00:05"
	isOld     = "52:54:00:aa:00:06" // on lan at .52, and waits to install Debian for 32 bits
	hasDisc   = "52:54:00:aa:00:07" // boots from the image of a disc
	unsigned  = "52:54:00:aa:00:08" // waits to install a Debian that nobody has signed
	changed   = "52:54:00:aa:00:09" // boots from the image of a disc that somebody has changed
)

const (
	// answersRead is the line of the log when an installer has fetched its answer file. The kernel,
	// the network and the installer have to work for it to get there.
	answersRead = `path=/autoinstall/`
	// ownDisk and theDisc are what the program there says when it is started, see starts.sh.
	ownDisk = "This is its own disk."
	theDisc = "This is the disc."
)

// boots are what is tried, and what has to have happened then.
var boots = map[string]struct {
	boot
	then func(t *testing.T, seen *seen)
}{
	"beside another DHCP server": {
		boot{net: lan, mac: toInstall, mode: "proxy", other: true, until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs here")
		},
	},
	"beside another DHCP server, with a BIOS": {
		boot{net: lan, mac: toInstall, mode: "proxy", other: true, firmware: "bios", until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs here")
		},
	},
	"beside another DHCP server, with iPXE on its card": {
		boot{net: lan, mac: toInstall, mode: "proxy", other: true, firmware: "ipxe", until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs here")
		},
	},
	"with addresses from here": {
		boot{net: lan, mac: toInstall, mode: "server", until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs here")
			seen.has(t, "10.99.0.50", toInstall)
			// A machine that is told of its bootloader in the usual way does not ask once more.
			if packets := seen.read(t, "packets.txt"); strings.Contains(packets, ".4011") {
				t.Errorf("something was asked on port 4011:\n%s", last(40, packets))
			}
		},
	},
	// It loads the same files. That they are signed is in nobody's way.
	"with addresses from here, without Secure Boot": {
		boot{net: lan, mac: toInstall, mode: "server", firmware: "open", until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs here")
			seen.has(t, "10.99.0.50", toInstall)
		},
	},
	"with addresses from here, with a BIOS": {
		boot{net: lan, mac: toInstall, mode: "server", firmware: "bios", until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs here")
			seen.has(t, "10.99.0.50", toInstall)
		},
	},
	"with addresses from here, with a UEFI of 32 bits": {
		boot{net: lan, mac: isOld, mode: "server", firmware: "uefi32", until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Is old")
			seen.has(t, "10.99.0.52", isOld)
		},
	},
	// An installer that finds neither a name server nor a way out asks what to do about that,
	// unless it has been told.
	"with addresses from here, on a network that leads nowhere": {
		boot{net: cutOff, mac: aloneAt, mode: "server", until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs alone")
			seen.has(t, "10.96.0.50", aloneAt)
		},
	},
	"behind a router, beside another DHCP server": {
		boot{net: far, mac: farAway, mode: "proxy", other: true, router: true, until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs far away")
		},
	},
	"behind a router, with addresses from here": {
		boot{net: far, mac: farAway, mode: "server", router: true, until: answersRead},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.installs(t, "Installs far away")
			seen.has(t, "10.98.0.50", farAway)
		},
	},
	// What Netboot has no answers for, and knows no kernel in, starts as a disc in a drive does.
	"the image of a disc": {
		boot{net: lan, mac: hasDisc, mode: "server", until: theDisc},
		func(t *testing.T, seen *seen) { seen.loaded(t) },
	},
	"the image of a disc, with a BIOS": {
		boot{net: lan, mac: hasDisc, mode: "server", firmware: "bios", until: theDisc},
		func(t *testing.T, seen *seen) { seen.loaded(t) },
	},
	// Firmware with Secure Boot on starts neither, and says nothing of why that anybody could read.
	"a system that nobody has signed": {
		boot{net: lan, mac: unsigned, mode: "server", until: ownDisk},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.refuses(t, "Is not signed", "A Debian")
		},
	},
	"the image of a disc that somebody has changed": {
		boot{net: lan, mac: changed, mode: "server", until: ownDisk},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.refuses(t, "Has a changed disc", "A changed disc 1")
		},
	},
	// A machine that is done, and one that nobody has added, are to find what is on their disks.
	// Were they given anything else, a system would be lost.
	"a machine that is done": {
		boot{net: lan, mac: isDone, mode: "proxy", other: true, until: ownDisk},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.goesOn(t, "Is done boots from its own disk.")
		},
	},
	"a machine that is done, with a BIOS": {
		boot{net: lan, mac: isDone, mode: "proxy", other: true, firmware: "bios", until: ownDisk},
		func(t *testing.T, seen *seen) {
			seen.loaded(t)
			seen.goesOn(t, "Is done boots from its own disk.")
		},
	},
	"a machine that nobody has added": {
		boot{net: lan, mac: stranger, mode: "proxy", other: true, until: ownDisk},
		func(t *testing.T, seen *seen) {
			seen.goesOn(t, stranger+" boots from its own disk. Nobody has added it to Netboot.")
			seen.listed(t)
		},
	},
	// UEFI asks four times, in a way of its own each, and an address is all that it has to get.
	"a machine that nobody has added, where addresses are given out": {
		boot{net: guests, mac: stranger, mode: "server", until: ownDisk},
		func(t *testing.T, seen *seen) {
			seen.goesOn(t, stranger+" boots from its own disk. Nobody has added it to Netboot.")
			seen.listed(t)
			seen.has(t, "10.97.0.100", stranger)
		},
	},
	"a machine that nobody has added, where addresses are given out, with a BIOS": {
		boot{net: guests, mac: stranger, mode: "server", firmware: "bios", until: ownDisk},
		func(t *testing.T, seen *seen) {
			seen.goesOn(t, stranger+" boots from its own disk. Nobody has added it to Netboot.")
			seen.listed(t)
			seen.has(t, "10.97.0.100", stranger)
		},
	},
	// This is what makes it safe to give out addresses beside other machines.
	"a machine that nobody has added, where none are given out": {
		boot{net: lan, mac: stranger, mode: "server", until: "there is no address for it"},
		func(t *testing.T, seen *seen) {
			seen.listed(t)
			if packets := seen.read(t, "packets.txt"); strings.Contains(packets, "BOOTP/DHCP, Reply") {
				t.Errorf("it was answered:\n%s", last(40, packets))
			}
		},
	},
}

// TestFirmware starts machines with real firmware from the network. They get an address, load a
// bootloader over TFTP, and that a script over HTTP, which starts the kernel of an installer.
func TestFirmware(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker is what keeps it off the network that this computer is on")
	}
	for name, one := range boots {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			one.then(t, one.start(t))
		})
	}
}

// rig is an image of what a machine is started in.
var rig = sync.OnceValues(func() (string, error) {
	const name = "netboot-conformance-rig"
	return name, inProject(nil, "docker", "build", "-q", "-t", name, "conformance/rig")
})

// forRig are the programs for that, the server and the one of card/main.go. They are for the
// processors that Docker has here, and that says nothing of the one that the machines get.
var forRig = sync.OnceValues(func() (string, error) {
	arch, err := exec.Command("docker", "version", "--format", "{{.Server.Arch}}").Output()
	if err != nil {
		return "", fmt.Errorf("docker does not run: %w", err)
	}
	dir := filepath.Join(scratch, "for-rig")
	return dir, errors.Join(
		build(filepath.Join(dir, "netboot"), "linux", strings.TrimSpace(string(arch)), "."),
		build(filepath.Join(dir, "card"), "linux", strings.TrimSpace(string(arch)), "./conformance/rig/card"),
	)
})

// prepared is the folder of a server that has all that the machines need, and has stopped.
var prepared = sync.OnceValues(func() (string, error) {
	dir := filepath.Join(scratch, "prepared")
	images := filepath.Join(dir, "images")
	if err := os.MkdirAll(images, 0o750); err != nil {
		return "", err
	}
	s, err := start(dir, "MEDIA_IMPORT_DIR="+images)
	if err != nil {
		return "", err
	}
	defer s.stop()
	if err := errors.Join(s.bootloaders(), makeDisc(dir, images)); err != nil {
		return "", err
	}
	debian, err := s.fetched("debian", "13", "x86_64", "")
	if err != nil {
		return "", err
	}
	old, err := s.fetched("debian", "12", "i386", "")
	if err != nil {
		return "", err
	}
	var signed map[string]any
	if err := s.do("GET", fmt.Sprintf("/boot-entries/%d", debian), nil, &signed); err != nil {
		return "", err
	}
	notSigned := map[string]any{"name": "A Debian", "template_id": signed["template"].(map[string]any)["id"]}
	for _, field := range []string{"icon", "arch", "method", "kernel", "initrds", "cmdline"} { // and no shim
		notSigned[field] = signed[field]
	}
	var bare struct{ ID uint64 }
	if err := s.do("POST", "/boot-entries", notSigned, &bare); err != nil {
		return "", err
	}
	discs := map[string]uint64{}
	for name, from := range map[string]string{"A disc": "disc-x86_64.iso", "A changed disc": "changed-x86_64.iso"} {
		disc, err := s.gets(map[string]any{"system": "other", "name": name, "version": "1", "arch": "x86_64", "icon": "other", "source": "server", "from": from})
		if err != nil {
			return "", err
		}
		discs[name] = *disc.BootEntryID
	}
	for _, network := range []map[string]any{
		{"name": "Here", "subnet": lan + ".0/24", "gateway": lan + ".1", "name_servers": []string{lan + ".1"}},
		{"name": "Far away", "subnet": far + ".0/24", "gateway": far + ".1", "name_servers": []string{far + ".1"}},
		{"name": "Guests", "subnet": guests + ".0/24", "gateway": guests + ".1", "range_from": guests + ".100", "range_to": guests + ".200"},
		{"name": "Cut off", "subnet": cutOff + ".0/24"},
	} {
		if err := s.do("POST", "/networks", network, nil); err != nil {
			return "", err
		}
	}
	for _, m := range []struct {
		name, mac, address string
		entry              uint64
	}{
		{"Installs here", toInstall, lan + ".50", debian}, {"Installs far away", farAway, far + ".50", debian},
		{"Installs alone", aloneAt, cutOff + ".50", debian}, {"Is done", isDone, lan + ".51", debian},
		{"Is old", isOld, lan + ".52", old}, {"Has a disc", hasDisc, lan + ".53", discs["A disc"]},
		{"Is not signed", unsigned, lan + ".54", bare.ID}, {"Has a changed disc", changed, lan + ".55", discs["A changed disc"]},
	} {
		var added machine
		err := s.do("POST", "/machines", map[string]any{
			"name": m.name, "boot_entry_id": m.entry, "cmdline": "console=ttyS0",
			"interfaces": []any{map[string]any{"name": "eth0", "mac": m.mac, "address": m.address, "primary": true}},
		}, &added)
		if err == nil && m.mac == isDone {
			err = s.do("POST", "/machines/own-disk", map[string]any{"ids": []uint64{added.ID}}, nil)
		}
		if err != nil {
			return "", err
		}
	}
	return dir, nil
})

// makeDisc puts the images of discs into a folder. The bootloaders have to be in that of the server.
func makeDisc(given, into string) error {
	image, err := rig()
	if err != nil {
		return err
	}
	scripts, err := filepath.Abs("rig")
	if err != nil {
		return err
	}
	return inProject(nil, "docker", "run", "--rm", "--network", "none",
		"-v", given+":/given:ro", "-v", scripts+":/rig:ro", "-v", into+":/out", image, "bash", "/rig/disc.sh")
}

// start has the machine started, and returns what there was to see.
func (b boot) start(t *testing.T) *seen {
	t.Helper()
	image, err := rig()
	if err != nil {
		t.Fatal(err)
	}
	programs, err := forRig()
	if err != nil {
		t.Fatal(err)
	}
	given, err := prepared()
	if err != nil {
		t.Fatal(err)
	}
	scripts, err := filepath.Abs("rig")
	if err != nil {
		t.Fatal(err)
	}

	see := &seen{boot: b, dir: folder(t)}
	run := exec.Command("docker", "run", "--rm", "--network", "none", "--privileged",
		"-v", programs+"/netboot:/netboot:ro", "-v", programs+"/card:/card:ro", "-v", given+":/given:ro", "-v", scripts+":/rig:ro", "-v", see.dir+":/out",
		"-e", "NET="+b.net, "-e", "MAC="+b.mac, "-e", "MODE="+b.mode, "-e", "OTHER="+yes(b.other), "-e", "ROUTER="+yes(b.router),
		"-e", "FIRMWARE="+cmp.Or(b.firmware, "uefi"), "-e", "UNTIL="+b.until, "-e", "WITHIN="+strconv.Itoa(600),
		image, "bash", "/rig/rig.sh")
	if said, err := run.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, said)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the end of what the machine said:\n%s\nand the server:\n%s", last(40, see.read(t, "console.txt")), last(20, see.read(t, "server.txt")))
		}
	})
	return see
}

func yes(is bool) string {
	if is {
		return "yes"
	}
	return "no"
}

// seen is what there was to see of one: what everybody said, and what the server knows by now.
type seen struct {
	boot

	dir   string
	again *server // on the folder that the one with the machine left behind
}

func (s *seen) read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return colours.ReplaceAllString(string(raw), "")
}

// said is that something was on the screen of the machine. That of a BIOS goes on in the next line
// after 80 letters.
func (s *seen) said(t *testing.T, about, want string) {
	t.Helper()
	console := s.read(t, "console.txt")
	if !strings.Contains(strings.NewReplacer("\r", "", "\n", "").Replace(console), want) {
		t.Errorf("%s: %q is not in\n%s", about, want, last(40, console))
	}
}

func (s *seen) server(t *testing.T) *server {
	t.Helper()
	if s.again == nil {
		var err error
		if s.again, err = start(s.dir); err != nil {
			t.Fatal(err)
		}
	}
	return s.again
}

// loaded is the way of a machine that knows nothing: its firmware asks the network, loads iPXE,
// and that asks again and loads the script. One that has iPXE already loads nothing before that.
func (s *seen) loaded(t *testing.T) {
	t.Helper()
	switch s.firmware {
	case "ipxe":
		if packets := s.read(t, "packets.txt"); strings.Contains(packets, "RRQ") {
			t.Errorf("it was told to load something first:\n%s", last(40, packets))
		}
	case "bios":
		s.said(t, "what its card was told to load", "Filename: ipxe/undionly.kpxe")
	case "uefi32":
		s.said(t, "what its firmware was told to load", "NBP filename is ipxe/snponly-i386.efi")
	default:
		s.said(t, "what its firmware was told to load", "NBP filename is ipxe/snponly-shim.efi")
	}
	server := s.net + ".2"
	if s.router {
		server = lan + ".2"
	}
	s.said(t, "what iPXE was told to load", "Filename: http://"+server+":8080/boot.ipxe?mac="+s.mac)
}

// installs has the server know that the machine is at it.
func (s *seen) installs(t *testing.T, name string) {
	t.Helper()
	has(t, "the kernel", s.read(t, "console.txt"), "Linux version")
	s.isNow(t, name, "installing", "", "to_install booted started")
}

// isNow is what the server knows of a machine by now, and what happened to that.
func (s *seen) isNow(t *testing.T, name, state, reason, happened string) {
	t.Helper()
	var all struct{ Items []machine }
	s.server(t).ask(t, "GET", "/machines", nil, &all)
	at := slices.IndexFunc(all.Items, func(m machine) bool { return m.Name == name })
	if at < 0 {
		t.Fatalf("there is no %s among %+v", name, all.Items)
	}
	if m := all.Items[at]; m.State != state || m.Reason != reason {
		t.Errorf("%s is %s: %s", name, m.State, m.Reason)
	}
	if got := kinds(s.server(t).history(t, all.Items[at].ID)); !strings.HasSuffix(got, happened) {
		t.Errorf("what happened to %s is %q", name, got)
	}
}

// has is about an address: somebody has it, and the server knows.
func (s *seen) has(t *testing.T, address, mac string) {
	t.Helper()
	var all struct{ Items []struct{ ID uint64 } }
	s.server(t).ask(t, "GET", "/networks", nil, &all)
	for _, one := range all.Items {
		var network struct {
			Addresses []struct{ Address, MAC, Kind string }
		}
		s.server(t).ask(t, "GET", fmt.Sprintf("/networks/%d", one.ID), nil, &network)
		for _, a := range network.Addresses {
			if a.Address == address && a.MAC == mac {
				return
			}
		}
	}
	t.Errorf("the server does not know that %s has %s", mac, address)
}

// listed is that somebody can add it without looking for its MAC.
func (s *seen) listed(t *testing.T) {
	t.Helper()
	var all struct{ Items []struct{ MAC string } }
	s.server(t).ask(t, "GET", "/strangers", nil, &all)
	if len(all.Items) != 1 || all.Items[0].MAC != s.mac {
		t.Errorf("the machines that nobody has added are %+v", all.Items)
	}
}

// refuses is that the firmware of a machine started nothing of what it was sent, and that somebody
// can read why, at the machine and on its page.
func (s *seen) refuses(t *testing.T, name, system string) {
	t.Helper()
	why := "It has Secure Boot on, and refused to start " + system + "."
	s.goesOn(t, name+" boots from its own disk. "+why)
	s.isNow(t, name, "stopped", why, "booted stopped")
}

// goesOn is that a machine is told why nothing is started on it from here, and that its firmware
// starts what is on its disk after that.
func (s *seen) goesOn(t *testing.T, why string) {
	t.Helper()
	s.said(t, "why", why)
	s.said(t, "its disk", ownDisk)
	if console := s.read(t, "console.txt"); strings.Contains(console, "Linux version") {
		t.Errorf("something was started on it:\n%s", last(40, console))
	}
}
