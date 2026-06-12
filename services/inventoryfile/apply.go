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

package inventoryfile

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/machines"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/templates"
)

// Options is how a file is applied.
type Options struct {
	// DryRun only says what would change.
	DryRun bool
	// Prune removes what is here and not in the file, of the kinds that the file has at all.
	Prune bool
	// Install lets machines install for what is in the file, over all that is on their disks. One
	// that the file adds boots what it is set to then. Without it that one goes to its own disk,
	// and a file that would have another one install is refused.
	Install bool
}

// WouldInstall is the machines that would install the next time they boot because of a file, and
// nobody said that they may.
type WouldInstall []string

func (w WouldInstall) Error() string {
	if len(w) == 1 {
		return w[0] + " would install the next time it boots, which wipes its disk"
	}
	return listed(w) + " would install the next time they boot, which wipes their disks"
}

// errDryRun has all be undone that has been tried.
var errDryRun = errors.New("nothing is to be changed")

// Apply has what is here be what a file says, all of it or nothing. What is wrong with the file
// is Problems. With a WouldInstall there is a report as well, of what would have led to it.
//
// What a machine boots next is no part of a file, because the server changes that after each
// install. So a machine that is here goes on as it was.
func (s *Service) Apply(ctx context.Context, f *File, options Options) (*Report, error) {
	var a *applying
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		a = &applying{Service: s, ctx: ctx, tx: tx, options: options, here: reader{tx, s.files}}
		if err := a.all(f); err != nil {
			return err
		}
		if options.DryRun {
			return errDryRun
		}
		return nil
	})
	_, would := errors.AsType[WouldInstall](err)
	if errors.Is(err, errDryRun) {
		err = nil
	}
	if err != nil && !would {
		return nil, err
	}
	report := &a.report
	report.sort()
	if report.DryRun = options.DryRun || would; !report.DryRun && report.Changes != nil {
		s.log.InfoContext(ctx, "an inventory file was applied",
			"added", report.count(Added), "changed", report.count(Changed), "removed", report.count(Removed))
	}
	return report, err
}

// applying is a file on its way in, in a transaction that is done all over again when another
// one was in the way.
type applying struct {
	*Service
	ctx     context.Context
	tx      *gorm.DB
	options Options
	here    reader

	machines  *machines.Service
	templates *lot[Template]
	entries   *lot[BootEntry]
	groups    *lot[Group]

	cards   []models.Interface  // of all machines, as they were
	due     map[models.MAC]bool // each of them, and whether its machine was about to install
	without map[uint64]bool     // the machines that had to give up an address for now
	added   map[uint64]bool     // the machines that are new
	moved   []uint64            // and all that are not what they were

	report   Report
	problems Problems
}

func (a *applying) all(f *File) error {
	fleet := states.New(a.tx)
	on, files := networks.New(a.tx, quiet, fleet, a.own), templates.New(a.tx, quiet, a.files)
	a.machines = machines.New(a.tx, quiet, fleet, on, plan.New(a.tx))

	network, snippet, machine := a.network(f.Networks, on), a.snippet(f.Snippets, files), a.machine(f.Machines)
	a.templates = a.template(f.Templates, files)
	a.entries = a.entry(f.BootEntries, entries.New(a.tx, quiet, fleet))
	a.groups = a.group(f.Groups, groups.New(a.tx, quiet, fleet, installs.New(a.tx, quiet)))

	for _, do := range []func() error{
		a.alone, a.before,
		// Machines that go or move are in the way of networks that do.
		machine.read, network.read, func() error { return a.takeOut(machine) }, func() error { return a.makeRoom(machine, network) },
		network.prune, network.put,
		// What is named comes before what names it, and goes after that.
		snippet.read, snippet.put,
		a.templates.read, a.templates.put, a.templates.learn(models.Template{}.TableName()),
		a.entries.read, a.entries.put, a.entries.learn(models.BootEntry{}.TableName()),
		a.groups.read, a.groups.put, a.groups.learn(models.Group{}.TableName()),
		func() error { return a.putMachines(machine, network.refused != nil) },
		a.groups.prune, a.entries.prune, a.templates.prune, snippet.prune,
		func() error { return a.setDefaults(f.InstallDefaults) },
		func() error {
			if a.problems != nil {
				return a.problems
			}
			return nil
		},
		a.boot, func() error { return a.missing(f.BootEntries) }, a.after,
	} {
		if err := do(); err != nil {
			return err
		}
	}
	return nil
}

// alone has everybody wait who wants to write to any of this, until all of the file is here.
func (a *applying) alone() error {
	for _, table := range []string{"machines", "machine_groups", "boot_entries", "templates", "settings", "networks"} {
		if err := db.Alone(a.tx, table); err != nil {
			return err
		}
	}
	return nil
}

