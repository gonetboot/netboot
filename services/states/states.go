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

// Package states says how machines are doing: which are installing and how far each has come,
// which stopped, and which could not start at all.
//
// Nothing of it is kept. It follows from what a machine is set to boot, what it is told when
// it next asks, and how its last install went, and is worked out from those each time. So no
// page can say something else about a machine than another one does.
package states

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/variables"
)

// State is how a machine is doing, in a word.
type State string

// The states.
const (
	Nothing    State = "nothing"     // neither it nor its group says what it boots
	Ready      State = "ready"       // it installs or starts something when it next boots
	CannotBoot State = "cannot_boot" // it would, but what it is set to boot is not finished
	Booting    State = "booting"     // it has its boot script, and not asked for its answer file
	Installing State = "installing"
	Silent     State = "silent" // it was booting or installing, and nothing has been heard for long
	Stopped    State = "stopped"
	Installed  State = "installed"
	OwnDisk    State = "own_disk" // it boots from its own disk, and nothing was installed on it from here
)

// States is every one of them.
var States = []State{Nothing, Ready, CannotBoot, Booting, Installing, Silent, Stopped, Installed, OwnDisk}

// NeedsSomebody reports whether nothing more comes of a machine until somebody looks after it.
func (s State) NeedsSomebody() bool { return s == CannotBoot || s == Silent || s == Stopped }

// SilentAfter is how long an install may go on before something must have happened to it. The
// slowest that was ever seen took a quarter of it.
const SilentAfter = 2 * time.Hour

// AsksWithin is how long a machine may take from its boot script to its answer file. Most ask
// for that within half a minute, and one that loads a whole system first within a few.
const AsksWithin = 15 * time.Minute

// Machine is what every page shows of a machine.
type Machine struct {
	ID      uint64  `json:"id"`
	Name    string  `json:"name"`
	GroupID *uint64 `json:"group_id"`

	// BootEntryID is what it boots, by its own choice or its group's. Icon and System are that
	// entry's picture and name.
	BootEntryID *uint64 `json:"boot_entry_id"`
	Icon        string  `json:"icon"`
	System      string  `json:"system"`
	// Installs is whether it installs that by itself, and does not only start it. Template is the
	// answer file that has it do so. UsualMinutes is about how long that takes here, if any install
	// of it has ended.
	Installs     bool      `json:"installs"`
	Template     *Template `json:"template"`
	UsualMinutes *int      `json:"usual_minutes"`

	State State `json:"state"`
	// At is when it began to install, or when that ended.
	At *time.Time `json:"at"`
	// Percent is how far an install has come, as far as that can be told from the time it has
	// taken. MinutesLeft is nothing when no install of this has ended here yet, and when this
	// one takes longer than they did.
	Percent     int  `json:"percent"`
	MinutesLeft *int `json:"minutes_left"`

	// Lacks is what its boot entry has not, when it cannot boot. Reason is why it cannot when the
	// entry lacks nothing, and what the installer said when it stopped. One that is silent has a
	// reason only when its installer never asked for its answers, and so has installed nothing.
	Lacks  []string `json:"lacks"`
	Reason string   `json:"reason"`

	// LastInstall is what its last install is of, which it may not boot any more. InstalledAt
	// is when an install of it last ended well.
	LastInstall string     `json:"last_install"`
	InstalledAt *time.Time `json:"installed_at"`
}

// Template is an answer file, and who has chosen it for a machine.
type Template struct {
	ID     uint64           `json:"id"`
	Name   string           `json:"name"`
	Format models.Format    `json:"format"`
	From   variables.Source `json:"from"`
	// Wrong is why the installer cannot read it, if anything is known to be wrong with it.
	Wrong string `json:"wrong"`
}

func templateOf(chosen answers.Chosen) *Template {
	if !chosen.Installs() {
		return nil
	}
	file := &Template{ID: chosen.File.ID, Name: chosen.File.Name, Format: chosen.File.Format, From: chosen.From}
	if chosen.Wrong != nil {
		file.Wrong = apierr.Message(chosen.Wrong)
	}
	return file
}

// Service says it.
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

// New makes one.
func New(gdb *gorm.DB) *Service { return &Service{db: gdb, now: db.Now} }

// Fleet is every machine as it is at one moment.
type Fleet struct {
	Machines []Machine

	usual map[uint64]time.Duration
}

