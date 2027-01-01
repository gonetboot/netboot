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

package installs_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

var from = seed.IP("10.20.0.21")

// lab is a service with a group of machines that install Debian, and one that starts Memtest.
type lab struct {
	*installs.Service
	t       *testing.T
	db      *gorm.DB
	log     *logbook.Book
	debian  *models.BootEntry
	memtest *models.BootEntry
	group   *models.Group
	web01   *models.Machine
	bench01 *models.Machine
}

func open(t *testing.T) *lab {
	t.Helper()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	l := &lab{Service: installs.New(gdb, slog.New(book.Keep(slog.DiscardHandler))), t: t, db: gdb, log: book}
	answers := seed.Template(t, gdb, "debian-preseed")
	l.debian = seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.TemplateID = &answers.ID })
	l.memtest = seed.Entry(t, gdb, "Memtest86+ 7")
	l.group = seed.Group(t, gdb, "Web servers", func(g *models.Group) { g.BootEntryID = &l.debian.ID })
	l.web01 = seed.Machine(t, gdb, "web01", func(m *models.Machine) { m.GroupID, m.NextBoot = &l.group.ID, models.BootSystem },
		seed.On("eno1", "52:54:00:4a:10:0b", ""), seed.On("eno2", "52:54:00:4a:10:0c", ""))
	l.bench01 = seed.Machine(t, gdb, "bench01", func(m *models.Machine) { m.BootEntryID, m.NextBoot = &l.memtest.ID, models.BootSystem })
	return l
}

// by is a machine that asks for something, and knows its own address if it needs that.
func (l *lab) by(m *models.Machine) installs.Request {
	l.t.Helper()
	return installs.Request{Machine: m.ID, Token: l.row(m).Token, From: from}
}

const script = "#!ipxe\nboot\n"

// boots has a machine ask what to boot, and says what it was told: a script, or why not.
func (l *lab) boots(m *models.Machine) installs.Told {
	l.t.Helper()
	return check.Must[installs.Told](l.t)(l.Boot(l.t.Context(), l.by(m), func() (string, error) { return script, nil }))
}

func (l *lab) answers(m *models.Machine) {
	l.t.Helper()
	text := check.Must[string](l.t)(l.Answer(l.t.Context(), l.by(m), func(*models.BootEntry) (string, error) { return "answers", nil }))
	check.Equal(l.t, "its answer file", text, "answers")
}

// unsigned is what iPXE says when the firmware goes by Secure Boot, and nobody it knows has signed
// what it was to start.
var unsigned = installs.Refusal{SecureBoot: true, Error: 0x7F04819A}

// starts has somebody ask for what a machine is set to boot.
func (l *lab) starts(m *models.Machine) {
	l.t.Helper()
	_, not, err := l.Start(actor.With(l.t.Context(), actor.Actor{User: "alice"}), m.ID)
	check.OK(l.t, err)
	check.Equal(l.t, "who is not asked", len(not), 0)
}

// refuses has a machine say that it could not start what it was sent, and is what that comes to.
func (l *lab) refuses(m *models.Machine, is installs.Refusal) string {
	l.t.Helper()
	return check.Must[string](l.t)(l.Refused(l.t.Context(), l.by(m), is))
}

// state is how a machine is doing, as every page shows it.
func (l *lab) state(m *models.Machine) states.Machine {
	l.t.Helper()
	fleet := check.Must[*states.Fleet](l.t)(states.New(l.db).All(l.t.Context()))
	return fleet.Of(func(one *states.Machine) bool { return one.ID == m.ID })[0]
}

func (l *lab) is(m *models.Machine, want states.State) {
	l.t.Helper()
	check.Equal(l.t, "how "+m.Name+" is doing", l.state(m).State, want)
}

func (l *lab) row(m *models.Machine) models.Machine {
	l.t.Helper()
	var row models.Machine
	check.OK(l.t, l.db.Take(&row, m.ID).Error)
	return row
}

func (l *lab) installs(m *models.Machine) []models.Install {
	l.t.Helper()
	var all []models.Install
	check.OK(l.t, l.db.Where("machine_id = ?", m.ID).Order("id").Find(&all).Error)
	return all
}

// history is what is written down about a machine, in words.
func (l *lab) history(m *models.Machine) []string {
	l.t.Helper()
	var all []models.Event
	check.OK(l.t, l.db.Where("machine_id = ?", m.ID).Order("id").Find(&all).Error)
	words := make([]string, len(all))
	for i, event := range all {
		words[i] = strings.Join(strings.Fields(strings.Join([]string{string(event.Kind), event.System, event.Person, event.Detail}, " ")), " ")
	}
	return words
}

// logged is what the log says of it.
func (l *lab) logged(m *models.Machine) []string {
	l.t.Helper()
	lines, _ := l.log.Lines(logbook.Look{Search: "machine=" + m.Name, Boots: true, Limit: 100})
	words := make([]string, len(lines))
	for i, line := range lines {
		words[len(lines)-1-i] = logbook.LevelName(line.Level) + ": " + line.Message + strings.TrimPrefix(line.Details, "machine="+m.Name)
	}
	return words
}

// afterReading does something once, in the moment after a table was next read.
func (l *lab) afterReading(table string, do func()) {
	l.t.Helper()
	done := false
	check.OK(l.t, l.db.Callback().Query().After("*").Register("test:meanwhile", func(tx *gorm.DB) {
		if !done && !tx.DryRun && tx.Statement.Table == table {
			done = true
			do()
		}
	}))
}

// later has all that was written down so far be of so long ago.
func (l *lab) later(d time.Duration) {
	l.t.Helper()
	for column, of := range map[string]any{"happened_at": &models.Event{}, "last_boot_at": &models.Machine{}, "bootloader_at": &models.Machine{}, "started_at": &models.Install{}} {
		check.OK(l.t, l.db.Model(of).Where(column+" IS NOT NULL").UpdateColumn(column, db.Now().Add(-d)).Error)
	}
}

