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

package networks

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

const (
	// A network that is smaller has no room for a machine, and one that is larger was mistyped.
	smallest = 30
	largest  = 8

	// SmallestMTU and LargestMTU are what an IPv4 packet can be, from what every network has to
	// take to the longest there is.
	SmallestMTU = 68
	LargestMTU  = 65535
)

// check is a network made of what somebody wrote, if there can be such a one beside the others.
// was is the one that it takes the place of, and nothing where it is new.
func check(tx *gorm.DB, was *models.Network, want NewNetwork) (*models.Network, error) {
	wrong := apierr.Fields{}
	row := read(wrong, want)
	if was != nil {
		row.ID, row.CreatedAt = was.ID, was.CreatedAt
	}

	var others []models.Network
	if err := tx.Select("name", "subnet").Where("id <> ?", row.ID).Order("id").Find(&others).Error; err != nil {
		return nil, err
	}
	for _, other := range others {
		if strings.EqualFold(other.Name, row.Name) {
			wrong.Add("name", "There is a network called %s already.", other.Name)
		}
		if other.Subnet.Overlaps(row.Subnet.Prefix) {
			wrong.Add("subnet", "This overlaps %s, which is %s. No address can be on two networks.", other.Name, other.Subnet)
		}
	}

	if was != nil && row.Subnet.IsValid() && row.Subnet != was.Subnet {
		left, err := machinesOf(tx, func(addr netip.Addr) bool {
			return was.Subnet.Contains(addr) && !row.Subnet.Contains(addr)
		})
		if err != nil {
			return nil, err
		}
		if len(left) > 0 {
			wrong.Add("subnet", "This would leave %s off the network. The addresses of its machines have to stay on it.", names.Some(left))
		}
	}
	if row.Subnet.IsValid() && (was == nil || row.Subnet != was.Subnet) {
		if err := checkEnds(tx, wrong, row.Subnet); err != nil {
			return nil, err
		}
	}
	return row, wrong.Err()
}

// checkEnds refuses a network around a machine that has one of the two addresses of it that nobody
// can have. As long as no network here holds an address, a machine can have any.
func checkEnds(tx *gorm.DB, wrong apierr.Fields, subnet models.Subnet) error {
	all, err := cards(tx)
	if err != nil {
		return err
	}
	first, last := ends(subnet)
	for _, end := range []struct {
		addr netip.Addr
		is   string
	}{{first, "network"}, {last, "broadcast"}} {
		at := slices.IndexFunc(all, func(card Card) bool { return card.Address.Addr == end.addr })
		if at >= 0 {
			wrong.Add("subnet", "%s has %s, which would be the %s address. Give it another one first, or write a larger network.",
				all[at].Machine, end.addr, end.is)
		}
	}
	return nil
}

// read makes a network of what somebody wrote, and says what is wrong with each part of it.
func read(wrong apierr.Fields, want NewNetwork) *models.Network {
	row := &models.Network{
		Name:        names.Clean(wrong, "name", want.Name),
		Comment:     names.Comment(wrong, "comment", want.Comment),
		Subnet:      readSubnet(wrong, want.Subnet),
		NameServers: readServers(wrong, want.NameServers),
		Domain:      readDomain(wrong, want.Domain),
		MTU:         want.MTU,
	}
	if row.MTU != 0 && (row.MTU < SmallestMTU || row.MTU > LargestMTU) {
		wrong.Add("mtu", "An MTU is from %d to %d. Without one, machines are told none.", SmallestMTU, LargestMTU)
	}
	row.Gateway = readHost(wrong, "gateway", want.Gateway, row.Subnet)
	row.RangeFrom = readHost(wrong, "range_from", want.RangeFrom, row.Subnet)
	row.RangeTo = readHost(wrong, "range_to", want.RangeTo, row.Subnet)
	switch {
	case !row.RangeFrom.IsValid() && !row.RangeTo.IsValid():
	case !row.RangeFrom.IsValid():
		wrong.Add("range_from", "Say where they begin as well.")
	case !row.RangeTo.IsValid():
		wrong.Add("range_to", "Say where they end as well.")
	case row.RangeTo.Less(row.RangeFrom.Addr):
		wrong.Add("range_to", "This comes before %s, where they begin.", row.RangeFrom)
	case row.InRange(row.Gateway.Addr):
		wrong.Add("range_from", "The gateway, %s, is among these. Begin after it, or end before it.", row.Gateway)
	}
	return row
}

