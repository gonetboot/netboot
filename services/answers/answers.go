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

// Package answers says which file answers the installer of a machine, and who has chosen that.
//
// A boot entry has one for all that boot it, a group can have another one for its machines, and
// a machine one for itself. The nearest to the machine counts, as it does for all that can be
// said in several places here.
//
// Not everything that boots makes something of an answer file, and an installer reads only its
// own kind. So what a group has does nothing to a machine in it that is set to a memory test, and
// one that is set to another system keeps the answers for that. But what is said for a machine
// itself is meant, and so is what a group has beside its own boot entry. Such a file is never
// replaced by another one where the installer cannot read it: the machine does not boot then, and
// says why.
package answers

import (
	"regexp"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/variables"
)

// Chosen is the answer file that a machine gets.
type Chosen struct {
	// File is nil for a machine that only starts what it boots. That may well stop and ask.
	File *models.Template
	From variables.Source
	// Wrong is why the installer cannot read it, where that is known.
	Wrong error
}

// Installs reports whether a machine that gets this installs by itself, over all that is on its
// disk, and says when it is done.
func (c Chosen) Installs() bool { return c.File != nil }

// For is what a machine gets for something that it boots. The machine has to have been read With
// what this goes by, and the boot entry with its own answer file.
func For(m *models.Machine, boots *models.BootEntry) Chosen {
	if boots == nil {
		return Chosen{}
	}
	told := []string{boots.Cmdline, boots.Script}
	if boots.Method == models.MethodLinux {
		if told = append(told, m.Cmdline); m.Group != nil {
			told = append(told, m.Group.Cmdline)
		}
	}
	reads, takes := reads(boots, strings.Join(told, "\n"))
	if !takes {
		return Chosen{}
	}

	chosen := Chosen{File: boots.Template, From: variables.FromBootEntry}
	if g := m.Group; g != nil && g.Template != nil {
		if its := g.BootEntryID != nil && *g.BootEntryID == boots.ID; its || fits(g.Template.Format, reads) {
			chosen = Chosen{File: g.Template, From: variables.FromGroup}
		}
	}
	if m.Template != nil {
		chosen = Chosen{File: m.Template, From: variables.FromMachine}
	}
	if chosen.File == nil {
		return Chosen{}
	}
	if is := chosen.File.Format; !fits(is, reads) && reads != models.FormatOther {
		chosen.Wrong = apierr.Invalid("%s is %s, and %s reads %s.", chosen.File.Name, kinds[is], boots.Name, kinds[reads])
	}
	return chosen
}

// fits reports whether an installer can read a file. Nobody knows that of all of them: a file can
// be in a format that has no name here, and so can what an installer reads.
func fits(is, reads models.Format) bool {
	return is == reads || is == models.FormatOther || reads == ""
}

// kinds is what a file of each format is called in a sentence.
var kinds = map[models.Format]string{
	models.FormatPreseed: "a preseed file", models.FormatKickstart: "a Kickstart file", models.FormatCloudInit: "a cloud-init file",
	models.FormatAutoYaST: "an AutoYaST file", models.FormatUnattend: "an unattend.xml", models.FormatIgnition: "an Ignition file",
}

// address is what the address of an answer file is called in all that is filled in for a machine.
const address = "autoinstall_url"

// Reads says whether an answer file gets to the installer of a boot entry, and which format that
// reads. The format is empty where nobody can say.
func Reads(e *models.BootEntry) (format models.Format, takes bool) {
	return reads(e, e.Cmdline+"\n"+e.Script)
}

// reads goes by the word that hands the address over, which each installer has its own of, and
// otherwise by the file that the entry comes with.
func reads(e *models.BootEntry, told string) (format models.Format, takes bool) {
	if e.Method == models.MethodWindows {
		return models.FormatUnattend, true
	}
	for _, hands := range handsOver.FindAllStringSubmatch(told, -1) {
		if format := words[hands[1]]; format != "" {
			return format, true
		}
	}
	if e.Template != nil {
		return e.Template.Format, true
	}
	return "", strings.Contains(told, address)
}

// handsOver is a word of a kernel command line that has the address in it, such as
// ds=nocloud-net;s={{ autoinstall_url }}/.
var handsOver = regexp.MustCompile(`([\w./-]+)=[^\s{]*\{\{[^{}]*\b` + address + `\b`)

// words is those that say what comes after them.
var words = map[string]models.Format{
	"url": models.FormatPreseed, "preseed/url": models.FormatPreseed,
	"ks": models.FormatKickstart, "inst.ks": models.FormatKickstart,
	"ds": models.FormatCloudInit, "cloud-config-url": models.FormatCloudInit,
	"autoyast": models.FormatAutoYaST, "autoyast2": models.FormatAutoYaST,
	"ignition.config.url": models.FormatIgnition, "coreos.inst.ignition_url": models.FormatIgnition,
}

// ScriptColumn is what a query takes of the script of a boot entry that goes by no more of it than
// this does, and than whether there is one. A script can be long.
const ScriptColumn = "CASE WHEN script LIKE '%" + address + "%' THEN script ELSE SUBSTR(script, 1, 1) END AS script"

// With has a query for machines bring along what they boot, and all else that this goes by.
func With(tx *gorm.DB) *gorm.DB {
	return tx.Preload("Group.BootEntry.Template", Brief).Preload("Group.Template", Brief).
		Preload("BootEntry.Template", Brief).Preload("Template", Brief)
}

// Check is the file that something is to have, by its ID. What names one that is not here is said to
// be wrong.
func Check(tx *gorm.DB, wrong apierr.Fields, id *uint64) (*models.Template, error) {
	if id == nil {
		return nil, nil
	}
	var file models.Template
	if err := Brief(tx).Take(&file, *id).Error; err != nil {
		if db.IsNotFound(err) {
			wrong.Add("template_id", "This answer file is not here.")
			return nil, nil
		}
		return nil, err
	}
	return &file, nil
}

// Brief has a query bring no more of an answer file than what it is called and its format. The
// rest of it can be long.
func Brief(tx *gorm.DB) *gorm.DB { return tx.Select("id", "name", "format") }
