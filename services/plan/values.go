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

package plan

import (
	"cmp"
	"encoding/binary"
	"net"
	"net/netip"
	"strings"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

// Values is what templates are told of the machine, by the names that variables.Filled has. A
// template should have nothing to work out, so it is given the netmask and the prefix, and
// each of them to print as it is. What there is none of is there as well, and empty.
func (p *Plan) Values() map[string]any {
	m := p.Machine
	values := map[string]any{
		"name":         names.Slug(m.Name),
		"display_name": m.Name,
		"hostname":     names.Hostname(&m),
		"comment":      m.Comment,
		"stage":        string(m.Stage),
		"group":        nil,
		"arch":         string(p.Entry.Arch),
		"boot_entry": map[string]any{
			"name": p.Entry.Name, "slug": p.Entry.Slug, "method": string(p.Entry.Method), "arch": string(p.Entry.Arch),
		},
	}
	if m.Group != nil {
		values["group"] = map[string]any{"name": m.Group.Name}
	}

	said := make(map[string]string, len(p.Variables))
	for name, variable := range p.Variables {
		said[name], values[name] = variable.Value, variable.Value
	}
	values["variables"] = said

	p.network(values)
	disk(values)
	usual(values, "filesystem", "xfs")
	values["uefi"] = usual(values, "firmware", "uefi") == "uefi"
	return values
}

// usual is a value that somebody has set, or what it is when nobody has. One that was set to
// nothing is as good as none.
func usual(values map[string]any, name, otherwise string) string {
	if set, _ := values[name].(string); set != "" {
		return set
	}
	values[name] = otherwise
	return otherwise
}

// network is the cards, and what goes for the machine as a whole because of its primary one.
func (p *Plan) network(values map[string]any) {
	order, cards := make([]string, len(p.Cards)), make(map[string]any, len(p.Cards))
	for i, card := range p.Cards {
		order[i], cards[card.Name] = card.Name, card.values()
	}
	values["interface_names"], values["interfaces"] = order, cards
	values["primary"], values["primary_interface"] = nil, ""
	values["gateway"], values["name_servers"] = "", []string{}

	domain, set := values["domain"].(string) // which can be set to none
	if primary := p.Primary(); primary != nil {
		values["primary"], values["primary_interface"] = cards[primary.Name], primary.Name
		values["gateway"] = primary.Gateway.String()
		if on := primary.Network; on != nil {
			values["name_servers"] = append([]string{}, on.NameServers...)
			if !set {
				domain = on.Domain
			}
		}
	}
	values["domain"] = domain
	hostname, _ := values["hostname"].(string)
	values["fqdn"] = hostname
	if domain != "" && !strings.Contains(hostname, ".") {
		values["fqdn"] = hostname + "." + domain
	}
	values["debian_network_args"] = p.debian(hostname, domain)
}

// values is one card. An address without a network has no netmask that anybody knows of.
func (c Card) values() map[string]any {
	values := map[string]any{
		"name": c.Name, "mac_address": string(c.MAC), "dns_name": c.DNSName, "vlan_tag": c.VLAN, "mtu": c.MTU,
		"primary": c.Primary, "static": c.Fixed,
		"ip_address": c.Address.String(), "if_gateway": c.Gateway.String(),
		"prefix": 0, "netmask": "", "cidr": "", "network": "", "network_cidr": "", "broadcast": "",
		"ipv6_address": c.IPv6Address.String(), "ipv6_prefix": c.IPv6Prefix, "ipv6_gateway": c.IPv6Gateway.String(),
		"ipv4": nil, "ipv6": nil,
	}
	if c.IPv6Address.IsValid() {
		values["ipv6"] = lasting(netip.PrefixFrom(c.IPv6Address.Addr, c.IPv6Prefix), c.IPv6Gateway)
	}
	if c.Network != nil {
		subnet := c.Network.Subnet.Masked()
		values["prefix"], values["netmask"] = subnet.Bits(), netmask(subnet)
		values["cidr"] = netip.PrefixFrom(c.Address.Addr, subnet.Bits()).String()
		values["network"], values["network_cidr"] = subnet.Addr().String(), subnet.String()
		values["broadcast"] = broadcast(subnet)
		if c.Fixed {
			values["ipv4"] = lasting(netip.PrefixFrom(c.Address.Addr, subnet.Bits()), c.Gateway)
		}
	}
	return values
}

// lasting is an address that the installed system is to have for good. An answer file can write
// one of either version of IP the same way, and there is none where the system asks for it.
func lasting(address netip.Prefix, gateway models.IP) map[string]any {
	return map[string]any{
		"address": address.Addr().String(), "cidr": address.String(), "network_cidr": address.Masked().String(), "gateway": gateway.String(),
	}
}

func netmask(subnet netip.Prefix) string { return net.IP(net.CIDRMask(subnet.Bits(), 32)).String() }

func broadcast(subnet netip.Prefix) string {
	last := subnet.Addr().As4()
	binary.BigEndian.PutUint32(last[:], binary.BigEndian.Uint32(last[:])|^uint32(0)>>subnet.Bits())
	return netip.AddrFrom4(last).String()
}

// debian is what its installer has to know before it can fetch an answer file, because it
// does that over the network that it is about to set up. Where a network has no name server or
// no way out, it would stop and ask about that, and nobody is there to answer. So it is told
// all of it beforehand. What it hears from a DHCP server goes before that. For a fixed address
// without a gateway it would take the first address of the network, unless it hears "none".
//
// Of the name servers it is told one: the kernel takes a blank for the end of an option.
func (p *Plan) debian(hostname, domain string) string {
	args := []string{"netcfg/choose_interface=auto", "netcfg/hostname=" + hostname}
	if domain != "" {
		args = append(args, "netcfg/get_domain="+domain)
	}
	server, card := "", p.Primary()
	if card != nil && card.Network != nil && len(card.Network.NameServers) > 0 {
		server = card.Network.NameServers[0]
	}
	args = append(args, "netcfg/get_nameservers="+server, "netcfg/no_default_route=true")
	if card == nil || !card.Fixed || card.Network == nil {
		return strings.Join(args, " ")
	}
	return strings.Join(append(args,
		"netcfg/disable_autoconfig=true",
		"netcfg/get_ipaddress="+card.Address.String(),
		"netcfg/get_netmask="+netmask(card.Network.Subnet.Prefix),
		"netcfg/get_gateway="+cmp.Or(card.Gateway.String(), "none"),
		"netcfg/confirm_static=true",
	), " ")
}

// disks is where the kernel has the disks of each kind, by the names it gives them.
var disks = map[string]string{
	"auto":   "nvme*n* sd* vd* xvd* mmcblk*",
	"nvme":   "nvme*n*",
	"scsi":   "sd*",
	"virtio": "vd*",
	"xen":    "xvd*",
	"emmc":   "mmcblk*",
}

// disk is which one to install onto, or where to look for it. One that nobody has named is
// not guessed at, because everything on it goes.
func disk(values map[string]any) {
	named := usual(values, "disk", "")
	values["disk_patterns"] = disks[usual(values, "disk_type", "auto")]
	values["disk_search"] = named == ""
	values["disk_name"] = strings.TrimPrefix(named, "/dev/")

	// The first partition of sda is sda1, of nvme0n1 it is nvme0n1p1, and what udev names by
	// something else has -part1.
	suffix := ""
	switch {
	case strings.HasPrefix(named, "/dev/disk/"):
		suffix = "-part"
	case named != "" && strings.Contains("0123456789", named[len(named)-1:]):
		suffix = "p"
	}
	values["partition_suffix"] = suffix
}
