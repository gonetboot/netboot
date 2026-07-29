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

package plan_test

import (
	"maps"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// Whoever writes a template counts on each of these names, and on what kind of thing it is.
func TestATemplateIsToldAllThatThereIsToSay(t *testing.T) {
	t.Parallel()
	p := check.Must[*plan.Plan](t)(plan.New(testsupport.OpenDB(t)).Make(t.Context(), plan.For{Answers: &models.Template{}}))
	eth0 := map[string]any{
		"name": "eth0", "mac_address": "52:54:00:00:00:01", "dns_name": "", "vlan_tag": 0, "mtu": 0, "primary": true, "static": true,
		"ip_address": "192.0.2.10", "if_gateway": "192.0.2.1", "prefix": 24, "netmask": "255.255.255.0", "cidr": "192.0.2.10/24",
		"network": "192.0.2.0", "network_cidr": "192.0.2.0/24", "broadcast": "192.0.2.255",
		"ipv6_address": "", "ipv6_prefix": 0, "ipv6_gateway": "", "ipv6": nil,
		"ipv4": map[string]any{"address": "192.0.2.10", "cidr": "192.0.2.10/24", "network_cidr": "192.0.2.0/24", "gateway": "192.0.2.1"},
	}
	got, want := p.Values(), map[string]any{
		"name": "example", "display_name": "example", "hostname": "example", "domain": "example.com", "fqdn": "example.example.com",
		"comment": "", "stage": "testing", "group": nil, "arch": "x86_64",
		"boot_entry": map[string]any{"name": "Example", "slug": "example", "method": "linux", "arch": "x86_64"},
		"interfaces": map[string]any{"eth0": eth0}, "interface_names": []string{"eth0"}, "primary": eth0, "primary_interface": "eth0",
		"gateway": "192.0.2.1", "name_servers": []string{"192.0.2.53"},
		"debian_network_args": "netcfg/choose_interface=auto netcfg/hostname=example netcfg/get_domain=example.com netcfg/get_nameservers=192.0.2.53 " +
			"netcfg/no_default_route=true netcfg/disable_autoconfig=true netcfg/get_ipaddress=192.0.2.10 netcfg/get_netmask=255.255.255.0 " +
			"netcfg/get_gateway=192.0.2.1 netcfg/confirm_static=true",
		"disk": "", "disk_name": "", "disk_search": true, "disk_type": "auto", "disk_patterns": "nvme*n* sd* vd* xvd* mmcblk*", "partition_suffix": "",
		"filesystem": "xfs", "firmware": "uefi", "uefi": true, "variables": map[string]string{},
	}
	for name := range maps.Keys(want) {
		check.Equal(t, name, got[name], want[name])
	}
	check.Equal(t, "how many there are", len(got), len(want))
}

func values(t testing.TB, gdb *gorm.DB, name string, changes ...func(*models.Machine)) map[string]any {
	t.Helper()
	var entry models.BootEntry
	check.OK(t, gdb.FirstOrCreate(&entry, models.BootEntry{Name: "Debian 13", Slug: "debian-13"}).Error)
	return of(t, gdb, seed.Machine(t, gdb, name, append(changes, boots(&entry))...)).Values()
}

func set(variables map[string]string) func(*models.Machine) {
	return func(m *models.Machine) { m.Variables = variables }
}

func TestAMachineThatIsHardlySetUpSaysSoInEveryPlace(t *testing.T) {
	t.Parallel()
	got := values(t, testsupport.OpenDB(t), "Web 01")
	for name, want := range map[string]any{
		"name": "web-01", "display_name": "Web 01", "hostname": "web-01", "fqdn": "web-01", "domain": "", "gateway": "", "name_servers": []string{},
		"interfaces": map[string]any{}, "interface_names": []string{}, "primary": nil, "primary_interface": "",
		"debian_network_args": "netcfg/choose_interface=auto netcfg/hostname=web-01 netcfg/get_nameservers= netcfg/no_default_route=true",
	} {
		check.Equal(t, name, got[name], want)
	}
}

func TestAVariableIsAValueOfItsOwn(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	group := seed.Group(t, gdb, "Web servers")
	got := values(t, gdb, "web01", in(group), set(map[string]string{"packages": "htop", "filesystem": "ext4", "firmware": "bios"}))
	for name, want := range map[string]any{
		"packages": "htop", "filesystem": "ext4", "firmware": "bios", "uefi": false, "group": map[string]any{"name": "Web servers"},
		"variables": map[string]string{"packages": "htop", "filesystem": "ext4", "firmware": "bios"},
	} {
		check.Equal(t, name, got[name], want)
	}
	// One that was set to nothing says that it is as usual.
	got = values(t, gdb, "web02", set(map[string]string{"filesystem": "", "firmware": "", "disk_type": ""}))
	check.Equal(t, "what is usual", []any{got["filesystem"], got["firmware"], got["disk_type"]}, []any{"xfs", "uefi", "auto"})
}

func TestTheWholeNameOfAMachine(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	seed.Network(t, gdb, "Servers", "10.20.0.0/24", func(n *models.Network) { n.Domain = "example.net" })
	card := seed.On("eno1", "", "10.20.0.21")
	for name, is := range map[string]struct {
		fqdn, domain string
		change       func(*models.Machine)
	}{
		"web01":             {"web01.example.net", "example.net", func(*models.Machine) {}},
		"web02":             {"web02.lab.example.org", "lab.example.org", set(map[string]string{"domain": "lab.example.org"})},
		"web03":             {"web03", "", set(map[string]string{"domain": ""})},
		"web04.example.org": {"web04.example.org", "example.net", func(*models.Machine) {}},
		"web05":             {"db.example.org", "example.net", func(m *models.Machine) { m.Hostname = "db.example.org" }},
	} {
		check.OK(t, gdb.Exec("DELETE FROM interfaces").Error)
		got := values(t, gdb, name, card, is.change)
		check.Equal(t, name, []any{got["fqdn"], got["domain"]}, []any{is.fqdn, is.domain})
	}
}

func TestADiskIsNamedOrLookedForAndNeverGuessedAt(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	for name, is := range map[string]struct {
		disk, kind string
		want       []any // the disk, its name, whether to look for it, where, and what its partitions are called by
	}{
		"nothing": {"", "", []any{"", "", true, "nvme*n* sd* vd* xvd* mmcblk*", ""}},
		"nvme":    {"", "nvme", []any{"", "", true, "nvme*n*", ""}},
		"scsi":    {"", "scsi", []any{"", "", true, "sd*", ""}},
		"virtio":  {"", "virtio", []any{"", "", true, "vd*", ""}},
		"xen":     {"", "xen", []any{"", "", true, "xvd*", ""}},
		"emmc":    {"", "emmc", []any{"", "", true, "mmcblk*", ""}},
		"a disk":  {"/dev/sdb", "", []any{"/dev/sdb", "sdb", false, "nvme*n* sd* vd* xvd* mmcblk*", ""}},
		"another": {"/dev/nvme1n1", "", []any{"/dev/nvme1n1", "nvme1n1", false, "nvme*n* sd* vd* xvd* mmcblk*", "p"}},
		"by what it is": {
			"/dev/disk/by-id/nvme-Samsung_S123", "",
			[]any{"/dev/disk/by-id/nvme-Samsung_S123", "disk/by-id/nvme-Samsung_S123", false, "nvme*n* sd* vd* xvd* mmcblk*", "-part"},
		},
	} {
		got := values(t, gdb, name, set(map[string]string{"disk": is.disk, "disk_type": is.kind}))
		check.Equal(t, name, []any{got["disk"], got["disk_name"], got["disk_search"], got["disk_patterns"], got["partition_suffix"]}, is.want)
	}
}

// It sets up its network before it fetches its answer file, so it is told on its command line.
func TestDebianIsToldHowToReachItsAnswerFile(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	seed.Network(t, gdb, "Servers", "10.20.0.0/24", func(n *models.Network) {
		n.Gateway, n.NameServers, n.Domain = seed.IP("10.20.0.1"), []string{"10.20.0.53", "10.20.0.54"}, "example.net"
	})
	seed.Network(t, gdb, "Lab", "10.40.0.0/20", func(n *models.Network) { n.Gateway = seed.IP("10.40.0.1") })
	seed.Network(t, gdb, "Cut off", "10.60.0.0/24")
	fixed := func(m *models.Machine) { m.Interfaces[0].Fixed = true }

	// It would ask for a name server and for a way out where a network has none of them, with
	// nobody there to answer. So it is told of both, whatever there is.
	const always, noServer = "netcfg/choose_interface=auto netcfg/hostname=", " netcfg/get_nameservers= netcfg/no_default_route=true"
	const inServers = " netcfg/get_domain=example.net netcfg/get_nameservers=10.20.0.53 netcfg/no_default_route=true"
	for name, is := range map[string]struct {
		address string
		changes []func(*models.Machine)
		want    string
	}{
		"asks":     {"10.20.0.21", nil, inServers},
		"asks-lab": {"10.40.0.21", nil, noServer},
		"unknown":  {"10.99.0.21", []func(*models.Machine){fixed}, noServer},
		"fixed": {
			"10.20.0.22", []func(*models.Machine){fixed}, inServers + " netcfg/disable_autoconfig=true netcfg/get_ipaddress=10.20.0.22 " +
				"netcfg/get_netmask=255.255.255.0 netcfg/get_gateway=10.20.0.1 netcfg/confirm_static=true",
		},
		"fixed-lab": {
			"10.40.0.22", []func(*models.Machine){fixed}, noServer + " netcfg/disable_autoconfig=true netcfg/get_ipaddress=10.40.0.22 " +
				"netcfg/get_netmask=255.255.240.0 netcfg/get_gateway=10.40.0.1 netcfg/confirm_static=true",
		},
		"fixed-cut-off": {
			"10.60.0.22", []func(*models.Machine){fixed}, noServer + " netcfg/disable_autoconfig=true netcfg/get_ipaddress=10.60.0.22 " +
				"netcfg/get_netmask=255.255.255.0 netcfg/get_gateway=none netcfg/confirm_static=true",
		},
	} {
		got := values(t, gdb, name, append([]func(*models.Machine){seed.On("eno1", "", is.address)}, is.changes...)...)
		check.Equal(t, "one that "+name, got["debian_network_args"], any(always+name+is.want))
		check.True(t, "name servers are a list, also when there are none", got["name_servers"].([]string) != nil)
	}
}

func TestEveryCardIsWorkedOut(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	seed.Network(t, gdb, "Servers", "10.20.4.0/22", func(n *models.Network) { n.Gateway = seed.IP("10.20.4.1") })
	got := values(t, gdb, "web01", seed.On("eno1", "52:54:00:4a:10:01", ""), func(m *models.Machine) {
		m.Interfaces = append(m.Interfaces,
			models.Interface{
				Name: "eno2", Address: seed.IP("10.20.6.9"), DNSName: "web01-storage", VLAN: 40, MTU: 9000,
				IPv6Address: seed.IP("2001:db8::9"), IPv6Prefix: 64, IPv6Gateway: seed.IP("2001:db8::1"),
			},
			models.Interface{Name: "eno3", Address: seed.IP("10.99.0.9"), Fixed: true})
	})
	check.Equal(t, "the cards", got["interfaces"], map[string]any{
		"eno1": map[string]any{
			"name": "eno1", "mac_address": "52:54:00:4a:10:01", "dns_name": "", "vlan_tag": 0, "mtu": 0, "primary": true, "static": false,
			"ip_address": "", "if_gateway": "", "prefix": 0, "netmask": "", "cidr": "", "network": "", "network_cidr": "", "broadcast": "",
			"ipv6_address": "", "ipv6_prefix": 0, "ipv6_gateway": "", "ipv4": nil, "ipv6": nil,
		},
		"eno2": map[string]any{
			"name": "eno2", "mac_address": "", "dns_name": "web01-storage", "vlan_tag": 40, "mtu": 9000, "primary": false, "static": false,
			"ip_address": "10.20.6.9", "if_gateway": "10.20.4.1", "prefix": 22, "netmask": "255.255.252.0", "cidr": "10.20.6.9/22",
			"network": "10.20.4.0", "network_cidr": "10.20.4.0/22", "broadcast": "10.20.7.255",
			"ipv6_address": "2001:db8::9", "ipv6_prefix": 64, "ipv6_gateway": "2001:db8::1", "ipv4": nil,
			"ipv6": map[string]any{"address": "2001:db8::9", "cidr": "2001:db8::9/64", "network_cidr": "2001:db8::/64", "gateway": "2001:db8::1"},
		},
		"eno3": map[string]any{
			"name": "eno3", "mac_address": "", "dns_name": "", "vlan_tag": 0, "mtu": 0, "primary": false, "static": true,
			"ip_address": "10.99.0.9", "if_gateway": "", "prefix": 0, "netmask": "", "cidr": "", "network": "", "network_cidr": "", "broadcast": "",
			"ipv6_address": "", "ipv6_prefix": 0, "ipv6_gateway": "", "ipv4": nil, "ipv6": nil,
		},
	})
}
