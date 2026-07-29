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

package library_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// withThreeCards has a machine with one card that it boots over, one with addresses on another
// network that leads out as well, and one that asks for its address. The kernel finds them in
// another order, and has other names for them than its page: those are in the folder.
func withThreeCards(t *testing.T) (*lab, string) {
	t.Helper()
	l := open(t)
	check.OK(t, l.db.Model(&models.Network{}).Where("name = ?", "Storage").UpdateColumn("gateway", "10.30.0.1").Error)
	entry := l.web01.BootEntryID
	l.web01 = seed.Machine(t, l.db, "web02",
		func(m *models.Machine) { m.Hostname, m.Token, m.BootEntryID = "web02.lab.example", "T0KEN2", entry },
		seed.On("first", "52:54:00:4a:20:01", "10.20.0.22"), seed.On("second", "52:54:00:4a:20:02", "10.30.0.22"), seed.On("third", "52:54:00:4a:20:03", ""),
		func(m *models.Machine) {
			for i, gateway := range []string{"fe80::1", "2001:db8:30::1"} {
				card := &m.Interfaces[i]
				card.Fixed, card.IPv6Address, card.IPv6Prefix, card.IPv6Gateway = true, seed.IP(fmt.Sprintf("2001:db8:%d::22", 20+10*i)), 64, seed.IP(gateway)
			}
		})
	found := t.TempDir()
	for name, mac := range map[string]string{
		"lo": "00:00:00:00:00:00", "enp0s8": "52:54:00:4a:20:02", "enp0s9": "52:54:00:4a:20:01", "enp0s10": "52:54:00:4a:20:03",
	} {
		check.OK(t, os.Mkdir(filepath.Join(found, name), 0o700))
		check.OK(t, os.WriteFile(filepath.Join(found, name, "address"), []byte(mac+"\n"), 0o600))
	}
	return l, found
}

// eitherWay is a snippet as it is written, and on one line between quotes, which is how a preseed
// has it. Both have to come to the same.
func eitherWay(name string) []string {
	include := `{% include "` + name + `" %}`
	return []string{include, `sh -c '{% filter oneline %}` + include + `{% endfilter %}'`}
}

func contents(t *testing.T, path ...string) string {
	t.Helper()
	return string(check.Must[[]byte](t)(os.ReadFile(filepath.Join(path...))))
}

func TestDebianSetsUpEveryCard(t *testing.T) {
	t.Parallel()
	l, found := withThreeCards(t)
	const installer = "auto lo\niface lo inet loopback\n\nallow-hotplug enp0s9\niface enp0s9 inet static\n"
	for _, body := range eitherWay("network-interfaces") {
		file := filepath.Join(t.TempDir(), "interfaces")
		check.OK(t, os.WriteFile(file, []byte(installer), 0o600))
		script := strings.NewReplacer("/etc/network/interfaces", file, "/sys/class/net", found).Replace(l.filled(body, nil))
		_, called, through := run(t, script, "sed")
		check.True(t, "it goes on", through)
		check.Contains(t, called, `\2 mtu 9000/ `+file)
		check.Equal(t, "what the installed system has", contents(t, file), installer+`iface enp0s9 inet6 static
    address 2001:db8:20::22/64
    accept_ra 0
    gateway fe80::1

auto enp0s8
iface enp0s8 inet static
    address 10.30.0.22/24
    post-up ip route add 10.30.0.0/24 dev enp0s8 table 102
    post-up ip route add default via 10.30.0.1 dev enp0s8 table 102
    post-up ip rule add from 10.30.0.22 table 102
    mtu 9000
iface enp0s8 inet6 static
    address 2001:db8:30::22/64
    accept_ra 0
    post-up ip -6 route add 2001:db8:30::/64 dev enp0s8 table 102
    post-up ip -6 route add default via 2001:db8:30::1 dev enp0s8 table 102
    post-up ip -6 rule add from 2001:db8:30::22 table 102

allow-hotplug enp0s10
iface enp0s10 inet dhcp
    metric 1000
`)
	}
}