func TestAMachineIsFollowedThroughAnInstall(t *testing.T) {
	t.Parallel()
	l := open(t)
	token := l.web01.Token
	check.OK(t, l.Bootloader(t.Context(), l.web01.ID))
	l.is(l.web01, states.Ready)

	check.Equal(t, "what it is told", l.boots(l.web01), installs.Told{Script: script})
	l.is(l.web01, states.Booting)
	l.answers(l.web01)
	l.is(l.web01, states.Installing)
	l.answers(l.web01) // it asks several times

	l.later(7 * time.Minute)
	check.OK(t, l.Finished(t.Context(), l.by(l.web01), "/dev/nvme0n1p2"))
	l.is(l.web01, states.Installed)

	check.Equal(t, "from then on it starts from its own disk", l.boots(l.web01), installs.Told{})
	all := l.installs(l.web01)
	check.Equal(t, "how many installs", len(all), 1)
	one := all[0]
	check.Equal(t, "what was installed", one.System, "Debian 13")
	check.Equal(t, "how it ended", one.Outcome, models.OutcomeFinished)
	for step, at := range map[string]*time.Time{"bootloader": one.BootloaderAt, "answers": one.AnsweredAt, "end": one.EndedAt, "restart": one.RestartedAt} {
		check.True(t, "it has a time for its "+step, at != nil)
	}
	check.True(t, "its address is another one", l.row(l.web01).Token != token)
	check.Equal(t, "what happened", l.history(l.web01), []string{
		"booted Debian 13", "started Debian 13", "finished Debian 13 /dev/nvme0n1p2", "own_disk",
	})
	var finished models.Event
	check.OK(t, l.db.Take(&finished, "kind = ?", models.EventFinished).Error)
	check.True(t, "about how long it took", finished.Seconds >= 420 && finished.Seconds < 430)
	check.Equal(t, "what is in the log", l.logged(l.web01), []string{
		`info: a machine was told to install system="Debian 13"`,
		`info: a machine began to install system="Debian 13"`,
		fmt.Sprintf(`info: a machine finished installing system="Debian 13" seconds=%d`, finished.Seconds),
		"info: a machine was sent to its own disk",
	})

	restarted := *one.RestartedAt
	l.boots(l.web01)
	check.True(t, "it restarts from it once", l.installs(l.web01)[0].RestartedAt.Equal(restarted))
}

// Nothing is written to a disk before the installer has its answers.
func TestAMachineCanBeginAnewUntilItInstalls(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(l.web01)
	l.later(time.Hour)
	check.Equal(t, "told the same again", l.boots(l.web01).Script, script)
	all := l.installs(l.web01)
	check.Equal(t, "how many installs", len(all), 1)
	check.True(t, "it began just now", db.Now().Sub(all[0].StartedAt) < time.Minute)
	check.True(t, "a bootloader of long ago is not its own", all[0].BootloaderAt == nil)
}

// Its power went, or it crashed, or its answer file does not have it report. By then its disk
// has been written to.
func TestAnInstallThatNothingWasHeardOfIsNotBegunAgainByItself(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(l.web01)
	l.answers(l.web01)

	const why = "It asked to boot again before its installer had said that it was done."
	check.Equal(t, "what it is told", l.boots(l.web01), installs.Told{Why: why, Trouble: true})
	l.is(l.web01, states.Stopped)
	check.Equal(t, "why", l.state(l.web01).Reason, why)
	check.Equal(t, "what it is told from then on", l.boots(l.web01), installs.Told{})
	check.Equal(t, "what happened", l.history(l.web01), []string{"booted Debian 13", "started Debian 13", "stopped Debian 13 " + why, "own_disk"})
	check.Equal(t, "what is in the log", l.logged(l.web01)[2], `warn: a machine was sent to its own disk reason="`+why+`"`)
	_, err := l.Installing(t.Context(), l.web01.ID)
	check.Code(t, err, apierr.CodeNotFound)
}

func TestAnInstallThatStoppedIsNotTriedAgainByItself(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(l.web01)
	l.answers(l.web01)
	check.OK(t, l.Stopped(t.Context(), l.by(l.web01), " This machine has 2 disks.\nName one. "))
	check.OK(t, l.Stopped(t.Context(), l.by(l.web01), ""))                                    // which knows nothing
	check.OK(t, l.Stopped(t.Context(), l.by(l.web01), "This machine has 2 disks. Name one.")) // or the same

	is := l.state(l.web01)
	check.Equal(t, "how it is doing", is.State, states.Stopped)
	check.Equal(t, "why", is.Reason, "This machine has 2 disks. Name one.")
	check.Equal(t, "what it is told", l.boots(l.web01).Script, "")
	check.Equal(t, "what happened", l.history(l.web01), []string{
		"booted Debian 13", "started Debian 13", "stopped Debian 13 This machine has 2 disks. Name one.", "own_disk",
	})

	// An installer can be wrong about itself, and what it says last counts.
	check.OK(t, l.Stopped(t.Context(), l.by(l.web01), "The disk is full."))
	check.Equal(t, "why", l.state(l.web01).Reason, "The disk is full.")
	check.OK(t, l.Finished(t.Context(), l.by(l.web01), ""))
	l.is(l.web01, states.Installed)
	check.Equal(t, "how many installs", len(l.installs(l.web01)), 1)
}

func TestAnInstallerThatGoesOnSayingWhyDoesNotFillTheHistory(t *testing.T) {
	t.Parallel()
	l := open(t)
	stops := func(n int) {
		t.Helper()
		for i := range n {
			check.OK(t, l.Stopped(t.Context(), l.by(l.web01), fmt.Sprintf("Reason %d.", i+1)))
		}
	}
	l.boots(l.web01)
	stops(20)
	check.Equal(t, "why", l.state(l.web01).Reason, "Reason 20.")
	check.Equal(t, "what happened", l.history(l.web01), []string{
		"booted Debian 13", "stopped Debian 13 Reason 1.", "stopped Debian 13 Reason 2.", "stopped Debian 13 Reason 3.",
		"stopped Debian 13 Reason 4.", "stopped Debian 13 Reason 5.",
	})

	// The next install has as many.
	l.later(time.Hour)
	_, _, err := l.Install(t.Context(), l.web01.ID)
	check.OK(t, err)
	l.boots(l.web01)
	stops(1)
	happened := l.history(l.web01)
	check.Equal(t, "what happened last", happened[len(happened)-1], "stopped Debian 13 Reason 1.")
}

