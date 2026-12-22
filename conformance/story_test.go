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
	_ "embed"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// installing is an install on its way: a machine of the inventory, and the virtual one that has
// its MAC.
type installing struct {
	install

	server  *server
	vm      *vm
	made    hardware // what that is made from
	name    string
	id      uint64
	told    map[string]string // the variables of the machine
	fixed   string            // its address, when it has one for good
	lasting []lasting         // all that it has for good, when it has two cards: those of the second one come first
	watched time.Time         // when there was last a picture of its screen
}

// lasting is an address that a machine has for good, and by way of what it answers over that.
type lasting struct{ address, prefix, gateway string }

// oddKeys are for nobody to sign in with. They have everything in them that means something to a
// shell, to a script of Windows, or to a file that a key is written into.
const oddKeys = `ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFAHd6aILgH5Zv0v5zn23dhg5GVBvLQJNtDahrwTbhmF Alice's & Bob's <100%> $HOME \n` + "`id`" + `
from="10.0.0.0/8",command="/bin/echo 'no' \"$HOME\"" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFAHd6aILgH5Zv0v5zn23dhg5GVBvLQJNtDahrwTbhmF backup`

// make puts the machine together.
func (on *installing) make(t *testing.T, h hardware) {
	t.Helper()
	on.vm, on.made, on.bios = newVM(t, on.server, h), h, h.bios
	if on.isWindows() {
		on.vm.account = "Administrator"
	}
}

// at gives it its addresses, by a number that no other machine has.
func (on *installing) at(h hardware, number int) hardware {
	h.mac, h.address = fmt.Sprintf("52:54:00:4e:42:%02x", number), fmt.Sprintf("10.0.2.%d", number)
	if on.two {
		h.second, h.quiet = fmt.Sprintf("52:54:00:4e:43:%02x", number), !on.install.fixed
		on.lasting = []lasting{{fmt.Sprintf("10.30.0.%d", number), "/24", "10.30.0.2"}}
		if on.install.fixed {
			on.lasting = append(on.lasting, lasting{fmt.Sprintf("fd00:30::%x", number), "/64", "fd00:30::2"},
				lasting{h.address, "/24", "10.0.2.2"}, lasting{fmt.Sprintf("fd00:20::%x", number), "/64", "fd00:20::2"})
		}
	}
	return h
}

// proof is what it stands on: what it is and what is asked of it, the tests that do that, and all
// that its machine is sent, also when that is told more or has its firmware switched halfway.
func (on *installing) proof(t *testing.T, h hardware, entry uint64, image string) proof {
	t.Helper()
	is := on.install
	is.within = 0
	parts := []string{strings.ReplaceAll(fmt.Sprintf("%#v", is), ", ", ",\n"), sumsOf(t, "story_test.go", "look.sh", "look.ps1")}
	if image != "" {
		parts = append(parts, sizeOfImage(t, image))
	}
	if on.always {
		file, err := program()
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, sumsOf(t, file))
	}
	sent := func(h hardware, tell map[string]string) {
		double := *on
		double.with = maps.Collect(maps.All(on.with))
		maps.Copy(double.with, tell)
		h = double.at(h, aDouble)
		all := on.server.sentTo(t, h, func() uint64 { double.add(t, h, entry, ""); return double.id })
		has(t, "what it is sent", all, "/autoinstall/its-token\n") // without its answers it would say nothing
		parts = append(parts, all)
	}
	sent(h, nil)
	if on.tell != nil {
		sent(h, on.tell)
	}
	if on.switched {
		h.bios = !h.bios
		sent(h, nil)
	}
	return proofOf(t, on.arch, parts...)
}

// add puts it into the inventory, and has it install. Whoever has the key can sign in on it.
func (on *installing) add(t *testing.T, h hardware, entry uint64, key string) {
	t.Helper()
	on.told = map[string]string{"root_authorized_keys": oddKeys + "\n" + key, "ntp_server": timeServer}
	card := map[string]any{"name": "eth0", "mac": h.mac, "primary": true}
	cards := []any{card}
	if on.install.fixed {
		on.fixed = h.address
		card["address"], card["fixed"] = h.address, true
	}
	if h.second != "" {
		cards = append(cards, map[string]any{"name": "eth1", "mac": h.second, "address": on.lasting[0].address, "fixed": true})
		for i, a := range on.lasting {
			if strings.Contains(a.address, ":") {
				its := cards[len(cards)-1-i/2].(map[string]any)
				its["ipv6_address"], its["ipv6_gateway"] = a.address, a.gateway
			}
		}
	}
	wanted := map[string]any{"name": on.name, "boot_entry_id": entry, "variables": on.told, "interfaces": cards}
	if on.isWindows() {
		on.told["windows_admin_password"] = "Conformance-Pass-4821!"
	} else {
		on.told["post_kernel_options"] = "console=" + h.console
		wanted["cmdline"] = strings.TrimSpace("console=" + h.console + " " + os.Getenv("CONFORMANCE_CMDLINE"))
	}
	maps.Copy(on.told, on.with)
	var added machine
	on.server.ask(t, "POST", "/machines", wanted, &added)
	on.id = added.ID
	on.goAhead(t)
}

