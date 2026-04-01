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
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

// NotAsked is a machine that was left as it is, and why.
type NotAsked struct {
	ID   uint64
	Name string
	Why  string
}

// Install has the machines of a group that install something do so when they next boot, over
// all that is on their disks. It says how many it asked, and which ones not.
func (s *Service) Install(ctx context.Context, id uint64) (asked int, not []NotAsked, err error) {
	return s.ask(ctx, id, true)
}

// Start has the others start what they boot, once. It leaves those alone that would install,
// so that no disk is lost when somebody has changed what they boot in the meantime.
func (s *Service) Start(ctx context.Context, id uint64) (asked int, not []NotAsked, err error) {
	return s.ask(ctx, id, false)
}

func (s *Service) ask(ctx context.Context, id uint64, install bool) (asked int, not []NotAsked, err error) {
	tx := s.db.WithContext(ctx)
	group, err := find(tx, id)
	if err != nil {
		return 0, nil, err
	}
	if group.Paused {
		return 0, nil, apierr.Conflict("Network boot is off for %s, so nothing would happen. Switch it on first.", group.Name)
	}
	in, err := machinesOf(tx.Preload("Group.BootEntry").Preload("BootEntry"), id)
	if err != nil {
		return 0, nil, err
	}
	var ids []uint64
	for _, machine := range in {
		if why := whyNot(machine.Boots(), install); why != "" {
			not = append(not, NotAsked{ID: machine.ID, Name: machine.Name, Why: why})
			continue
		}
		ids = append(ids, machine.ID)
	}
	if err := s.installs.Ask(ctx, ids...); err != nil {
		return 0, nil, err
	}
	return len(ids), not, nil
}

// whyNot says why a machine is not asked to install what it boots, or to start it.
func whyNot(entry *models.BootEntry, install bool) string {
	switch {
	case entry == nil:
		return "It has nothing to boot."
	case entry.Lacks() != nil:
		return entry.Name + " is not finished, and cannot be started."
	case install && !entry.Installs():
		return entry.Name + " only starts, and installs nothing."
	case !install && entry.Installs():
		return entry.Name + " would install, over all that is on its disk."
	}
	return ""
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
	ids := make([]uint64, len(in))
	for i, machine := range in {
		ids[i] = machine.ID
	}
	return s.installs.OwnDisk(ctx, ids...)
}

func machinesOf(tx *gorm.DB, id uint64) ([]models.Machine, error) {
	var in []models.Machine
	if err := tx.Where("group_id = ?", id).Find(&in).Error; err != nil {
		return nil, err
	}
	slices.SortFunc(in, func(a, b models.Machine) int { return names.Compare(a.Name, b.Name) })
	return in, nil
}
