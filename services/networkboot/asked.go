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

// asked writes down that a machine was sent its bootloader. The machine has its answer by now.
func (s *Service) asked(ctx context.Context, card net.HardwareAddr, _ string) {
	s.note(ctx, card, true)
}

// noAddress says what to do about a machine that cannot boot because there is no address for it.
// One that nobody has added can be given one where those are that asked to boot.
func (s *Service) noAddress(ctx context.Context, card net.HardwareAddr) {
	s.boots.WarnContext(ctx, "a machine cannot boot without an address: give it one, or its network a range that has some left",
		"mac", card.String())
	s.note(ctx, card, false)
}

// note writes down that a machine asked to boot. One of ours has it on its page when it was sent
// its bootloader, and any other is among those that asked. All that comes of a failure is that
// nobody gets to see that it did.
func (s *Service) note(ctx context.Context, card net.HardwareAddr, sent bool) {
	mac, err := models.ParseMAC(card.String())
	if err != nil {
		return // This is no Ethernet, and machines are known by nothing else.
	}
	var machines []uint64
	err = s.o.DB.WithContext(ctx).Model(&models.Interface{}).Where("mac = ?", mac).Pluck("machine_id", &machines).Error
	switch {
	case err != nil:
	case len(machines) == 0:
		err = s.o.Strangers.Note(ctx, mac, models.IP{})
	case sent:
		err = s.o.Installs.Bootloader(ctx, machines[0])
	}
	if err != nil {
		s.boots.WarnContext(ctx, "could not write down that a machine asked to boot", "mac", mac, "error", err)
	}
}