func TestWhatAnInstallerSaysIsKeptAsText(t *testing.T) {
	t.Parallel()
	for said, want := range map[string]string{
		"\xffno disk":                           "\uFFFDno disk",
		"a\x00b\tc\r\n":                         "a b c",
		strings.Repeat("a", 499) + "é and more": strings.Repeat("a", 499) + "…",
	} {
		l := open(t)
		check.OK(t, l.Stopped(t.Context(), l.by(l.web01), said))
		check.Equal(t, "why", l.state(l.web01).Reason, want)
	}
}

func TestWhatDoesNotInstallIsStartedOnce(t *testing.T) {
	t.Parallel()
	l := open(t)
	check.Equal(t, "what it is told", l.boots(l.bench01), installs.Told{Script: script})
	check.Equal(t, "again at once, when it did not arrive whole", l.boots(l.bench01), installs.Told{Script: script})
	l.is(l.bench01, states.OwnDisk)
	l.later(time.Minute)
	check.Equal(t, "the next time", l.boots(l.bench01), installs.Told{})
	check.Equal(t, "how many installs", len(l.installs(l.bench01)), 0)
	check.Equal(t, "what happened", l.history(l.bench01), []string{"booted Memtest86+ 7", "own_disk"})
	check.Equal(t, "what is in the log", l.logged(l.bench01)[0], `info: a machine was told to start something system="Memtest86+ 7"`)
	_, err := l.Answer(t.Context(), l.by(l.bench01), func(*models.BootEntry) (string, error) { return "", nil })
	check.Code(t, err, apierr.CodeNotFound)
}

func TestWhatTheFirmwareRefusesIsWrittenDown(t *testing.T) {
	t.Parallel()
	l := open(t)
	const why = "It has Secure Boot on, and refused to start Debian 13."
	l.boots(l.web01)
	for range 2 { // of which only one counts
		check.Equal(t, "what it says", l.refuses(l.web01, unsigned), why)
	}
	l.is(l.web01, states.Stopped)
	check.Equal(t, "why", l.state(l.web01).Reason, why)
	check.Equal(t, "how many installs", len(l.installs(l.web01)), 1)
	check.Equal(t, "what it is told the next time", l.boots(l.web01), installs.Told{})
	check.Equal(t, "what happened", l.history(l.web01), []string{"booted Debian 13", "stopped Debian 13 " + why, "own_disk"})

	// Somebody switches it off, and asks for the install again.
	old := l.by(l.web01)
	_, _, err := l.Install(t.Context(), l.web01.ID)
	check.OK(t, err)
	_, err = l.Refused(t.Context(), old, unsigned)
	check.Code(t, err, apierr.CodeNotFound)
	l.is(l.web01, states.Ready)
	l.boots(l.web01)
	l.answers(l.web01)
	l.refuses(l.web01, unsigned) // which cannot be, now that its installer runs
	l.is(l.web01, states.Installing)
}

func TestWhatDoesNotInstallCanBeRefusedToo(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(l.bench01)
	l.later(time.Minute)
	l.refuses(l.bench01, unsigned)
	l.is(l.bench01, states.Stopped)
	one := l.installs(l.bench01)[0]
	check.True(t, "it was given its script a minute before", one.EndedAt.Sub(one.StartedAt) >= time.Minute)

	// That is over once it does start. When all of it is within a moment, it still counts.
	for range 2 {
		l.starts(l.bench01)
		l.is(l.bench01, states.Ready)
		l.boots(l.bench01)
		l.is(l.bench01, states.OwnDisk)
		l.refuses(l.bench01, unsigned)
		l.is(l.bench01, states.Stopped)
	}

	// What stopped after it had begun to write to the disk is something else, and stays.
	l.boots(l.web01)
	l.answers(l.web01)
	check.OK(t, l.Stopped(t.Context(), l.by(l.web01), "It found no disk to install on."))
	check.OK(t, l.db.Model(l.group).UpdateColumn("boot_entry_id", l.memtest.ID).Error)
	l.starts(l.web01)
	check.Equal(t, "what it is told", l.boots(l.web01).Script, script)
	l.is(l.web01, states.Stopped)
}

func TestWhyNothingStartedIsSaidInASentence(t *testing.T) {
	t.Parallel()
	l := open(t)
	for is, want := range map[installs.Refusal]string{
		unsigned:                              "It has Secure Boot on, and refused to start Memtest86+ 7.",
		{SecureBoot: true, Error: 0x7F04818F}: "It has Secure Boot on, and refused to start Memtest86+ 7.",
		{Error: 0x7F04819A}:                   "It could not start Memtest86+ 7 (https://ipxe.org/7f04819a).",
		{SecureBoot: true, Error: 0x0204819A}: "It could not start Memtest86+ 7 (https://ipxe.org/0204819a).",
		{SecureBoot: true, Error: 0x7F048181}: "It could not start Memtest86+ 7 (https://ipxe.org/7f048181).",
		{SecureBoot: true}:                    "It could not start Memtest86+ 7.",
	} {
		l.starts(l.bench01)
		l.boots(l.bench01)
		check.Equal(t, "why", l.refuses(l.bench01, is), want)
		check.Equal(t, "why, on its page", l.state(l.bench01).Reason, want)
	}
	check.OK(t, l.db.Where("1 = 1").Delete(&models.Event{}).Error)
	check.Equal(t, "of one that nothing is known of any more", l.refuses(l.bench01, unsigned), "It has Secure Boot on, and refused to start what it was sent.")
}