// goAhead is the button that has it install.
func (on *installing) goAhead(t *testing.T) {
	t.Helper()
	on.server.ask(t, "POST", "/machines/install", map[string]any{"ids": []uint64{on.id}}, nil)
	if now := on.server.machine(t, on.id); now.State != "ready" {
		t.Fatalf("it was asked to install, and is %q: %s", now.State, now.Reason)
	}
}

// goes is all that happens then.
func (on *installing) goes(t *testing.T) {
	t.Cleanup(func() {
		if t.Failed() {
			on.explain(t)
		}
	})
	if on.tell != nil {
		on.stopsToAsk(t)
	}
	on.vm.on(t)
	if on.stops != "" {
		on.until(t, "stopped")
		on.vm.off()
		has(t, "why it stopped", on.server.machine(t, on.id).Reason, on.stops)
		on.touchedNoDisk(t)
		return
	}
	before := on.arrives(t)
	if !on.again && !on.switched {
		return
	}
	on.goAhead(t)
	if on.switched {
		on.vm.off()
		on.made.bios, on.made.was = !on.made.bios, on.vm.dir
		on.make(t, on.made)
		on.vm.on(t)
	} else {
		if on.made.asksOnce() {
			on.picksTheNetwork(t)
		}
		restart := "reboot"
		if on.isWindows() {
			restart = "shutdown /r /t 0"
		}
		_, _ = on.vm.tell(restart, "")
	}
	if after := on.arrives(t); slices.Equal(before["id"], after["id"]) {
		t.Error("it was installed again, and is still the system that was there before")
	}
}

// Both have it start from the network the next time, as somebody does who picks that in the boot
// menu of its firmware.
const (
	pickOnLinux = `cd /sys/firmware/efi/efivars && for one in Boot0*; do
	tr -d '\000' < "$one" | grep -aq PXEv4 || continue
	number=${one#Boot} && number=$((0x${number%%-*}))
	printf "\007\000\000\000\\$(printf %03o $((number % 256)))\\$(printf %03o $((number / 256)))" > "BootNext-${one#*-}"
	exit
done; exit 1`
	pickOnWindows = `foreach ($line in bcdedit /enum firmware) {
	if ($line -match '\{[0-9a-f-]{36}\}') { $one = $Matches[0] }
	if ($line -match 'PXEv4') { bcdedit /set '{fwbootmgr}' bootsequence $one; exit $LASTEXITCODE }
}
exit 1`
)

func (on *installing) picksTheNetwork(t *testing.T) {
	t.Helper()
	shell, script := "sh", pickOnLinux
	if on.isWindows() {
		shell, script = "powershell -NoProfile -Command -", pickOnWindows
	}
	if said, err := on.vm.tell(shell, script); err != nil {
		t.Fatalf("its firmware has no network to start from: %v: %s", err, said)
	}
}

// arrives is its install up to where somebody signs in on it, and asks it all that there is to ask.
func (on *installing) arrives(t *testing.T) map[string][]string {
	on.until(t, "installed")
	says := on.look(t)
	happened := on.server.history(t, on.id)
	for n := len(happened); !on.made.asksOnce() && n > 0 && happened[n-1].Kind == "own_disk"; n-- {
		happened = happened[:n-1]
	}
	if got := kinds(happened); !strings.HasSuffix(got, "booted started finished") {
		t.Fatalf("what happened to it is %q", got)
	}
	if onto := happened[len(happened)-1].Detail; !strings.HasPrefix(onto, on.namesDisks()) || !strings.HasPrefix(onto, on.onto) {
		t.Errorf("its history says that it was installed onto %q", onto)
	}
	for account, its := range map[string]string{"Administrator": "windows_admin_password", "ops": "windows_user_password"} {
		if on.told[its] != "" {
			on.signsIn(t, account, on.told[its])
		}
	}
	// One of them crashes over this, and starts from its disk once more.
	for _, q := range on.asked {
		on.answers(t, q)
	}
	return says
}