// Of is the machines that something is so of.
func (f *Fleet) Of(is func(*Machine) bool) []Machine {
	var some []Machine
	for i := range f.Machines {
		if is(&f.Machines[i]) {
			some = append(some, f.Machines[i])
		}
	}
	return some
}

// Usual is how long an install of a boot entry takes here, if any has ended.
func (f *Fleet) Usual(entryID uint64) (time.Duration, bool) {
	usual, known := f.usual[entryID]
	return usual, known
}

// Minutes is how long something takes in whole minutes, and nothing where nobody knows.
func Minutes(takes time.Duration) *int {
	if takes <= 0 {
		return nil
	}
	return new(max(1, int(math.Round(takes.Minutes()))))
}

// All is every machine, by name.
func (s *Service) All(ctx context.Context) (*Fleet, error) {
	tx := s.db.WithContext(ctx)
	machines, err := withWhatTheyBoot(tx)
	if err != nil {
		return nil, err
	}
	last, err := byID(tx.Where("id IN (?)", tx.Model(&models.Install{}).Select("MAX(id)").Where("machine_id IS NOT NULL").Group("machine_id")),
		func(i *models.Install) uint64 { return *i.MachineID })
	if err != nil {
		return nil, err
	}
	well, err := s.lastWell(tx)
	if err != nil {
		return nil, err
	}

	fleet := &Fleet{Machines: make([]Machine, len(machines))}
	if fleet.usual, err = s.usual(tx); err != nil {
		return nil, err
	}
	for i := range machines {
		row := &machines[i]
		m := &fleet.Machines[i]
		*m = Machine{ID: row.ID, Name: row.Name, GroupID: row.GroupID, Lacks: []string{}}
		if at, ok := well[row.ID]; ok {
			m.InstalledAt = &at
		}
		boots := row.Boots()
		m.Template = templateOf(answers.For(row, boots))
		m.Installs = m.Template != nil
		if boots != nil {
			m.BootEntryID, m.Icon, m.System, m.UsualMinutes = &boots.ID, boots.Icon, boots.Name, Minutes(fleet.usual[boots.ID])
		}
		install := last[row.ID]
		if install != nil {
			m.LastInstall = install.System
		}
		s.judge(m, row.Asked(), boots, install, fleet.usual)
	}
	slices.SortFunc(fleet.Machines, func(a, b Machine) int { return names.Compare(a.Name, b.Name) })
	return fleet, nil
}

// withWhatTheyBoot is every machine, with no more of its group, of what either of them boots and of
// their answer files than it takes to say how it is doing. That is read once for all of them.
func withWhatTheyBoot(tx *gorm.DB) ([]models.Machine, error) {
	files, err := byID(answers.Brief(tx), func(t *models.Template) uint64 { return t.ID })
	if err != nil {
		return nil, err
	}
	// A script can be long, and mostly it is enough to know that there is one.
	entries, err := byID(
		tx.Select("id", "name", "icon", "arch", "method", "kernel", "cmdline", "files", "image", "template_id", answers.ScriptColumn),
		func(e *models.BootEntry) uint64 { return e.ID })
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		entry.Template = with(files, entry.TemplateID)
	}
	groups, err := byID(tx.Select("id", "boot_entry_id", "template_id", "cmdline", "paused"), func(g *models.Group) uint64 { return g.ID })
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		group.BootEntry, group.Template = with(entries, group.BootEntryID), with(files, group.TemplateID)
	}
	var machines []models.Machine
	err = tx.Select("id", "name", "group_id", "boot_entry_id", "template_id", "cmdline", "next_boot").Find(&machines).Error
	for i := range machines {
		m := &machines[i]
		m.Group, m.BootEntry, m.Template = with(groups, m.GroupID), with(entries, m.BootEntryID), with(files, m.TemplateID)
	}
	return machines, err
}

// with is the one of these that something names, if it names any.
func with[T any](all map[uint64]*T, id *uint64) *T {
	if id == nil {
		return nil
	}
	return all[*id]
}