func TestAMachineIsSentToItsOwnDiskWhenThereIsNothingToBoot(t *testing.T) {
	t.Parallel()
	l := open(t)
	kiosk := seed.Machine(t, l.db, "kiosk", func(m *models.Machine) { m.NextBoot = models.BootSystem })
	check.Equal(t, "with nothing", l.boots(kiosk), installs.Told{Why: "It has nothing to boot."})

	check.OK(t, l.db.Model(l.memtest).UpdateColumn("kernel", "").Error)
	const unfinished = "Memtest86+ 7 is not finished, and cannot be started."
	check.Equal(t, "with something unfinished", l.boots(l.bench01), installs.Told{Why: unfinished})
	l.is(l.bench01, states.CannotBoot)
	check.OK(t, l.OwnDisk(t.Context(), l.bench01.ID))
	check.Equal(t, "which it is not asked to start", l.boots(l.bench01), installs.Told{})

	check.OK(t, l.db.Model(l.group).UpdateColumn("paused", true).Error)
	check.Equal(t, "in a group that is off", l.boots(l.web01), installs.Told{Why: "Network boot is off for Web servers."})
	check.Equal(t, "what happened", l.history(l.web01), []string{"own_disk Network boot is off for Web servers."})
	check.Equal(t, "what is in the log", l.logged(l.web01), []string{`info: a machine was sent to its own disk reason="Network boot is off for Web servers."`})
	check.OK(t, l.db.Model(l.group).UpdateColumn("paused", false).Error)
	check.Equal(t, "and once it is on", l.boots(l.web01).Script, script)
}

// It would stop at the first question, and nobody is there to see it.
func TestNoInstallerIsStartedThatCannotReadItsAnswers(t *testing.T) {
	t.Parallel()
	l := open(t)
	kickstart := seed.Template(t, l.db, "rhel-kickstart", func(f *models.Template) { f.Format = models.FormatKickstart })
	check.OK(t, l.db.Model(l.group).UpdateColumn("template_id", kickstart.ID).Error)
	const why = "rhel-kickstart is a Kickstart file, and Debian 13 reads a preseed file."
	check.Equal(t, "what it is told", l.boots(l.web01), installs.Told{Why: why})
	l.is(l.web01, states.CannotBoot)
	check.Equal(t, "what happened", l.history(l.web01), []string{"own_disk " + why})
	check.Equal(t, "who is about to install", len(check.Must[[]models.Machine](t)(installs.Due(l.db))), 0)
	_, not, err := l.Install(t.Context(), l.web01.ID)
	check.OK(t, err)
	check.Equal(t, "why it is not asked to", not, []installs.NotAsked{{ID: l.web01.ID, Name: "web01", Why: why}})

	// It goes on to wait, as somebody has asked it to install.
	own := seed.Template(t, l.db, "web01-preseed")
	check.OK(t, l.db.Model(l.web01).UpdateColumn("template_id", own.ID).Error)
	check.Equal(t, "with answers of its own", l.boots(l.web01).Script, script)
	l.is(l.web01, states.Booting)
}

func TestAScriptThatCannotBeWrittenStopsTheInstall(t *testing.T) {
	t.Parallel()
	l := open(t)
	wrong := func() (string, error) { return "", apierr.Invalid("Line 3 is not finished.") }
	for _, machine := range []*models.Machine{l.web01, l.bench01} {
		told := check.Must[installs.Told](t)(l.Boot(t.Context(), l.by(machine), wrong))
		check.Equal(t, "what it is told", told, installs.Told{Why: "Line 3 is not finished.", Trouble: true})
		l.is(machine, states.Stopped)
		check.Equal(t, "why", l.state(machine).Reason, "Line 3 is not finished.")
	}

	l = open(t)
	l.boots(l.web01)
	_, err := l.Answer(t.Context(), l.by(l.web01), func(*models.BootEntry) (string, error) { return wrong() })
	check.Code(t, err, apierr.CodeInvalid)
	l.is(l.web01, states.Stopped)
	check.Equal(t, "why", l.state(l.web01).Reason, "Line 3 is not finished.")
}

// What is the server's own fault may be over in a minute, and is no reason to stop anything.
func TestAFaultOfTheServerStopsNothing(t *testing.T) {
	t.Parallel()
	l := open(t)
	fault := errors.New("the disk is gone")
	broken := func() (string, error) { return "", fault }
	_, err := l.Boot(t.Context(), l.by(l.web01), broken)
	check.True(t, "it is said", errors.Is(err, fault))
	l.is(l.web01, states.Ready)
	l.boots(l.web01)
	_, err = l.Answer(t.Context(), l.by(l.web01), func(*models.BootEntry) (string, error) { return broken() })
	check.True(t, "it is said", errors.Is(err, fault))
	l.is(l.web01, states.Booting)
}

// It takes a moment to write a script. Whatever somebody decides in that moment counts, and most of
// all that a disk is to stay as it is.
func TestSomebodyDecidesOtherwiseWhileAMachineAsks(t *testing.T) {
	t.Parallel()
	l := open(t)
	meanwhile := func(m *models.Machine, do func() error) installs.Told {
		t.Helper()
		asked := 0
		return check.Must[installs.Told](t)(l.Boot(t.Context(), l.by(m), func() (string, error) {
			if asked++; asked > 1 {
				return script, nil
			}
			return "of before", do()
		}))
	}

	told := meanwhile(l.web01, func() error { return l.OwnDisk(t.Context(), l.web01.ID) })
	check.Equal(t, "it is sent to its own disk", told, installs.Told{})
	l.is(l.web01, states.OwnDisk)
	_, err := l.Answer(t.Context(), l.by(l.web01), func(*models.BootEntry) (string, error) { return "answers", nil })
	check.Code(t, err, apierr.CodeNotFound)
	check.Equal(t, "what happened", l.history(l.web01), []string{"own_disk"})

	check.OK(t, l.db.Model(l.web01).UpdateColumn("next_boot", models.BootSystem).Error)
	told = meanwhile(l.web01, func() error { return l.db.Model(l.group).UpdateColumn("paused", true).Error })
	check.Equal(t, "its group is switched off", told, installs.Told{Why: "Network boot is off for Web servers."})
	check.OK(t, l.db.Model(l.group).UpdateColumn("paused", false).Error)

	other := seed.Entry(t, l.db, "Rocky Linux 9", func(e *models.BootEntry) { e.TemplateID = l.debian.TemplateID })
	told = meanwhile(l.web01, func() error { return l.db.Model(l.group).UpdateColumn("boot_entry_id", other.ID).Error })
	check.Equal(t, "its group boots something else", told, installs.Told{Script: script})
	check.Equal(t, "what it installs", l.installs(l.web01)[0].System, "Rocky Linux 9")

	own := seed.Template(t, l.db, "web-preseed")
	told = meanwhile(l.web01, func() error { return l.db.Model(l.group).UpdateColumn("template_id", own.ID).Error })
	check.Equal(t, "its group has other answers", told, installs.Told{Script: script})

	told = meanwhile(l.bench01, func() error { return l.db.Model(l.bench01).UpdateColumn("boot_entry_id", nil).Error })
	check.Equal(t, "what it boots is taken away", told, installs.Told{Why: "It has nothing to boot."})
	l.is(l.bench01, states.Nothing)
}

