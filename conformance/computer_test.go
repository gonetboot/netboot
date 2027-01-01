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
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// computer is a sort of computer that QEMU can be here.
type computer struct {
	arch    string
	program string
	args    []string
	// code is the program of its UEFI, and store what that remembers, as a new one has it. One
	// with a BIOS has neither.
	code, store string
	secure      bool     // it has Secure Boot on
	loaders     []string // the iPXE that it is started with, and before that whatever has to load it
	fetches     bool     // them, from the network, as real firmware does
	console     string   // its serial port, as Linux calls it
}

// computerOf is one of an architecture. Its processor is the one of this computer, when it is
// the same, and otherwise software, which takes ten times as long. With Secure Boot on it starts
// nothing but what Microsoft has signed, or whoever a program of theirs vouches for.
func computerOf(arch string, secure bool) (computer, error) {
	if arch == "aarch64" {
		c := computer{arch: arch, program: "qemu-system-aarch64", args: []string{"-M", "virt"}, loaders: []string{"ipxe-arm64.efi"}, console: "ttyAMA0"}
		if secure {
			// The network of this firmware needs a source of chance, which only a newer processor has.
			c.args = append(c.args, "-device", "virtio-rng-pci")
			c.secure, c.loaders, c.fetches = true, []string{"snponly-arm64-shim.efi", "snponly-arm64.efi"}, true
			dir, err := outOfRig()
			c.code, c.store = filepath.Join(dir, "AAVMF_CODE.secboot.fd"), filepath.Join(dir, "AAVMF_VARS.secure.fd")
			return c, err
		}
		c.code, c.store = "/usr/share/AAVMF/AAVMF_CODE.fd", "/usr/share/AAVMF/AAVMF_VARS.fd"
		if file, err := exec.LookPath(c.program); err == nil && runtime.GOOS == "darwin" {
			beside := filepath.Join(filepath.Dir(file), "../share/qemu")
			c.code, c.store = filepath.Join(beside, "edk2-aarch64-code.fd"), filepath.Join(beside, "edk2-aarch64-vars.fd")
			if !there(c.store) {
				c.store = filepath.Join(beside, "edk2-arm-vars.fd") // as QEMU called it before 11.2
			}
		}
		return c, nil
	}

	c := computer{arch: pcOf(arch), program: "qemu-system-" + pcOf(arch), args: []string{"-M", "q35"}, loaders: []string{"ipxe.efi"}, console: "ttyS0"}
	code, store := "OVMF_CODE_4M.fd", "OVMF_VARS_4M.fd"
	switch {
	case arch == "i386":
		// The only UEFI of 32 bits is one that could do Secure Boot, and nobody has signed an iPXE for it.
		code, store = "OVMF32_CODE_4M.secboot.fd", "OVMF32_VARS_4M.fd"
		c.loaders, c.fetches = []string{"snponly-i386.efi"}, true
	case secure:
		code, store = "OVMF_CODE_4M.secboot.fd", "OVMF_VARS_4M.ms.fd"
		c.secure, c.loaders, c.fetches = true, []string{"snponly-shim.efi", "snponly.efi"}, true
	}
	if c.fetches {
		// These iPXEs work with the firmware's driver, and only for who fetched them that way. And
		// firmware that does Secure Boot has to be able to lock its flash, and cannot sleep.
		c.args = []string{"-M", "q35,smm=on", "-global", "driver=cfi.pflash01,property=secure,value=on", "-global", "ICH9-LPC.disable_s3=1"}
	}
	// Newer firmware needs a source of chance for its network on a PC too. So what starts from there
	// has the same everywhere, and not what this computer has.
	dir := "/usr/share/OVMF"
	if c.fetches || !there(filepath.Join(dir, code)) {
		var err error
		if dir, err = outOfRig(); err != nil {
			return c, err
		}
	}
	c.code, c.store = filepath.Join(dir, code), filepath.Join(dir, store)
	return c, nil
}

// outOfRig is the firmware of the other tests, for where it matters which it is, and for a
// computer that has none, such as a Mac. What an Arm machine needs for Secure Boot is only there.
var outOfRig = sync.OnceValues(func() (string, error) {
	image, err := rig()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(scratch, "firmware")
	if err := os.Mkdir(dir, 0o750); err != nil {
		return "", err
	}
	return dir, inProject(nil, "docker", "run", "--rm", "--network", "none", "-v", dir+":/out", image, "cp", "-rL", "/usr/share/OVMF/.", "/usr/share/AAVMF/.", "/out")
})

// pcOf is what has the processor for an architecture. One of 64 bits runs what is for 32 as well.
func pcOf(arch string) string { return strings.Replace(arch, "i386", "x86_64", 1) }

