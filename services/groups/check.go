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
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/variables"
)

// check puts a group as it is kept, and says all that is wrong with it.
func check(tx *gorm.DB, g *models.Group) error {
	wrong := apierr.Fields{}
	g.Name = names.Clean(wrong, "name", g.Name)
	g.Description = names.Comment(wrong, "description", g.Description)
	g.Cmdline = variables.Cmdline(wrong, "cmdline", g.Cmdline)
	g.Variables = variables.Clean(wrong, "variables", g.Variables)
	if err := checkName(tx, wrong, g); err != nil {
		return err
	}
	if err := checkEntry(tx, wrong, g); err != nil {
		return err
	}
	var err error
	if g.Template, err = answers.Check(tx, wrong, g.TemplateID); err != nil {
		return err
	}
	return wrong.Err()
}

func checkName(tx *gorm.DB, wrong apierr.Fields, g *models.Group) error {
	var others []string
	if err := tx.Model(&models.Group{}).Where("id <> ?", g.ID).Pluck("name", &others).Error; err != nil {
		return err
	}
	for _, other := range others {
		if strings.EqualFold(other, g.Name) {
			wrong.Add("name", "There is a group called %s already.", other)
		}
	}
	return nil
}

func checkEntry(tx *gorm.DB, wrong apierr.Fields, g *models.Group) error {
	g.BootEntry = nil
	if g.BootEntryID == nil {
		return nil
	}
	var entry models.BootEntry
	if err := tx.Select("id", "name", "icon").Take(&entry, *g.BootEntryID).Error; err != nil {
		if db.IsNotFound(err) {
			wrong.Add("boot_entry_id", "This boot entry is not here.")
			return nil
		}
		return err
	}
	g.BootEntry = &entry
	return nil
}
