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

// Package networks is the networks that machines are on, and who has which address there.
package networks

import (
	"net/netip"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/networks"
)

// Handler answers for them.
type Handler struct{ networks *networks.Service }

// NewHandler makes one.
func NewHandler(service *networks.Service) *Handler { return &Handler{networks: service} }

type network struct {
	ID          uint64        `json:"id"`
	Name        string        `json:"name"`
	Comment     string        `json:"comment"`
	Subnet      models.Subnet `json:"subnet"`
	Gateway     models.IP     `json:"gateway"`
	NameServers []string      `json:"name_servers"`
	Domain      string        `json:"domain"`
	MTU         int           `json:"mtu"` // 0 where machines are told none

	// What is given out here, both of them included, and nothing where none is.
	RangeFrom models.IP `json:"range_from"`
	RangeTo   models.IP `json:"range_to"`
}

func toNetwork(row *models.Network) network {
	return network{
		ID: row.ID, Name: row.Name, Comment: row.Comment, Subnet: row.Subnet, Gateway: row.Gateway,
		NameServers: append([]string{}, row.NameServers...), Domain: row.Domain, MTU: row.MTU,
		RangeFrom: row.RangeFrom, RangeTo: row.RangeTo,
	}
}

// address is one that is in use, and what for.
type address struct {
	Address   netip.Addr    `json:"address"`
	Kind      networks.Kind `json:"kind"`
	MachineID *uint64       `json:"machine_id"`
}

func toAddress(row *networks.Address) address {
	return address{Address: row.Address, Kind: row.Kind, MachineID: orNone(row.MachineID)}
}

func orNone(id uint64) *uint64 {
	if id == 0 {
		return nil
	}
	return &id
}