// thisArch is the architecture of this computer, as Linux calls it.
func thisArch() string {
	if runtime.GOARCH == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

// virtual says whether a machine can have the processor of this computer.
func virtual(arch string) bool {
	return arch == thisArch() && (runtime.GOOS == "darwin" || there("/dev/kvm"))
}

// isAMD says whether the processor of this computer is one of theirs. GitHub has them and those of
// Intel, and nobody can choose. Its computers are virtual machines themselves, and on an AMD what is
// installed for 32 bits, Debian 11 as well as 12, resets such a machine as soon as it loads its
// drivers, over and over. On an Intel it runs, and so it does where a processor is emulated.
func isAMD() bool {
	about, _ := os.ReadFile("/proc/cpuinfo") // which only Linux has
	return bytes.Contains(about, []byte("AuthenticAMD"))
}

func (c computer) processor() []string {
	switch {
	case !virtual(c.arch):
		return []string{"-accel", "tcg,thread=multi", "-cpu", "max", "-smp", "4"}
	case runtime.GOOS == "darwin":
		return []string{"-accel", "hvf", "-cpu", "host", "-smp", "2"}
	default:
		return []string{"-accel", "kvm", "-cpu", "host", "-smp", "2"}
	}
}

func there(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

// disk is one of a machine: what it is on, and how big it is in gigabytes.
type disk struct {
	bus  string
	size int
}

// attached is how QEMU is told of it, each with a controller of its own. The place in the boot
// order is only for a BIOS, and otherwise 0. UEFI has a list of its own, which whatever is installed
// changes, and QEMU would put that in order again at each start, as nobody does for a real machine.
func (d disk) attached(i int, file string, place int) []string {
	id, order := fmt.Sprintf("disk%d", i), ""
	if place > 0 {
		order = fmt.Sprintf(",bootindex=%d", place)
	}
	args := []string{"-drive", "if=none,format=qcow2,id=" + id + ",file=" + file}
	switch d.bus {
	case "nvme":
		return append(args, "-device", "nvme,serial=netboot"+id+",drive="+id+order)
	case "virtio":
		return append(args, "-device", "virtio-blk-pci,drive="+id+order)
	case "sata":
		return append(args, "-device", "ich9-ahci,id=on"+id, "-device", "ide-hd,bus=on"+id+".0,drive="+id+order)
	case "usb": // a stick, that is
		return append(args, "-device", "qemu-xhci,id=on"+id, "-device", "usb-storage,bus=on"+id+".0,drive="+id+order)
	case "pvscsi", "mptsas1068": // which VMware calls paravirtual, and LSI Logic SAS
		return append(args, "-device", d.bus+",id=on"+id, "-device", "scsi-hd,bus=on"+id+".0,drive="+id+order)
	default:
		return append(args, "-device", "virtio-scsi-pci,id=on"+id, "-device", "scsi-hd,bus=on"+id+".0,drive="+id+order)
	}
}

// vm is a virtual machine of one test.
type vm struct {
	dir     string
	args    []string
	port    string // of its SSH, on this computer
	key     string
	account string
	patient time.Duration // how long it may take over a command
	disks   []string

	slow   bool // it is done in software
	looked time.Time
	worked []float64 // the seconds that it has worked for by each minute

	process *exec.Cmd
	exited  chan struct{}
	said    output
	monitor io.WriteCloser
}

// virtio is the card that machines have when nothing is said of it.
const virtio = "virtio-net-pci"

// hardware is what a virtual machine is made from.
type hardware struct {
	computer

	bios    bool
	mac     string
	address string // that it gets on QEMU's network
	card    string
	second  string // the MAC of another card, which is on a network of its own
	quiet   bool   // nobody has IPv6 on that network, or announces a router
	memory  int    // in megabytes
	disks   []disk
	first   int    // the disk that comes first in the setup of a BIOS, which starts from no other
	cutOff  bool   // there is nothing on its network but the server, and no way to anywhere else
	was     string // the folder of the machine that it has been so far, whose disks it has
}

// here is where a machine finds the server on its network. Where that leads nowhere, QEMU has
// one address for it, and whoever connects to that is passed on. The machines come after it.
func (h hardware) here() string {
	if h.cutOff {
		return "10.0.2.10"
	}
	return "10.0.2.2"
}

// asksOnce says whether its firmware goes by a list of its own, in which whatever is installed puts
// itself first. A BIOS tries the network first here, and so does one that has iPXE in place of that.
func (h hardware) asksOnce() bool { return h.fetches && !h.bios }

// newVM makes one that asks s what to boot whenever it starts, and is still off. Its firmware is
// left out: iPXE is there from the start. What firmware makes of DHCP and TFTP, the other tests
// are about.
func newVM(t *testing.T, s *server, h hardware) *vm {
	t.Helper()
	m := &vm{dir: h.was, account: "root", patient: 5 * time.Minute}
	if h.was == "" {
		m.dir = folder(t)
	}
	if m.slow = !virtual(h.arch); m.slow {
		m.patient *= 6
	}
	var err error
	if m.port, err = freePort(); err != nil {
		t.Fatal(err)
	}
	if m.key, err = key(); err != nil {
		t.Fatal(err)
	}
	if h.card == "" {
		h.card = virtio
	}

	network := "dhcpstart=" + h.address
	script, fetches := "http://"+h.here()+":"+s.port+"/boot.ipxe", h.asksOnce()
	if fetches {
		network += ",tftp=" + m.dir + ",bootfile=" + h.loaders[0]
	} else {
		network += ",bootfile=" + script
	}
	if h.second != "" {
		// Its slot is before that of the card it boots over, so every system finds it first.
		other := "user,id=net1,net=10.30.0.0/24,ipv6-net=fd00:30::/64,ipv6-host=fd00:30::2"
		if h.quiet {
			other = "user,id=net1,net=10.30.0.0/24,ipv6=off"
		}
		m.args = append(m.args, "-netdev", other, "-device", h.card+",netdev=net1,mac="+h.second+",romfile=,addr=0x8")
		h.mac += ",addr=0x9"
		network += ",ipv6-net=fd00:20::/64,ipv6-host=fd00:20::2"
	}
	if h.cutOff {
		network += ",restrict=on,guestfwd=tcp:" + h.here() + ":" + s.port + "-cmd:nc 127.0.0.1 " + s.port
	}
	m.args = append(append(append(slices.Clone(h.args), h.processor()...), m.args...),
		"-m", strconv.Itoa(h.memory), "-display", "none", "-monitor", "stdio", "-serial", "file:"+m.file("console.txt"),
		"-netdev", "user,id=net0,hostfwd=tcp:127.0.0.1:"+m.port+"-"+h.address+":22,"+network)
	if h.bios {
		// The iPXE that QEMU has on its network cards is the bootloader.
		m.args = append(m.args, "-device", h.card+",netdev=net0,mac="+h.mac+",bootindex=1")
	} else {
		for _, loader := range h.loaders {
			if err := s.file("/media/ipxe/"+loader, m.file(loader)); err != nil {
				t.Fatal(err)
			}
		}
		if err := copyOf(h.store, m.file("firmware")); err != nil {
			t.Fatal(err)
		}
		m.args = append(m.args,
			"-drive", "if=pflash,format=raw,readonly=on,file="+h.code, "-drive", "if=pflash,format=raw,file="+m.file("firmware"))
		card := []string{"-device", h.card + ",netdev=net0,mac=" + h.mac + ",romfile="}
		if fetches {
			// QEMU's own network would send iPXE to itself, so this is beside it, where it looks first.
			if err := os.WriteFile(m.file("autoexec.ipxe"), []byte("#!ipxe\ndhcp\nchain "+script+"?mac=${netX/mac}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if h.card != virtio {
				// The firmware only has a driver for this one, and Windows for any but this. So there is one
				// for each of them, with the same address on a network like the other.
				m.args = append(m.args, "-netdev", "user,id=first,"+network)
				card = append(card, "-device", virtio+",netdev=first,mac="+h.mac+",romfile=")
			}
			m.args = append(m.args, card...)
		} else {
			m.args = append(append(m.args, card...), "-kernel", m.file(h.loaders[0]))
		}
	}
	m.args = append([]string{h.program}, m.args...)
	for i, d := range h.disks {
		file := m.file(fmt.Sprintf("disk%d", i))
		if h.was == "" {
			if said, err := exec.Command("qemu-img", "create", "-q", "-f", "qcow2", file, fmt.Sprintf("%dG", d.size)).CombinedOutput(); err != nil {
				t.Fatalf("qemu-img: %v: %s", err, said)
			}
		}
		m.disks = append(m.disks, file)
		place := 0
		if h.bios { // which tries the network, then the first disk, and then the others
			if place = i + 3; i == h.first {
				place = 2
			}
		}
		m.args = append(m.args, d.attached(i, file, place)...)
	}
	t.Cleanup(m.off)
	return m
}

func (m *vm) file(name string) string { return filepath.Join(m.dir, name) }

// folder is where a test keeps what it makes. What a machine said stays there afterwards when
// somebody wants to see it, and nothing else does: a disk is gigabytes.
func folder(t *testing.T) string {
	t.Helper()
	keep := os.Getenv("CONFORMANCE_KEEP")
	if keep == "" {
		return t.TempDir()
	}
	dir, err := filepath.Abs(filepath.Join(keep, t.Name()))
	if err == nil {
		err = os.MkdirAll(dir, 0o750)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		all, _ := os.ReadDir(dir)
		for _, one := range all {
			if kind := filepath.Ext(one.Name()); kind != ".txt" && kind != ".png" {
				_ = os.RemoveAll(filepath.Join(dir, one.Name()))
			}
		}
	})
	return dir
}

func copyOf(from, to string) error {
	raw, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, raw, 0o600)
}

// on starts it.
func (m *vm) on(t *testing.T) {
	t.Helper()
	m.process = exec.Command(m.args[0], m.args[1:]...)
	m.process.Stdout, m.process.Stderr = &m.said, &m.said
	var err error
	if m.monitor, err = m.process.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := m.process.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	m.exited = exited
	go func() { _ = m.process.Wait(); close(exited) }()
}

// off is its power button.
func (m *vm) off() {
	if m.process != nil {
		_ = m.process.Process.Kill()
		<-m.exited
	}
}

// isOff says whether it is off, or as good as that, because its kernel has crashed.
func (m *vm) isOff() bool {
	select {
	case <-m.exited:
		return true
	default:
		return strings.Contains(m.console(), "end Kernel panic")
	}
}

// colours are what a console is told besides what it says.
var colours = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

// console is what it has said on its serial port since it was made.
func (m *vm) console() string {
	raw, _ := os.ReadFile(m.file("console.txt"))
	return colours.ReplaceAllString(string(raw), "")
}

// gaveUp says whether it is at a prompt, where nobody is going to type: that of its firmware,
// or of a Linux that cannot go on.
func (m *vm) gaveUp() bool {
	said := m.console()
	return slices.ContainsFunc([]string{"Shell> ", "Press any key to enter the Boot Manager Menu", "(initramfs) ", "[rootfs ~]# "},
		func(prompt string) bool { return strings.Contains(said, prompt) })
}

// idles says whether it has done next to nothing for twenty minutes, like one whose download has
// fallen silent, or that waits for somebody to type. A machine in software is given hours, and not
// for that. The longest that one has waited and then gone on was a quarter of an hour, by a Windows
// whose domain does not answer.
func (m *vm) idles() bool {
	if !m.slow || time.Since(m.looked) < time.Minute {
		return false
	}
	m.looked = time.Now()
	said, err := exec.Command("ps", "-o", "time=", "-p", strconv.Itoa(m.process.Process.Pid)).Output()
	if err != nil {
		return false // because it is off
	}
	worked := 0.0
	for _, part := range strings.FieldsFunc(string(said), func(r rune) bool { return strings.ContainsRune("-: \n", r) }) {
		n, _ := strconv.ParseFloat(part, 64)
		worked = 60*worked + n
	}
	m.worked = append(m.worked, worked)
	before := len(m.worked) - 1 - 20
	return before >= 0 && worked-m.worked[before] < 2*60
}

// picture writes what is on its screen to a file. Windows says nothing anywhere else, and nor
// does a bootloader that stops.
func (m *vm) picture(t *testing.T) {
	t.Helper()
	if _, err := fmt.Fprintf(m.monitor, "screendump %s -f png\n", m.file("screen.png")); err == nil {
		time.Sleep(2 * time.Second)
	}
}

// key is what the tests open every machine with. The half that a machine is told is beside it.
var key = sync.OnceValues(func() (string, error) {
	file := filepath.Join(scratch, "key")
	if said, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "conformance", "-f", file).CombinedOutput(); err != nil {
		return "", fmt.Errorf("ssh-keygen: %w: %s", err, said)
	}
	return file, nil
})