// before looks at what the machines have, and which of them are about to install.
func (a *applying) before() error {
	if err := a.tx.Select("id", "machine_id", "mac", "address").Find(&a.cards).Error; err != nil {
		return err
	}
	a.due = map[models.MAC]bool{}
	for _, card := range a.cards {
		a.due[card.MAC] = false
	}
	due, err := installs.Due(a.tx)
	for _, machine := range due {
		for _, card := range machine.Interfaces {
			a.due[card.MAC] = true
		}
	}
	return err
}

// takeOut removes the machines that are to be removed, all at once.
func (a *applying) takeOut(all *lot[Machine]) error {
	if all.gone == nil {
		return nil
	}
	var ids []uint64
	for _, one := range all.gone {
		ids = append(ids, one.id)
		a.did(Change{Did: Removed, Kind: all.kind, Name: one.is.called()})
	}
	return a.machines.Delete(a.ctx, ids...)
}

// makeRoom takes from machines in the file the addresses that they are not to have any more, and
// those that a network leaves behind that goes or moves. All of them are given what the file
// says later on. So two of them can change places, and a network can move with what is on it.
func (a *applying) makeRoom(all *lot[Machine], on *lot[Network]) error {
	leaves := func(address models.IP) bool {
		for i, was := range on.is {
			if was != nil && was.is.subnet().Contains(address.Addr) && !on.file[i].subnet().Contains(address.Addr) {
				return true
			}
		}
		return slices.ContainsFunc(on.gone, func(one has[Network]) bool { return one.is.subnet().Contains(address.Addr) })
	}
	file := map[uint64]Machine{}
	for i, was := range all.is {
		if was != nil {
			file[was.id] = all.file[i]
		}
	}
	var lose []uint64
	a.without = map[uint64]bool{}
	for _, card := range a.cards {
		to, known := file[card.MachineID]
		stays := slices.ContainsFunc(to.Interfaces, func(one Interface) bool {
			address, err := models.ParseIP(one.Address)
			return err == nil && address == card.Address
		})
		if known && card.Address.IsValid() && (!stays || leaves(card.Address)) {
			lose = append(lose, card.ID)
			a.without[card.MachineID] = true
		}
	}
	if lose == nil {
		return nil
	}
	return a.machines.Vacate(a.ctx, lose...)
}

// putMachines has the machines in the file be here as they are there.
func (a *applying) putMachines(all *lot[Machine], networksRefused bool) error {
	if all.file == nil {
		return nil
	}
	// What they are in and what they boot can be called something else by now. The addresses that
	// some of them had to give up are the ones that they had.
	was, err := a.machinesNow()
	if err != nil {
		return err
	}
	var wants []machines.Wanted
	var those []int // which each is in the file
	for i, to := range all.file {
		want := machines.Wanted{}
		if here := all.is[i]; here != nil {
			now := was[here.id]
			now.Interfaces = here.is.Interfaces
			if here.is = now; reflect.DeepEqual(now, to) && !a.without[here.id] {
				a.report.Same++
				continue
			}
			want.ID = here.id
		}
		want.Change = to.change(
			a.groups.refer(the(all.kind, to.called()), "group", to.Group), a.entries.refer(the(all.kind, to.called()), "boot_entry", to.BootEntry))
		if want.ID != 0 && reflect.DeepEqual(all.is[i].is.Interfaces, to.Interfaces) && !a.without[want.ID] || want.ID == 0 && to.Interfaces == nil {
			want.Cards = nil
		}
		wants, those = append(wants, want), append(those, i)
	}
	if wants == nil {
		return nil
	}

	kept, err := a.machines.Put(a.ctx, wants)
	if isFault(err) {
		return err
	}
	if err != nil {
		a.refuseMachines(all, those, apierr.FieldsOf(err), networksRefused)
		return nil
	}
	is, err := a.machinesNow()
	if err != nil {
		return err
	}
	a.added = map[uint64]bool{}
	for n, i := range those {
		id := kept[n].ID
		if all.is[i] == nil {
			a.did(Change{Did: Added, Kind: all.kind, Name: is[id].called()})
			a.added[id] = true
		} else {
			all.became(all.is[i].is, is[id])
		}
		a.moved = append(a.moved, id)
	}
	return nil
}

func (a *applying) machinesNow() (map[uint64]Machine, error) {
	all, err := a.here.machines()
	now := make(map[uint64]Machine, len(all))
	for _, one := range all {
		now[one.id] = one.is
	}
	return now, err
}

