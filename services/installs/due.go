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

package installs

import (
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
)

// Due is the machines that will install something over all that is on their disks when they next
// ask what to boot. Each comes with its interfaces, and with what it boots.
func Due(tx *gorm.DB) ([]models.Machine, error) {
	var asked []models.Machine
	err := tx.Preload("Group.BootEntry").Preload("BootEntry").Preload("Interfaces").
		Where("next_boot = ?", models.BootSystem).Order("id").Find(&asked).Error
	if err != nil {
		return nil, err
	}
	var newest []models.Install
	ids := tx.Model(&models.Install{}).Select("MAX(id)").Where("machine_id IS NOT NULL").Group("machine_id")
	if err := tx.Where("id IN (?)", ids).Find(&newest).Error; err != nil {
		return nil, err
	}
	last := make(map[uint64]*models.Install, len(newest))
	for i := range newest {
		last[*newest[i].MachineID] = &newest[i]
	}

	var due []models.Machine
	for _, machine := range asked {
		one := &subject{Machine: machine, entry: machine.Boots(), last: last[machine.ID]}
		what, _, err := one.next(tx)
		if err != nil {
			return nil, err
		}
		if what == system && one.entry.Installs() {
			due = append(due, machine)
		}
	}
	return due, nil
}
