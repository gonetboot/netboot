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

package groups

import (
	"context"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
)

// Install has the machines of a group that install something do so when they next boot, over
// all that is on their disks. It says how many it asked, and which ones not.
func (s *Service) Install(ctx context.Context, id uint64) (asked int, not []installs.NotAsked, err error) {
	return s.ask(ctx, id, s.installs.Install)
}

// Start has the others start what they boot, once.
func (s *Service) Start(ctx context.Context, id uint64) (asked int, not []installs.NotAsked, err error) {
	return s.ask(ctx, id, s.installs.Start)
}

func (s *Service) ask(
	ctx context.Context, id uint64, ask func(context.Context, ...uint64) (int, []installs.NotAsked, error),
) (asked int, not []installs.NotAsked, err error) {
	tx := s.db.WithContext(ctx)
	group, err := find(tx, id)
	if err != nil {
		return 0, nil, err
	}
	if group.Paused {
		return 0, nil, apierr.Conflict("Network boot is off for %s, so nothing would happen. Switch it on first.", group.Name)
	}
	in, err := machinesOf(tx, id)
	if err != nil {
		return 0, nil, err
	}
	return ask(ctx, in...)
}

// OwnDisk has all machines of a group boot from their own disks. Those that install already
// go on.
func (s *Service) OwnDisk(ctx context.Context, id uint64) error {
	tx := s.db.WithContext(ctx)
	if _, err := find(tx, id); err != nil {
		return err
	}
	in, err := machinesOf(tx, id)
	if err != nil {
		return err
	}
	return s.installs.OwnDisk(ctx, in...)
}

func machinesOf(tx *gorm.DB, id uint64) ([]uint64, error) {
	var in []uint64
	err := tx.Model(&models.Machine{}).Where("group_id = ?", id).Pluck("id", &in).Error
	return in, err
}
