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

package history_test

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func events(t *testing.T, gdb *gorm.DB) []models.Event {
	t.Helper()
	var all []models.Event
	check.OK(t, gdb.Order("id").Find(&all).Error)
	return all
}

func TestWhatHappenedIsWrittenDownWithWhoDidIt(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web01 := seed.Machine(t, gdb, "web01")
	before := db.Now()

	alice := gdb.WithContext(actor.With(t.Context(), actor.Actor{User: "alice"}))
	check.OK(t, history.Write(alice, models.Event{Kind: models.EventToInstall, MachineID: &web01.ID, System: "Debian 13"}))
	check.OK(t, history.Write(gdb.WithContext(t.Context()), models.Event{
		Kind: models.EventBooted, MachineID: &web01.ID, Address: seed.IP("10.20.0.21"), System: "Debian 13",
	}))

	all := events(t, gdb)
	check.Equal(t, "how many", len(all), 2)
	check.Equal(t, "who asked", all[0].Person, "alice")
	check.Equal(t, "who booted it", all[1].Person, "")
	check.Equal(t, "from where", all[1].Address, seed.IP("10.20.0.21"))
	for _, event := range all {
		check.True(t, "it is of now", !event.At.Before(before) && !event.At.After(db.Now()))
	}
}

func TestTheSameThingAgainAtOnceIsStillTheSame(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web01, web02 := seed.Machine(t, gdb, "web01"), seed.Machine(t, gdb, "web02")
	write := func(event models.Event) {
		t.Helper()
		check.OK(t, history.Write(gdb, event))
	}
	booted := func(m *models.Machine) models.Event {
		return models.Event{Kind: models.EventBooted, MachineID: &m.ID, System: "Debian 13"}
	}
	stranger := func(mac models.MAC) models.Event { return models.Event{Kind: models.EventStranger, MAC: mac} }

	for range 3 {
		write(booted(web01))
		write(booted(web02))
		write(stranger("9c:6b:00:1e:42:a7"))
		write(stranger("9c:6b:00:1e:42:b1"))
	}
	check.Equal(t, "one of each", len(events(t, gdb)), 4)

	stopped := booted(web01)
	stopped.Kind, stopped.Detail = models.EventStopped, "It found no disk."
	write(stopped)
	stopped.Detail = "It has two disks."
	write(stopped)
	check.Equal(t, "with something else to say", len(events(t, gdb)), 6)

	check.OK(t, gdb.Model(&models.Event{}).Where("1 = 1").UpdateColumn("happened_at", db.Now().Add(-history.Again-time.Second)).Error)
	write(booted(web01))
	check.Equal(t, "a while later", len(events(t, gdb)), 7)
}

func TestTheLastWordIsWrittenDownThoughItWasSaidBefore(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web01, web02 := seed.Machine(t, gdb, "web01"), seed.Machine(t, gdb, "web02")
	alice := gdb.WithContext(actor.With(t.Context(), actor.Actor{User: "alice"}))
	for _, kind := range []models.EventKind{
		models.EventToInstall, models.EventToInstall, models.EventOwnDisk, models.EventToInstall, models.EventToInstall,
	} {
		check.OK(t, history.Write(alice, models.Event{Kind: kind, MachineID: &web01.ID}))
		check.OK(t, history.Write(alice, models.Event{Kind: models.EventOwnDisk, MachineID: &web02.ID}))
	}
	said := map[uint64][]models.EventKind{}
	for _, event := range events(t, gdb) {
		said[*event.MachineID] = append(said[*event.MachineID], event.Kind)
	}
	check.Equal(t, "what was said", said, map[uint64][]models.EventKind{
		web01.ID: {models.EventToInstall, models.EventOwnDisk, models.EventToInstall},
		web02.ID: {models.EventOwnDisk},
	})
}

func TestWhatHappenedLongAgoIsForgotten(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web01 := seed.Machine(t, gdb, "web01")
	debian := seed.Entry(t, gdb, "Debian 13")
	at := func(ago time.Duration) models.Event {
		return models.Event{At: db.Now().Add(-ago), Kind: models.EventBooted, MachineID: &web01.ID, System: ago.String()}
	}
	old, kept := at(history.KeptFor+time.Minute), at(history.KeptFor-time.Minute)
	check.OK(t, gdb.Create(&old).Error)
	check.OK(t, gdb.Create(&kept).Error)
	seed.Install(t, gdb, web01, debian, func(i *models.Install) { i.StartedAt = old.At })

	check.OK(t, reader(gdb).Prune(t.Context()))
	all := events(t, gdb)
	check.Equal(t, "how many are left", len(all), 1)
	check.Equal(t, "which", all[0].System, kept.System)
	var installs int64
	check.OK(t, gdb.Model(&models.Install{}).Count(&installs).Error)
	check.Equal(t, "installs, which are all kept", installs, int64(1))

	testsupport.FaultsIn(t, gdb).Each(t, func() error { return reader(gdb).Prune(t.Context()) })
}