// An install that somebody asks for is not lost to a machine that comes back from the last one in
// the same moment.
func TestSomebodyAsksForAnInstallWhileTheMachineAsks(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(l.web01)
	l.answers(l.web01)
	l.afterReading("installs", func() {
		_, _, err := l.Install(t.Context(), l.web01.ID)
		check.OK(t, err)
	})
	check.Equal(t, "what it is told", l.boots(l.web01), installs.Told{Script: script})
	l.is(l.web01, states.Booting)
	check.Equal(t, "how many installs", len(l.installs(l.web01)), 2)
}

// What somebody asks for while an installer is at work gives the machine another address, and
// that installer still has the old one.
func TestWhatAnOldInstallerSaysIsNotAboutTheNextInstall(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(l.web01)
	l.answers(l.web01)
	old := l.by(l.web01)
	_, _, err := l.Install(t.Context(), l.web01.ID)
	check.OK(t, err)

	_, asked := l.Answer(t.Context(), old, func(*models.BootEntry) (string, error) { return "answers", nil })
	for _, err := range []error{l.Finished(t.Context(), old, ""), l.Stopped(t.Context(), old, "No disk."), asked} {
		check.Code(t, err, apierr.CodeNotFound)
	}
	l.is(l.web01, states.Ready)
	check.Equal(t, "what it boots", l.boots(l.web01).Script, script)
}

// An installer can do nothing with the answers for another system, and its machine can be set to
// one before it has asked for them.
func TestAnInstallerGetsTheAnswersForWhatItInstalls(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.boots(l.web01)
	rocky := seed.Entry(t, l.db, "Rocky Linux 9", func(e *models.BootEntry) { e.TemplateID = l.debian.TemplateID })
	check.OK(t, l.db.Model(l.group).UpdateColumn("boot_entry_id", rocky.ID).Error)
	answered := func() (name string, err error) {
		_, err = l.Answer(t.Context(), l.by(l.web01), func(entry *models.BootEntry) (string, error) {
			name = entry.Name
			return "answers", nil
		})
		return name, err
	}
	for range 2 {
		check.Equal(t, "what the answers are for", check.Must[string](t)(answered()), "Debian 13")
	}
	check.Equal(t, "what it installs", l.installs(l.web01)[0].System, "Debian 13")
	testsupport.FaultsIn(t, l.db).Each(t, func() error { _, err := l.Installing(t.Context(), l.web01.ID); return err })

	check.OK(t, l.db.Model(&models.Install{}).Where("machine_id = ?", l.web01.ID).UpdateColumn("boot_entry_id", nil).Error)
	_, err := answered()
	check.Code(t, err, apierr.CodeNotFound)
	check.Fails(t, err, "has been deleted")
}

func TestLookingIsNoStep(t *testing.T) {
	t.Parallel()
	l := open(t)
	look := l.by(l.web01)
	look.Look = true
	told := check.Must[installs.Told](t)(l.Boot(t.Context(), look, func() (string, error) { return script, nil }))
	check.Equal(t, "what it would be told", told.Script, script)
	check.Must[string](t)(l.Answer(t.Context(), look, func(*models.BootEntry) (string, error) { return "", nil }))
	_, err := l.Answer(t.Context(), look, func(*models.BootEntry) (string, error) { return "", apierr.Invalid("No.") })
	check.Code(t, err, apierr.CodeInvalid)
	l.is(l.web01, states.Ready)
	check.Equal(t, "what happened", l.history(l.web01), []string{})
	check.True(t, "it did not boot", l.row(l.web01).LastBootAt == nil)
}

// A machine can come by its installer in another way than by the script from here.
func TestAnInstallThatBeganElsewhereIsFollowedToo(t *testing.T) {
	t.Parallel()
	l := open(t)
	l.answers(l.web01)
	l.is(l.web01, states.Installing)
	check.OK(t, l.Finished(t.Context(), l.by(l.web01), ""))
	l.is(l.web01, states.Installed)
	check.Code(t, l.Finished(t.Context(), l.by(l.web01), ""), apierr.CodeNotFound)
	check.Code(t, l.Stopped(t.Context(), l.by(l.web01), ""), apierr.CodeNotFound)
}

func TestSomebodyAsksForAnInstall(t *testing.T) {
	t.Parallel()
	l := open(t)
	alice := actor.With(t.Context(), actor.Actor{User: "alice"})
	l.boots(l.web01)
	l.answers(l.web01)
	token := l.row(l.web01).Token

	asked, not, err := l.Install(alice, l.bench01.ID, l.web01.ID, l.web01.ID)
	check.OK(t, err)
	check.Equal(t, "how many were asked", asked, 1)
	check.Equal(t, "which not, and why", not, []installs.NotAsked{{ID: l.bench01.ID, Name: "bench01", Why: "Memtest86+ 7 only starts, and installs nothing."}})
	l.is(l.web01, states.Ready)
	check.True(t, "its address is another one", l.row(l.web01).Token != token)
	check.Equal(t, "the one that went on is given up", l.installs(l.web01)[0].Outcome, models.OutcomeReplaced)
	check.Equal(t, "what happened", l.history(l.web01), []string{"booted Debian 13", "started Debian 13", "to_install Debian 13 alice"})
	check.Equal(t, "what happened to the other", l.history(l.bench01), []string{})

	check.Equal(t, "it begins anew", l.boots(l.web01).Script, script)
	check.Equal(t, "how many installs", len(l.installs(l.web01)), 2)
}