// tell has it run a command, which can read stdin, and returns what that said.
func (m *vm) tell(command, stdin string) (string, error) {
	return m.ssh(m.account, command, stdin, nil, "-i", m.key, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes")
}

// askpass is the program that ssh gets a password from, when nobody is there to type it.
var askpass = sync.OnceValues(func() (string, error) {
	file := filepath.Join(scratch, "askpass")
	return file, os.WriteFile(file, []byte("#!/bin/sh\necho \"$PASSWORD\"\n"), 0o700) //nolint:gosec // it is to be run
})

// letsIn has somebody sign in with a password and not with a key.
func (m *vm) letsIn(account, password string) (string, error) {
	program, err := askpass()
	if err != nil {
		return "", err
	}
	return m.ssh(account, "exit", "", []string{"SSH_ASKPASS=" + program, "SSH_ASKPASS_REQUIRE=force", "PASSWORD=" + password},
		"-o", "PubkeyAuthentication=no", "-o", "NumberOfPasswordPrompts=1")
}

func (m *vm) ssh(account, command, stdin string, environment []string, options ...string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), m.patient)
	defer stop()
	ssh := exec.CommandContext(ctx, "ssh", slices.Concat(options, []string{
		"-p", m.port, "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
		"-o", "ConnectTimeout=5", "-o", "ServerAliveInterval=10", account + "@127.0.0.1", command,
	})...)
	ssh.Stdin, ssh.Env = strings.NewReader(stdin), append(os.Environ(), environment...)
	said, err := ssh.CombinedOutput()
	return string(said), err
}