// judge says how a machine is doing. asked is whether it is to boot what it is set to.
func (s *Service) judge(m *Machine, asked bool, entry *models.BootEntry, last *models.Install, usual map[uint64]time.Duration) {
	switch {
	case last != nil && last.Outcome == models.OutcomeNone:
		s.follow(m, last, usual)
	case entry == nil:
		m.State = Nothing
	case asked:
		m.State = Ready
		if lacks := entry.Lacks(); lacks != nil {
			m.State, m.Lacks = CannotBoot, lacks
		} else if m.Template != nil && m.Template.Wrong != "" {
			m.State, m.Reason = CannotBoot, m.Template.Wrong
		}
	case last != nil && last.Outcome == models.OutcomeStopped:
		m.State, m.At, m.Reason = Stopped, last.EndedAt, last.Reason
	case last != nil && last.Outcome == models.OutcomeFinished:
		m.State, m.At = Installed, ended(last)
	default:
		m.State = OwnDisk
	}
}

// follow says how far an install has come.
func (s *Service) follow(m *Machine, install *models.Install, usual map[uint64]time.Duration) {
	m.State, m.At = Installing, &install.StartedAt
	taken, most := s.now().Sub(install.StartedAt), SilentAfter
	if install.AnsweredAt == nil {
		m.State, most = Booting, AsksWithin
	}
	if taken > most {
		if m.State == Booting {
			m.Reason = "It has not asked for its answer file."
		}
		m.State = Silent
	}

	var takes time.Duration
	if install.BootEntryID != nil {
		takes = usual[*install.BootEntryID]
	}
	m.Percent = percent(taken, takes)
	if left := takes - taken; left > 0 && m.State != Silent {
		minutes := int(math.Ceil(left.Minutes()))
		m.MinutesLeft = &minutes
	}
}

// percent is how much of an install is done. What says so is the clock and nothing else, so
// it is never all of it, and slows down when an install takes longer than it should. Without
// anything to go by it fills ever more slowly.
func percent(taken, takes time.Duration) int {
	const most, slowest = 96, 30 * time.Minute
	share := 1 - math.Exp(-taken.Minutes()/slowest.Minutes())
	if takes > 0 {
		share = min(taken.Minutes()/takes.Minutes(), 1)
	}
	return max(1, int(share*most))
}

// lastWell is when each machine was last installed.
func (s *Service) lastWell(tx *gorm.DB) (map[uint64]time.Time, error) {
	well, err := byID(tx.Select("machine_id", "started_at", "ended_at").
		Where("id IN (?)", tx.Model(&models.Install{}).Select("MAX(id)").
			Where("machine_id IS NOT NULL AND outcome = ?", models.OutcomeFinished).Group("machine_id")),
		func(i *models.Install) uint64 { return *i.MachineID })
	if err != nil {
		return nil, err
	}
	at := make(map[uint64]time.Time, len(well))
	for id, install := range well {
		at[id] = *ended(install)
	}
	return at, nil
}

// ended is when an install ended. Of one that never said so, but somebody else did, the best
// that is known is when it began.
func ended(install *models.Install) *time.Time { return cmp.Or(install.EndedAt, &install.StartedAt) }

// How many installs are looked at to say how long the next one takes: enough that one slow
// machine does not count for much, and few enough that a change shows soon.
const (
	lookedAt    = 10
	lookedAtAll = 1000
)

// usual is how long an install of each boot entry takes here, which is what the one in the
// middle of its last ones took.
func (s *Service) usual(tx *gorm.DB) (map[uint64]time.Duration, error) {
	var ended []models.Install
	err := tx.Select("boot_entry_id", "started_at", "ended_at").
		Where("outcome = ? AND boot_entry_id IS NOT NULL AND ended_at IS NOT NULL", models.OutcomeFinished).
		Order("id DESC").Limit(lookedAtAll).Find(&ended).Error
	if err != nil {
		return nil, err
	}
	took := map[uint64][]time.Duration{}
	for _, install := range ended {
		if id := *install.BootEntryID; len(took[id]) < lookedAt {
			took[id] = append(took[id], install.Took())
		}
	}
	usual := make(map[uint64]time.Duration, len(took))
	for id, all := range took {
		slices.Sort(all)
		usual[id] = all[len(all)/2]
	}
	return usual, nil
}

func byID[T any](tx *gorm.DB, id func(*T) uint64) (map[uint64]*T, error) {
	var rows []T
	if err := tx.Find(&rows).Error; err != nil {
		return nil, err
	}
	all := make(map[uint64]*T, len(rows))
	for i := range rows {
		all[id(&rows[i])] = &rows[i]
	}
	return all, nil
}