// refuseMachines writes down what is wrong with machines, whose places among those that were to
// be put in are before each field.
func (a *applying) refuseMachines(all *lot[Machine], those []int, wrong map[string]string, networksRefused bool) {
	each := make([]apierr.Fields, len(those))
	for field, why := range wrong {
		parts := strings.SplitN(field, ".", 5) // machines.2.name, or machines.2.interfaces.0.mac
		n, _ := strconv.Atoi(parts[1])
		machine, field := all.file[those[n]], parts[2]
		if len(parts) == 5 {
			// Where its network was refused, there is no saying what else is wrong with an address.
			if networksRefused && (parts[4] == "address" || parts[4] == "gateway") {
				continue
			}
			card, _ := strconv.Atoi(parts[3])
			field = strings.Join([]string{field, cmp.Or(plain(machine.Interfaces[card].Name), strconv.Itoa(card+1)), parts[4]}, ".")
		}
		if each[n] == nil {
			each[n] = apierr.Fields{}
		}
		each[n][field] = why
	}
	for n, wrong := range each {
		if wrong != nil {
			a.refuse(the(all.kind, all.file[those[n]].called()), wrong.Err())
		}
	}
}

// the is how something is called in what is said about it.
func the(kind, name string) string { return kind + " " + cmp.Or(plain(name), "without a name") }

// refuse writes down what is wrong with something in the file, each thing once.
func (a *applying) refuse(what string, err error) {
	wrong := apierr.FieldsOf(err)
	lines := []string{what + ": " + apierr.Message(err)}
	if wrong != nil {
		lines = nil
		for _, field := range slices.Sorted(maps.Keys(wrong)) {
			lines = append(lines, what+", "+field+": "+wrong[field])
		}
	}
	for _, line := range lines {
		if !slices.Contains(a.problems, line) {
			a.problems = append(a.problems, line)
		}
	}
}

func (a *applying) did(one Change) { a.report.Changes = append(a.report.Changes, one) }

// setDefaults has the install defaults be those of the file. They are one thing, so those that
// the file does not have go.
func (a *applying) setDefaults(to map[string]string) error {
	was, err := defaults.Read(a.tx)
	if err != nil || to == nil || maps.Equal(was, to) {
		return err
	}
	changes := map[string]*string{}
	for name := range was {
		changes[name] = nil
	}
	for name, value := range to {
		changes[name] = &value
	}
	const kind = "install defaults"
	is, err := defaults.New(a.tx, quiet).Change(a.ctx, changes)
	if isFault(err) {
		return err
	}
	if err != nil {
		a.refuse(kind, err)
	} else if what := differences("", reflect.ValueOf(was), reflect.ValueOf(is)); what != nil {
		a.did(Change{Did: Changed, Kind: kind, What: what})
	}
	return nil
}

// boot says what the machines boot next for which that follows from the file. Those that it has
// nothing to boot for any more go to their own disks, or they would begin by themselves as soon
// as somebody finds something else for them.
func (a *applying) boot() error {
	if a.moved == nil {
		return nil
	}
	all, err := installs.Several(a.tx, a.moved)
	if err != nil {
		return err
	}
	var asks, nothing []models.Machine
	for _, machine := range all {
		switch {
		case machine.Boots() == nil:
			nothing = append(nothing, machine)
		case a.added[machine.ID] && (machine.Group == nil || !machine.Group.Paused):
			asks = append(asks, machine)
		}
	}
	if err := installs.ToOwnDisk(a.tx, nothing...); err != nil {
		return err
	}
	if a.options.Install {
		return installs.Ask(a.tx, asks...)
	}
	if asks != nil {
		a.report.OwnDisk = installs.Called(asks)
	}
	return nil
}

// missing says what is not on this server of all that boot entries in the file load.
func (a *applying) missing(file []BootEntry) error {
	all, err := media.MissingFor(a.tx, a.systems)
	for _, one := range all {
		one.Entries = slices.DeleteFunc(one.Entries, func(name string) bool {
			return !slices.ContainsFunc(file, func(entry BootEntry) bool { return entry.called() == name })
		})
		if len(one.Entries) > 0 {
			a.report.Missing = append(a.report.Missing, one)
		}
	}
	return err
}

// after finds the machines that install now and did not before, and refuses the file for them
// if nobody said that they may. A machine is known by its MACs, because it is by those that it
// asks: one that has been given the MAC of another one is that other one from then on.
func (a *applying) after() error {
	due, err := installs.Due(a.tx)
	if err != nil {
		return err
	}
	for _, machine := range due {
		var asks, was, other bool
		for _, card := range machine.Interfaces {
			if card.MAC == "" {
				continue
			}
			due, here := a.due[card.MAC]
			asks, was, other = true, was || due, other || here && !due
		}
		if asks && (other || !was) {
			a.report.Installs = append(a.report.Installs, machine.Name)
		}
	}
	slices.SortFunc(a.report.Installs, names.Compare)
	if a.report.Installs != nil && !a.options.Install {
		return WouldInstall(a.report.Installs)
	}
	return nil
}