// namesDisks is how the names of disks begin on its system.
func (on *installing) namesDisks() string {
	if on.isWindows() {
		return "disk "
	}
	return "/dev/"
}

// stopsToAsk is what a machine does that has several disks to install onto: it touches none of
// them, says what it has, and goes on when somebody has said which.
func (on *installing) stopsToAsk(t *testing.T) {
	on.vm.on(t)
	on.until(t, "stopped")
	on.vm.off()
	why := on.server.machine(t, on.id).Reason
	t.Logf("it stopped: %s", why)
	for _, want := range append([]string{fmt.Sprintf("This machine has %d disks", len(on.disks))}, on.found...) {
		has(t, "why it stopped", why, want)
	}
	on.touchedNoDisk(t)
	maps.Copy(on.told, on.tell)
	on.server.ask(t, "PATCH", fmt.Sprintf("/machines/%d", on.id), map[string]any{"variables": on.told}, nil)
	on.goAhead(t)
}

// touchedNoDisk is that it left all of them alone, because nobody had said which one it may wipe.
func (on *installing) touchedNoDisk(t *testing.T) {
	t.Helper()
	for i := range on.disks {
		if !on.empty(t, i) {
			t.Errorf("it wrote on disk %d before anybody had said which", i)
		}
	}
}

// empty says whether nothing was ever written on one of its disks. The file of one that is new
// has only a few hundred kilobytes.
func (on *installing) empty(t *testing.T, i int) bool {
	t.Helper()
	file, err := os.Stat(on.vm.disks[i])
	if err != nil {
		t.Fatal(err)
	}
	return file.Size() < 1<<20
}

// watch keeps a picture of the screen of a Windows, once a minute, for whoever wants to see how far
// it is. All others say that on their console.
func (on *installing) watch(t *testing.T) {
	if on.isWindows() && time.Since(on.watched) > time.Minute {
		on.vm.picture(t)
		on.watched = time.Now()
	}
}

// until waits for the server to say that it is so far.
func (on *installing) until(t *testing.T, state string) {
	began, was := time.Now(), ""
	for {
		on.watch(t)
		now := on.server.machine(t, on.id)
		if now.State != was {
			t.Logf("%s: %s", time.Since(began).Round(time.Second), now.State)
			was = now.State
		}
		switch {
		case now.State == state:
			return
		case slices.Contains([]string{"stopped", "cannot_boot", "nothing", "installed", "own_disk"}, now.State):
			t.Fatalf("it is %s, and was to be %s: %s", now.State, state, now.Reason)
		case on.vm.isOff():
			t.Fatalf("it went off while it was %s", now.State)
		case on.vm.gaveUp():
			t.Fatalf("it is at a prompt while it is %s", now.State)
		case on.vm.idles():
			t.Fatalf("it is %s, and has done nothing for twenty minutes", now.State)
		case time.Since(began) > on.within:
			t.Fatalf("it is still %s after %s", now.State, on.within)
		}
		time.Sleep(2 * time.Second)
	}
}

// These ask a system about itself. Each line of what it says is about one thing.
var (
	//go:embed look.sh
	lookScript string
	//go:embed look.ps1
	lookAtWindows string
)