func TestWhatInstallsNothingIsStartedAndNoDiskIsLost(t *testing.T) {
	t.Parallel()
	l := open(t)
	alice := actor.With(t.Context(), actor.Actor{User: "alice"})
	check.OK(t, l.OwnDisk(t.Context(), l.web01.ID, l.bench01.ID))
	asked, not, err := l.Start(alice, l.bench01.ID, l.web01.ID)
	check.OK(t, err)
	check.Equal(t, "how many were asked", asked, 1)
	check.Equal(t, "which not, and why", not, []installs.NotAsked{{ID: l.web01.ID, Name: "web01", Why: "Debian 13 would install, over all that is on its disk."}})
	l.is(l.bench01, states.Ready)
	l.is(l.web01, states.OwnDisk)
	check.Equal(t, "what happened", l.history(l.bench01), []string{"own_disk", "to_start Memtest86+ 7 alice"})
}

// Somebody agrees to what a page shows, and that can be some seconds old.
func TestAMachineIsAskedForWhatItWasSeenToBoot(t *testing.T) {
	t.Parallel()
	l := open(t)
	web02 := seed.Machine(t, l.db, "web02", func(m *models.Machine) { m.GroupID = &l.group.ID })
	check.OK(t, l.OwnDisk(t.Context(), l.web01.ID, l.bench01.ID))
	seen := map[uint64]uint64{l.web01.ID: l.debian.ID, web02.ID: l.debian.ID, l.bench01.ID: l.memtest.ID}

	ubuntu := seed.Entry(t, l.db, "Ubuntu 24.04", func(e *models.BootEntry) { e.TemplateID = l.debian.TemplateID })
	shell := seed.Entry(t, l.db, "Shell")
	for machine, entry := range map[*models.Machine]*models.BootEntry{l.web01: ubuntu, l.bench01: shell} {
		check.OK(t, l.db.Model(&models.Machine{ID: machine.ID}).UpdateColumn("boot_entry_id", entry.ID).Error)
	}
	asked, not, err := l.AskAsSeen(t.Context(), true, seen, l.web01.ID, web02.ID)
	check.OK(t, err)
	check.Equal(t, "how many install", asked, 1)
	check.Equal(t, "which not, and why", not, []installs.NotAsked{{ID: l.web01.ID, Name: "web01", Why: "It is set to Ubuntu 24.04 by now."}})
	l.is(l.web01, states.OwnDisk)
	l.is(web02, states.Ready)

	asked, not, err = l.AskAsSeen(t.Context(), false, seen, l.bench01.ID)
	check.OK(t, err)
	check.Equal(t, "how many start", asked, 0)
	check.Equal(t, "why not", not[0].Why, "It is set to Shell by now.")
}

func TestThoseThatCannotBeAskedAreNamedWithWhy(t *testing.T) {
	t.Parallel()
	l := open(t)
	rescue := seed.Entry(t, l.db, "Rescue shell", func(e *models.BootEntry) { e.Kernel = "" })
	off := seed.Group(t, l.db, "Databases", func(g *models.Group) { g.BootEntryID, g.Paused = &l.debian.ID, true })
	why := map[uint64]string{
		seed.Machine(t, l.db, "web10").ID: "web10: It has nothing to boot.",
		seed.Machine(t, l.db, "web2", func(m *models.Machine) { m.BootEntryID = &rescue.ID }).ID: "web2: Rescue shell is not finished, and cannot be started.",
		seed.Machine(t, l.db, "db01", func(m *models.Machine) { m.GroupID = &off.ID }).ID:        "db01: Network boot is off for Databases.",
	}
	for _, ask := range []func(context.Context, ...uint64) (int, []installs.NotAsked, error){l.Install, l.Start} {
		asked, not, err := ask(t.Context(), slices.Collect(maps.Keys(why))...)
		check.OK(t, err)
		check.Equal(t, "how many were asked", asked, 0)
		var said, called []string
		for _, one := range not {
			said, called = append(said, one.Name+": "+one.Why), append(called, one.Name)
		}
		check.Equal(t, "in which order", called, []string{"db01", "web2", "web10"})
		check.Equal(t, "why", slices.Sorted(slices.Values(said)), slices.Sorted(maps.Values(why)))
	}
}

func TestAllThatAreNamedHaveToBeThere(t *testing.T) {
	t.Parallel()
	l := open(t)
	check.OK(t, l.OwnDisk(t.Context(), l.web01.ID))
	for _, c := range []struct {
		ids  []uint64
		said string
	}{
		{[]uint64{4711}, "This machine is not here any more."},
		{[]uint64{l.web01.ID, 4711}, "One of these machines is not here any more."},
		{[]uint64{l.web01.ID, 4711, 4712}, "2 of these machines are not here any more."},
	} {
		_, _, err := l.Install(t.Context(), c.ids...)
		check.Code(t, err, apierr.CodeNotFound)
		check.Equal(t, "what is said", err.Error(), c.said)
		check.Code(t, l.OwnDisk(t.Context(), c.ids...), apierr.CodeNotFound)
	}
	l.is(l.web01, states.OwnDisk)
}

func TestSomebodySendsMachinesToTheirOwnDisks(t *testing.T) {
	t.Parallel()
	l := open(t)
	ben := actor.With(t.Context(), actor.Actor{User: "ben"})
	web02 := seed.Machine(t, l.db, "web02", func(m *models.Machine) { m.GroupID, m.NextBoot = &l.group.ID, models.BootSystem })
	web03 := seed.Machine(t, l.db, "web03", func(m *models.Machine) { m.GroupID = &l.group.ID })
	l.boots(l.web01)
	l.boots(web02)
	l.answers(web02)

	check.OK(t, l.OwnDisk(ben, l.web01.ID, web02.ID, web03.ID))
	l.is(l.web01, states.OwnDisk)  // it had not begun
	l.is(web02, states.Installing) // and this one had
	check.OK(t, l.Finished(t.Context(), l.by(web02), ""))
	l.is(web02, states.Installed)
	check.Equal(t, "what happened", l.history(l.web01), []string{"booted Debian 13", "own_disk ben"})
	check.Equal(t, "nothing happened to one that did so anyway", l.history(web03), []string{})
}

