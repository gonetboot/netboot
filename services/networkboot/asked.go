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

package networkboot

import (
	"context"
	"net"

	"github.com/gonetboot/netboot/models"
)

// asked writes down that a machine was sent its bootloader. One of ours has that on its page,
// and any other is among those that asked to boot. The machine has its answer by now, and all
// that comes of a failure is that nobody gets to see that it asked.
func (s *Service) asked(ctx context.Context, card net.HardwareAddr, _ string) {
	mac, err := models.ParseMAC(card.String())
	if err != nil {
		return // This is no Ethernet, and machines are known by nothing else.
	}
	var machines []uint64
	err = s.o.DB.WithContext(ctx).Model(&models.Interface{}).Where("mac = ?", mac).Pluck("machine_id", &machines).Error
	switch {
	case err != nil:
	case len(machines) > 0:
		err = s.o.Installs.Bootloader(ctx, machines[0])
	default:
		err = s.o.Strangers.Note(ctx, mac, models.IP{})
	}
	if err != nil {
		s.o.Log.WarnContext(ctx, "could not write down that a machine asked to boot", "mac", mac, "error", err)
	}
}

// noAddress says what to do about a machine that cannot boot because there is no address for it.
func (s *Service) noAddress(ctx context.Context, card net.HardwareAddr) {
	s.o.Log.WarnContext(ctx, "a machine cannot boot without an address: give it one, or its network a range that has some left",
		"mac", card.String())
}