// look signs in on it and has it say what it is, which it has to have right.
func (on *installing) look(t *testing.T) map[string][]string {
	shell, script := "sh", lookScript
	if on.isWindows() {
		shell, script = "powershell -NoProfile -Command -", lookAtWindows
	}
	began := time.Now()
	text, err := on.vm.tell(shell, script)
	// Alpine lets people in before it installs, so until it has started again, that answers. Its
	// kernel was told where its answer file is, and that of an installed system never was.
	for ; err != nil || strings.Contains(text, "/autoinstall/"); text, err = on.vm.tell(shell, script) {
		if time.Since(began) > on.within/2 || on.vm.isOff() || on.vm.gaveUp() || on.vm.idles() {
			t.Fatalf("nobody can sign in on it: %v: %s", err, text)
		}
		on.watch(t)
		time.Sleep(3 * time.Second)
	}
	t.Logf("somebody could sign in after %s:\n%s", time.Since(began).Round(time.Second), text)

	says := map[string][]string{}
	for line := range strings.Lines(text) {
		if about, what, ok := strings.Cut(strings.TrimSpace(line), ": "); ok {
			says[about] = append(says[about], what)
		}
	}
	name, firmware, secure := on.name, "UEFI", "off"
	if on.bios {
		firmware = "BIOS"
	} else if on.made.secure {
		secure = "on"
	}
	if on.isWindows() {
		name = name[:15] // which is all that Windows takes
	}
	wants := []struct{ about, want string }{
		{"name", name}, {"system", on.release.name}, {"firmware", firmware}, {"secure boot", secure}, {"root", on.namesDisks()}, {"root", on.onto},
		{"zone", cmp.Or(on.zone, "UTC")}, {"time server", timeServer},
		{"keeps the time", ""}, // by whichever service, as long as there is one
	}
	if on.isWindows() {
		wants = append(wants, struct{ about, want string }{"asks who uses it", "no"})
	} else {
		wants = append(wants, struct{ about, want string }{"kernel", on.told["post_kernel_options"]})
	}
	if on.fixed != "" {
		wants = append(wants, []struct{ about, want string }{{"address", on.fixed + "/24 fixed"}, {"mtu", "mtu 1400"}, {"domain", domain}}...)
	}
	for _, w := range wants {
		if !slices.ContainsFunc(says[w.about], func(what string) bool { return strings.Contains(what, w.want) }) {
			t.Errorf("of its %s it says %q, and there is no %q in that", w.about, says[w.about], w.want)
		}
	}
	// An image is made for either firmware. Anything else has no use for what only the other one starts from.
	other := map[string]string{"UEFI": "BIOS boot", "BIOS": "EFI System"}[firmware]
	if on.image == "" && slices.Contains(says["has a partition"], other) {
		t.Errorf("with %s nothing starts from %q, and of its partitions it says %q", firmware, other, says["has a partition"])
	}
	for key := range strings.Lines(oddKeys) {
		if !slices.Contains(says["key"], strings.TrimSpace(key)) {
			t.Errorf("of the keys that it was told it has %q, and there is no %q in that", says["key"], key)
		}
	}
	if writes := slices.Sorted(slices.Values(says["writes beside the keys"])); on.isWindows() && !slices.Equal(writes, []string{`BUILTIN\Administrators`, `NT AUTHORITY\SYSTEM`}) {
		t.Errorf("beside its keys %q may write, and with others there many an sshd does not start", writes)
	}
	if on.lasting != nil {
		on.hasBothCards(t, says)
	}
	fails := says["did not start"]
	if on.made.secure && on.arch == "aarch64" && slices.Equal(fails, []string{"kdump.service"}) {
		// It has another kernel wait for a crash. The Red Hat family packs its kernel for Arm, and has
		// signed the package and not what is in it, which Secure Boot refuses there.
		fails = nil
	}
	if fails != nil {
		t.Errorf("not all of it starts: %q", fails)
	}
	if leads := on.image == "" || on.online; (says["way out"] != nil) != leads || (says["name server"] != nil) != leads {
		t.Errorf("its way out is %q and its name servers are %q, and that its network leads out is %t", says["way out"], says["name server"], leads)
	}
	for i := range on.disks {
		if i != on.chosen && !on.empty(t, i) {
			t.Errorf("it wrote on disk %d, which nobody had chosen", i)
		}
	}
	return says
}

// hasBothCards is about a machine with two. What came in over one of them is answered over that
// one, whoever sent it, and all the rest goes out over the first.
func (on *installing) hasBothCards(t *testing.T, says map[string][]string) {
	t.Helper()
	is := func(about, begins, has string) bool {
		return slices.ContainsFunc(says[about], func(what string) bool { return strings.HasPrefix(what, begins) && strings.Contains(what, has) })
	}
	for _, a := range on.lasting {
		network := " " + a.address[:strings.LastIndexAny(a.address, ".:")+1]
		if !is("address", "", " "+a.address+a.prefix+" fixed") || slices.ContainsFunc(says["address"], func(what string) bool {
			return strings.Contains(what, network) && strings.HasSuffix(what, " lent")
		}) {
			t.Errorf("of its addresses it says %q, and %s is not the only one that it has there, and for good", says["address"], a.address)
		}
		if !is("way far", a.address+" ", " via "+a.gateway+" ") || is("way next door", a.address+" ", " via ") {
			t.Errorf("from %s it goes far away by %q, and next door by %q", a.address, says["way far"], says["way next door"])
		}
	}
	out := []string{"10.0.2.2", "fe80::2"} // which is what the router there says of itself
	if on.install.fixed {
		out[1] = "fd00:20::2"
	}
	if got := slices.Concat(says["way out"], says["way out-6"]); !slices.Equal(got, out) || !is("mtu", "", " mtu 1300 ") {
		t.Errorf("it goes out by way of %q, and not of %q, and the frames of its cards are %q", got, out, says["mtu"])
	}
}