func TestWithoutAnyMachineNamedNoneIsTold(t *testing.T) {
	t.Parallel()
	l := open(t)
	check.OK(t, l.OwnDisk(t.Context()))
	l.is(l.web01, states.Ready)
	asked, not, err := l.Install(t.Context())
	check.OK(t, err)
	check.Equal(t, "who was asked", []any{asked, len(not)}, []any{0, 0})
	check.Equal(t, "what happened", l.history(l.web01), []string{})
}

func TestSomebodySaysThatItDidFinish(t *testing.T) {
	t.Parallel()
	l := open(t)
	alice := actor.With(t.Context(), actor.Actor{User: "alice"})
	check.Code(t, l.DidFinish(alice, l.web01.ID), apierr.CodeConflict)
	l.boots(l.web01)
	l.answers(l.web01)
	l.later(3 * time.Hour)
	l.is(l.web01, states.Silent)

	check.OK(t, l.DidFinish(alice, l.web01.ID))
	is := l.state(l.web01)
	check.Equal(t, "how it is doing", is.State, states.Installed)
	check.True(t, "since about when", is.InstalledAt != nil && db.Now().Sub(*is.InstalledAt) > 2*time.Hour)
	check.Equal(t, "what happened", l.history(l.web01)[2], "finished Debian 13 alice")
	check.Equal(t, "what it is told", l.boots(l.web01), installs.Told{})
	check.Code(t, l.DidFinish(alice, l.web01.ID), apierr.CodeConflict)

	fleet := check.Must[*states.Fleet](t)(states.New(l.db).All(t.Context()))
	_, known := fleet.Usual(l.debian.ID)
	check.True(t, "nobody knows how long it took", !known)
}

// Whoever asks which machines are to install must be told of those that are sent something to
// install, so all the ways that a machine can stand are tried on both.
func TestThoseAreDueThatWouldBeToldToInstall(t *testing.T) {
	t.Parallel()
	l := open(t)
	unfinished := seed.Entry(t, l.db, "Rocky 10", func(e *models.BootEntry) { e.TemplateID, e.Kernel = l.debian.TemplateID, "" })
	asks := seed.Entry(t, l.db, "Debian 12", func(e *models.BootEntry) { e.Cmdline = "url={{ autoinstall_url }}" })
	entries := []*models.BootEntry{nil, l.debian, l.memtest, unfinished, asks}
	boots := map[*models.Group]*models.BootEntry{nil: nil}
	for i, entry := range entries {
		for _, off := range []bool{false, true} {
			for _, file := range []*uint64{nil, l.debian.TemplateID} {
				boots[seed.Group(t, l.db, fmt.Sprint(i, off, file != nil), func(g *models.Group) {
					g.TemplateID = file
					if g.Paused = off; entry != nil {
						g.BootEntryID = &entry.ID
					}
				})] = entry
			}
		}
	}
	type way struct {
		group *models.Group
		entry *models.BootEntry
		file  *uint64
		next  models.NextBoot
		last  models.Outcome
	}
	const none, answered = "none", "answered"
	var ways []way
	for group := range boots {
		for _, entry := range entries {
			for _, file := range []*uint64{nil, l.debian.TemplateID} {
				for _, next := range []models.NextBoot{models.BootOwnDisk, models.BootSystem} {
					for _, last := range []models.Outcome{none, models.OutcomeNone, answered, models.OutcomeFinished, models.OutcomeStopped} {
						ways = append(ways, way{group, entry, file, next, last})
					}
				}
			}
		}
	}

	now, machines := db.Now(), make([]models.Machine, len(ways))
	var older, newest []models.Install
	for i, way := range ways {
		name := fmt.Sprint("m", i)
		machines[i] = models.Machine{
			ID: uint64(100 + i), Name: name, Token: name, NextBoot: way.next, TemplateID: way.file, Interfaces: []models.Interface{{Name: "eth0"}},
		}
		if way.group != nil {
			machines[i].GroupID = &way.group.ID
		}
		if way.entry != nil {
			machines[i].BootEntryID = &way.entry.ID
		}
		if way.last == none {
			continue
		}
		install := models.Install{MachineID: &machines[i].ID, StartedAt: now, AnsweredAt: &now}
		older = append(older, install) // which does not count, whatever came of it
		if way.last == models.OutcomeNone {
			install.AnsweredAt = nil
		} else if way.last != answered {
			install.EndedAt, install.Outcome = &now, way.last
		}
		newest = append(newest, install)
	}
	check.OK(t, l.db.CreateInBatches(machines, 100).Error)
	check.OK(t, l.db.CreateInBatches(older, 100).Error)
	check.OK(t, l.db.CreateInBatches(newest, 100).Error)

	due := map[uint64]bool{}
	for _, machine := range check.Must[[]models.Machine](t)(installs.Due(l.db)) {
		due[machine.ID] = len(machine.Interfaces) > 0
	}
	for i, way := range ways {
		look := installs.Request{Machine: machines[i].ID, Look: true}
		told := check.Must[installs.Told](t)(l.Boot(t.Context(), look, func() (string, error) { return script, nil }))
		// Memtest makes nothing of an answer file, whoever has one for it.
		entry := cmp.Or(way.entry, boots[way.group])
		answers := entry == asks && (way.file != nil || way.group != nil && way.group.TemplateID != nil)
		if does := told.Script != "" && (entry.TemplateID != nil || answers); due[machines[i].ID] != does {
			t.Errorf("one like %+v is due: %v, and it is told %+v", way, !does, told)
		}
	}
	check.True(t, "some are due, and most are not", len(due) > 10 && len(due) < len(ways)/2)
}