func TestNetworkManagerSetsUpEveryCard(t *testing.T) {
	t.Parallel()
	l, _ := withThreeCards(t)
	for _, body := range eitherWay("network-keyfiles") {
		folder := t.TempDir()
		_, _, through := run(t, strings.ReplaceAll(l.filled(body, nil), "/etc/NetworkManager", folder))
		check.True(t, "it goes on", through)
		check.Equal(t, "the second one", contents(t, folder, "system-connections/second.nmconnection"), `[connection]
id=second
type=ethernet
autoconnect-priority=1

[ethernet]
mac-address=52:54:00:4a:20:02
mtu=9000

[ipv4]
method=manual
address1=10.30.0.22/24
never-default=true
route1=0.0.0.0/0,10.30.0.1
route1_options=table=102
route2=10.30.0.0/24
route2_options=table=102
routing-rule1=priority 102 from 10.30.0.22/32 table 102

[ipv6]
method=manual
address1=2001:db8:30::22/64
never-default=true
route1=::/0,2001:db8:30::1
route1_options=table=102
route2=2001:db8:30::/64
route2_options=table=102
routing-rule1=priority 102 from 2001:db8:30::22/128 table 102
`)
		check.Equal(t, "the third one", contents(t, folder, "system-connections/third.nmconnection"), `[connection]
id=third
type=ethernet
autoconnect-priority=1

[ethernet]
mac-address=52:54:00:4a:20:03

[ipv4]
method=auto
route-metric=1000

[ipv6]
method=auto
route-metric=1000
`)
		all := check.Must[[]os.DirEntry](t)(os.ReadDir(filepath.Join(folder, "system-connections")))
		check.Equal(t, "how many there are", len(all), 2)
		for _, one := range all {
			info := check.Must[os.FileInfo](t)(one.Info())
			check.Equal(t, "who can read "+one.Name(), info.Mode().Perm(), os.FileMode(0o600))
		}
	}
	for _, name := range []string{"rhel-kickstart", "opensuse-agama"} {
		l.has(name, l.starter(name, nil), "second.nmconnection", "third.nmconnection", "10.20.0.22", "2001:db8:20::22/64")
	}
}

// networkIn is the part of an autoinstall file that netplan gets.
func networkIn(t *testing.T, text string) any {
	t.Helper()
	var file struct {
		Autoinstall struct{ Network any }
	}
	check.OK(t, yaml.Unmarshal([]byte(text), &file))
	return file.Autoinstall.Network
}

func TestUbuntuSetsUpEveryCard(t *testing.T) {
	t.Parallel()
	l, _ := withThreeCards(t)
	network := func() any { return networkIn(t, l.starter("ubuntu-autoinstall", nil)) }
	is := func(about, text string) {
		t.Helper()
		var want any
		check.OK(t, yaml.Unmarshal([]byte(text), &want))
		check.Equal(t, about, network(), want)
	}
	const others = `
  second:
    match: {macaddress: "52:54:00:4a:20:02"}
    mtu: 9000
    optional: true
    dhcp4: false
    accept-ra: false
    addresses: [10.30.0.22/24, "2001:db8:30::22/64"]
    routes:
      - {to: default, via: 10.30.0.1, table: 102}
      - {to: 10.30.0.0/24, scope: link, table: 102}
      - {to: default, via: "2001:db8:30::1", table: 102}
      - {to: "2001:db8:30::/64", scope: link, table: 102}
    routing-policy:
      - {from: 10.30.0.22, table: 102}
      - {from: "2001:db8:30::22", table: 102}
  third:
    match: {macaddress: "52:54:00:4a:20:03"}
    optional: true
    dhcp4: true
    dhcp-identifier: mac
    dhcp4-overrides: {route-metric: 1000}
`
	is("with an address of its own", `
version: 2
ethernets:
  first:
    match: {macaddress: "52:54:00:4a:20:01"}
    mtu: 9000
    dhcp4: false
    accept-ra: false
    addresses: [10.20.0.22/24, "2001:db8:20::22/64"]
    routes: [{to: default, via: 10.20.0.1}, {to: default, via: "fe80::1"}]
    nameservers: {addresses: [10.20.0.53, 10.20.0.54], search: [lab.example]}`+others)

	first := l.web01.Interfaces[0]
	check.OK(t, l.db.Model(&first).Updates(map[string]any{"fixed": false, "ipv6_address": models.IP{}}).Error)
	is("when it asks for one", `
version: 2
ethernets:
  first:
    match: {macaddress: "52:54:00:4a:20:01"}
    mtu: 9000
    dhcp4: true
    dhcp-identifier: mac`+others)

	// On the page of a file somebody can put in the same.
	formats := check.Must[*directives.Catalogue](t)(directives.Load(l.files)).Formats
	ubuntu := formats[slices.IndexFunc(formats, func(f *directives.Format) bool { return f.ID == models.FormatCloudInit })]
	const bare = "autoinstall:\n  version: 1\n"
	placed := check.Must[directives.Edit](t)(ubuntu.Place(bare, "network-static", nil)).Apply(bare)
	check.Equal(t, "what the page puts in", networkIn(t, l.filled(placed, nil)), network())

	// By itself, the installer would have the system keep an address whose lease is over.
	check.OK(t, l.db.Where("machine_id = ? AND id <> ?", l.web01.ID, first.ID).Delete(&models.Interface{}).Error)
	check.OK(t, l.db.Model(&models.Network{}).Where("name = ?", "Servers").UpdateColumn("mtu", 0).Error)
	is("when there is no other", `
version: 2
ethernets:
  first:
    match: {macaddress: "52:54:00:4a:20:01"}
    dhcp4: true
    dhcp-identifier: mac`)
}