func readSubnet(wrong apierr.Fields, text string) models.Subnet {
	text = strings.TrimSpace(text)
	prefix, err := netip.ParsePrefix(text)
	switch {
	case text == "":
		wrong.Add("subnet", "It needs its addresses, such as 10.20.0.0/24.")
	case err != nil:
		wrong.Add("subnet", "Write the first address and the size of the whole, such as 10.20.0.0/24.")
	case !prefix.Addr().Is4():
		wrong.Add("subnet", "A network is one of IPv4 here, such as 10.20.0.0/24.")
	case prefix.Bits() < largest || prefix.Bits() > smallest:
		wrong.Add("subnet", "A network can be from a /%d to a /%d, and this is a /%d.", largest, smallest, prefix.Bits())
	default:
		return models.Subnet{Prefix: prefix.Masked()}
	}
	return models.Subnet{}
}

// readHost reads an address that a machine on a network could have. While nobody knows which
// network that is, any will do: what is wrong with the network is what has to be said.
func readHost(wrong apierr.Fields, field, text string, subnet models.Subnet) models.IP {
	if strings.TrimSpace(text) == "" {
		return models.IP{}
	}
	addr, err := models.ParseIP(text)
	if err != nil {
		wrong.Add(field, "This is not an address, such as 10.20.0.1.")
		return models.IP{}
	}
	if subnet.IsValid() {
		if why := Misplaced(subnet, addr.Addr); why != "" {
			wrong.Add(field, "%s", why)
			return models.IP{}
		}
	}
	return addr
}

// Misplaced says why an address can be nobody’s on a network, and nothing of one that can.
func Misplaced(subnet models.Subnet, addr netip.Addr) string {
	if hasPlace(subnet, addr) {
		return ""
	}
	first, last := hosts(subnet)
	return fmt.Sprintf("On %s this can be an address from %s to %s.", subnet, first, last)
}

// ends is the first and the last address of a network, which are nobody’s. The first stands for
// the network itself, and what is sent to the last one goes to everybody on it.
func ends(subnet models.Subnet) (first, last netip.Addr) {
	whole := subnet.Addr().As4()
	size := uint32(1) << (32 - subnet.Bits())
	binary.BigEndian.PutUint32(whole[:], binary.BigEndian.Uint32(whole[:])+size-1)
	return subnet.Addr(), netip.AddrFrom4(whole)
}

// hosts is the first and the last address between them, which can be somebody’s.
func hosts(subnet models.Subnet) (first, last netip.Addr) {
	first, last = ends(subnet)
	return first.Next(), last.Prev()
}

// hasPlace reports whether an address can be somebody’s on a network.
func hasPlace(subnet models.Subnet, addr netip.Addr) bool {
	first, last := hosts(subnet)
	return !addr.Less(first) && !last.Less(addr)
}

func readServers(wrong apierr.Fields, texts []string) []string {
	servers := []string{}
	for _, text := range texts {
		if text = strings.TrimSpace(text); text == "" {
			continue
		}
		addr, err := models.ParseIP(text)
		if err != nil {
			wrong.Add("name_servers", "“%s” is not an address. A name server is who machines ask for them, so they have to know its own.", text)
			continue
		}
		servers = append(servers, addr.String())
	}
	return servers
}

func readDomain(wrong apierr.Fields, text string) string {
	domain := strings.TrimSpace(text)
	if domain != "" && !names.IsHostname(domain) {
		wrong.Add("domain", "This is not a domain, such as example.net.")
	}
	return domain
}