func TestAFaultHidesNoneThatAreDue(t *testing.T) {
	t.Parallel()
	l := open(t)
	// Of a machine like this one it has to be known what it was told last.
	off := seed.Group(t, l.db, "Bench", func(g *models.Group) { g.Paused = true })
	check.OK(t, l.db.Model(l.bench01).Update("group_id", off.ID).Error)
	testsupport.FaultsIn(t, l.db).Each(t, func() error {
		due, err := installs.Due(l.db)
		if err == nil {
			check.Equal(t, "those that are due", installs.Called(due), []string{"web01"})
		}
		return err
	})
}

func TestWhoIsInstallingWhat(t *testing.T) {
	t.Parallel()
	l := open(t)
	at := func(entries ...*models.BootEntry) string {
		t.Helper()
		ids := make([]uint64, len(entries))
		for i, entry := range entries {
			ids[i] = entry.ID
		}
		return strings.Join(check.Must[[]string](t)(installs.At(l.db, ids...)), " ")
	}
	web2 := seed.Machine(t, l.db, "web2", func(m *models.Machine) { m.GroupID, m.NextBoot = &l.group.ID, models.BootSystem })
	check.Equal(t, "before they boot", at(l.debian), "")
	l.boots(web2)
	l.boots(l.web01)
	l.answers(l.web01)
	l.boots(l.bench01) // which installs nothing
	check.Equal(t, "on their way, and at it", at(l.debian, l.memtest), "web01 web2")
	check.Equal(t, "something else", at(l.memtest), "")
	check.Equal(t, "nothing", at(), "")

	check.OK(t, l.Finished(t.Context(), l.by(l.web01), ""))
	check.Equal(t, "when one is done", at(l.debian), "web2")
	l.later(3 * time.Hour)
	check.Equal(t, "when nothing is heard of the other", at(l.debian), "")
}

func TestAMachineIsKnownByItsToken(t *testing.T) {
	t.Parallel()
	l := open(t)
	check.Equal(t, "whose it is", check.Must[*models.Machine](t)(l.ByToken(t.Context(), l.web01.Token)).ID, l.web01.ID)
	for _, token := range []string{"", "no such", installs.NewToken()} {
		_, err := l.ByToken(t.Context(), token)
		check.Code(t, err, apierr.CodeNotFound)
	}
}

func TestAMachineIsKnownByAnyOfItsCards(t *testing.T) {
	t.Parallel()
	l := open(t)
	seed.Machine(t, l.db, "web02", seed.On("eno1", "52:54:00:4a:10:0d", ""))
	for _, mac := range []models.MAC{"52:54:00:4a:10:0b", "52:54:00:4a:10:0c"} {
		check.Equal(t, "whose it is", check.Must[*models.Machine](t)(l.ByMAC(t.Context(), mac)).ID, l.web01.ID)
	}
	for _, mac := range []models.MAC{"52:54:00:4a:10:0e", ""} {
		_, err := l.ByMAC(t.Context(), mac)
		check.Code(t, err, apierr.CodeNotFound)
	}
}

func TestAMachineThatIsNotHere(t *testing.T) {
	t.Parallel()
	l := open(t)
	gone := installs.Request{Machine: 4711}
	_, err := l.Boot(t.Context(), gone, nil)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = l.Answer(t.Context(), gone, nil)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = l.Refused(t.Context(), gone, unsigned)
	check.Code(t, err, apierr.CodeNotFound)
	check.Code(t, l.Finished(t.Context(), gone, ""), apierr.CodeNotFound)
	check.Code(t, l.DidFinish(t.Context(), gone.Machine), apierr.CodeNotFound)
}

func TestAFaultOfTheDatabaseIsSaid(t *testing.T) {
	t.Parallel()
	l := open(t)
	faults := testsupport.FaultsIn(t, l.db)
	written := func() (string, error) { return script, nil }
	// each does something for a machine that knows its address, over and over until it works.
	each := func(m *models.Machine, do func(installs.Request) error) {
		t.Helper()
		who := l.by(m)
		faults.Each(t, func() error { return do(who) })
	}
	boot := func(who installs.Request) error { _, err := l.Boot(t.Context(), who, written); return err }
	answer := func(who installs.Request) error {
		_, err := l.Answer(t.Context(), who, func(*models.BootEntry) (string, error) { return written() })
		return err
	}
	refused := func(who installs.Request) error { _, err := l.Refused(t.Context(), who, unsigned); return err }
	ask := func(_ int, _ []installs.NotAsked, err error) error { return err }

	faults.Each(t, func() error { return l.Bootloader(t.Context(), l.web01.ID) })
	each(l.bench01, boot)
	each(l.bench01, boot) // once more at once
	each(l.bench01, refused)
	each(l.web01, boot)
	each(l.web01, answer)
	each(l.web01, boot) // came back
	faults.Each(t, func() error { return ask(l.Install(t.Context(), l.web01.ID, l.bench01.ID)) })
	each(l.web01, answer)
	each(l.web01, func(who installs.Request) error { return l.Stopped(t.Context(), who, "No disk.") })
	faults.Each(t, func() error { return l.DidFinish(t.Context(), l.web01.ID) })
	each(l.web01, boot) // from its own disk
	faults.Each(t, func() error { return ask(l.Install(t.Context(), l.web01.ID)) })
	faults.Each(t, func() error { return l.OwnDisk(t.Context(), l.web01.ID) })
	faults.Each(t, func() error { return ask(l.Start(t.Context(), l.bench01.ID)) })
	each(l.bench01, boot) // after it was refused
	faults.Each(t, func() error { return ask(l.Install(t.Context(), l.web01.ID)) })
	each(l.web01, func(who installs.Request) error {
		_, err := l.Answer(t.Context(), who, func(*models.BootEntry) (string, error) { return "", apierr.Invalid("No.") })
		if apierr.CodeOf(err) == apierr.CodeInvalid {
			return nil
		}
		return err
	})
	each(l.web01, func(who installs.Request) error { return l.Finished(t.Context(), who, "") })
	token := l.row(l.web01).Token
	faults.Each(t, func() error { _, err := l.ByToken(t.Context(), token); return err })
	faults.Each(t, func() error { _, err := l.ByMAC(t.Context(), "52:54:00:4a:10:0b"); return err })
}