// signsIn is what somebody does who has no key. When a Windows restarts just then, they try again.
func (on *installing) signsIn(t *testing.T, account, password string) {
	t.Helper()
	for began := time.Now(); ; time.Sleep(5 * time.Second) {
		said, err := on.vm.letsIn(account, password)
		if err == nil {
			return
		}
		if strings.Contains(said, "Permission denied") || time.Since(began) > on.within/24 {
			t.Errorf("%s cannot sign in with the password that it was given: %v: %s", account, err, said)
			return
		}
	}
}

// answers asks one more thing. The first time that Windows starts it goes on with some of them
// when somebody can sign in already, so it is asked again for a while.
func (on *installing) answers(t *testing.T, q question) {
	t.Helper()
	for began := time.Now(); ; time.Sleep(5 * time.Second) {
		answer, err := on.vm.tell(q.command, "")
		if err == nil && strings.Contains(answer, q.want) {
			return
		}
		if time.Since(began) > on.within/24 {
			t.Errorf("of its %s it says %q, and there is no %q in that: %v", q.about, answer, q.want, err)
			return
		}
	}
}

// explain says all that there is to know of one that went wrong.
func (on *installing) explain(t *testing.T) {
	if on.vm.process != nil && !on.vm.isOff() {
		on.vm.picture(t)
	}
	t.Logf("what happened: %+v\nwhat QEMU says: %s\nthe end of what the machine said:\n%s",
		on.server.history(t, on.id), last(10, on.vm.said.String()), last(60, on.vm.console()))
}

// withFile makes another boot entry of one that is there, with an answer file that is put together
// as somebody does that on its page.
func (s *server) withFile(t *testing.T, from uint64, name string, c install) uint64 {
	t.Helper()
	var entry map[string]any
	s.ask(t, "GET", fmt.Sprintf("/boot-entries/%d", from), nil, &entry)
	file := struct {
		Format string `json:"format"`
		Body   string `json:"body"`
	}{Format: c.format}
	if comes, ok := entry["template"].(map[string]any); ok {
		s.ask(t, "GET", fmt.Sprintf("/templates/%v", comes["id"]), nil, &file)
	}
	if c.begun != nil {
		var begun struct{ ID uint64 }
		s.ask(t, "POST", "/templates", map[string]any{"name": name + "-begun", "format": file.Format, "choices": c.begun}, &begun)
		s.ask(t, "GET", fmt.Sprintf("/templates/%d", begun.ID), nil, &file)
	}

	for _, one := range c.placed {
		var edit struct {
			Line, Remove int
			Lines        []string
		}
		s.ask(t, "POST", "/formats/"+file.Format+"/place", map[string]any{"body": file.Body, "directive": one.directive, "values": one.values}, &edit)
		lines := strings.Split(file.Body, "\n")
		file.Body = strings.Join(slices.Replace(lines, edit.Line-1, edit.Line-1+edit.Remove, edit.Lines...), "\n")
	}
	var read struct {
		Problems []struct {
			Title string `json:"title"`
			Line  int    `json:"line"`
		} `json:"problems"`
	}
	s.ask(t, "POST", "/formats/"+file.Format+"/read", map[string]any{"body": file.Body}, &read)
	if len(read.Problems) > 0 {
		t.Errorf("of what the page puts into the file, it says itself that it is wrong: %+v", read.Problems)
	}
	t.Logf("the answer file is\n%s", file.Body)

	var made struct{ ID uint64 }
	s.ask(t, "POST", "/templates", map[string]any{"name": name, "format": file.Format, "body": file.Body}, &made)
	copied := map[string]any{"name": name, "template_id": made.ID}
	for _, field := range []string{"icon", "arch", "method", "kernel", "initrds", "shim", "cmdline", "files", "wimboot_args", "image", "variables"} {
		copied[field] = entry[field]
	}
	s.ask(t, "POST", "/boot-entries", copied, &made)
	return made.ID
}