func TestArchSetsUpEveryCard(t *testing.T) {
	t.Parallel()
	l, _ := withThreeCards(t)
	folder := t.TempDir()
	check.OK(t, os.MkdirAll(filepath.Join(folder, "etc/systemd/network"), 0o700))
	_, _, through := run(t, strings.ReplaceAll(between(t, l.starter("arch-install", nil), "/mnt/etc/fstab\n", "\narch-chroot"), "/mnt", folder))
	check.True(t, "it goes on", through)
	for name, want := range map[string]string{
		"first": `[Match]
MACAddress=52:54:00:4a:20:01

[Link]
MTUBytes=9000
RequiredForOnline=yes

[Network]
IPv6AcceptRA=no
Address=10.20.0.22/24
Gateway=10.20.0.1
Address=2001:db8:20::22/64
Gateway=fe80::1
DNS=10.20.0.53
DNS=10.20.0.54
Domains=lab.example
`,
		"second": `[Match]
MACAddress=52:54:00:4a:20:02

[Link]
MTUBytes=9000
RequiredForOnline=no

[Network]
IPv6AcceptRA=no
Address=10.30.0.22/24
Address=2001:db8:30::22/64

[Route]
Destination=10.30.0.0/24
Table=102

[Route]
Gateway=10.30.0.1
Table=102

[RoutingPolicyRule]
From=10.30.0.22
Table=102

[Route]
Destination=2001:db8:30::/64
Table=102

[Route]
Gateway=2001:db8:30::1
Table=102

[RoutingPolicyRule]
From=2001:db8:30::22
Table=102
`,
		"third": `[Match]
MACAddress=52:54:00:4a:20:03

[Link]
RequiredForOnline=no

[Network]
DHCP=yes

[DHCPv4]
RouteMetric=2048
`,
	} {
		check.Equal(t, "the "+name+" one", contents(t, folder, "etc/systemd/network/20-"+name+".network"), want)
	}
}

func TestAlpineSetsUpEveryCard(t *testing.T) {
	t.Parallel()
	l, found := withThreeCards(t)
	folder := t.TempDir()
	script := between(t, l.starter("alpine-install", nil), "\nname_of()", "\n# Quick")
	script = strings.NewReplacer("/etc/mactab", folder+"/mactab", "/sys/class/net", found, "/tmp/netboot-answers", folder+"/answers").Replace(script)
	said, _, through := run(t, "name_of()"+script+"\n. "+folder+"/answers\nprintf '%s' \"$INTERFACESOPTS\"\n")
	check.True(t, "it goes on", through)
	check.Equal(t, "what its cards are called from then on", contents(t, folder, "mactab"), "enp0s9 52:54:00:4a:20:01\nenp0s8 52:54:00:4a:20:02\nenp0s10 52:54:00:4a:20:03\n")
	check.Equal(t, "what the installed system has", said, `auto lo
iface lo inet loopback

auto enp0s9
iface enp0s9 inet static
	address 10.20.0.22/24
	mtu 9000
iface enp0s9 inet6 static
	address 2001:db8:20::22/64
	pre-up echo 0 > /proc/sys/net/ipv6/conf/enp0s9/accept_ra
	gateway 10.20.0.1
	gateway fe80::1

auto enp0s8
iface enp0s8 inet static
	address 10.30.0.22/24
	mtu 9000
iface enp0s8 inet6 static
	address 2001:db8:30::22/64
	pre-up echo 0 > /proc/sys/net/ipv6/conf/enp0s8/accept_ra
	post-up ip route add 10.30.0.0/24 dev enp0s8 table 102
	post-up ip route add default via 10.30.0.1 dev enp0s8 table 102
	post-up ip rule add from 10.30.0.22 table 102
	post-up ip -6 route add 2001:db8:30::/64 dev enp0s8 table 102
	post-up ip -6 route add default via 2001:db8:30::1 dev enp0s8 table 102
	post-up ip -6 rule add from 2001:db8:30::22 table 102

auto enp0s10
iface enp0s10 inet dhcp
	metric 1000
	peer-dns no
`)
}
