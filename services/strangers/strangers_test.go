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

package strangers_test

import (
	"fmt"
	"log/slog"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/strangers"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

const mac = models.MAC("9c:6b:00:1e:42:a7")

func open(t *testing.T) (*strangers.Service, *gorm.DB) {
	t.Helper()
	s, gdb, _ := openWithLog(t)
	return s, gdb
}

func openWithLog(t *testing.T) (*strangers.Service, *gorm.DB, *logbook.Book) {
	t.Helper()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	return strangers.New(gdb, slog.New(book.Keep(slog.DiscardHandler))), gdb, book
}

func count(t *testing.T, gdb *gorm.DB, of any) int64 {
	t.Helper()
	var n int64
	check.OK(t, gdb.Model(of).Count(&n).Error)
	return n
}

// ago has all of them have asked so long ago.
func ago(t *testing.T, gdb *gorm.DB, since time.Duration) {
	t.Helper()
	check.OK(t, gdb.Model(&models.Stranger{}).Where("1 = 1").UpdateColumn("last_at", db.Now().Add(-since)).Error)
	check.OK(t, gdb.Model(&models.Event{}).Where("1 = 1").UpdateColumn("happened_at", db.Now().Add(-since)).Error)
}

func TestAMachineThatNobodyAddedIsRemembered(t *testing.T) {
	t.Parallel()
	s, gdb, book := openWithLog(t)

	check.OK(t, s.Note(t.Context(), mac, models.IP{}))            // it asks for an address
	check.OK(t, s.Note(t.Context(), mac, seed.IP("10.20.0.151"))) // and has one when it asks what to boot
	check.OK(t, s.Note(t.Context(), mac, models.IP{}))            // which is not forgotten
	ago(t, gdb, time.Second)
	check.OK(t, s.Note(t.Context(), "9c:6b:00:1e:42:b1", models.IP{})) // somebody else
	all := check.Must[[]models.Stranger](t)(s.All(t.Context()))
	check.Equal(t, "how many", len(all), 2)
	check.Equal(t, "the last to ask first", all[0].MAC, models.MAC("9c:6b:00:1e:42:b1"))
	check.Equal(t, "its address", all[1].Address, seed.IP("10.20.0.151"))
	check.Equal(t, "it started once", all[1].Times, 1)
	first := all[1].FirstAt

	ago(t, gdb, 3*time.Minute)
	check.OK(t, s.Note(t.Context(), mac, models.IP{}))
	all = check.Must[[]models.Stranger](t)(s.All(t.Context()))
	check.Equal(t, "it started again", all[0].Times, 2)
	check.True(t, "since when is not forgotten", all[0].FirstAt.Equal(first))
	check.Equal(t, "the history says it once of each", count(t, gdb, &models.Event{}), int64(2))
	said, _ := book.Lines(logbook.Look{Search: "a machine that nobody has added asked to boot mac=" + string(mac), Boots: true, Limit: 9})
	check.Equal(t, "the log says it each time that one starts", len(said), 2)

	ago(t, gdb, 2*time.Hour)
	check.OK(t, s.Note(t.Context(), mac, models.IP{}))
	check.Equal(t, "and again when it was away for long", count(t, gdb, &models.Event{}), int64(3))
}

func TestOneIsTakenOffTheList(t *testing.T) {
	t.Parallel()
	s, gdb := open(t)
	check.OK(t, s.Note(t.Context(), mac, models.IP{}))
	check.OK(t, s.Forget(t.Context(), mac))
	check.Equal(t, "how many", count(t, gdb, &models.Stranger{}), int64(0))
	check.Code(t, s.Forget(t.Context(), mac), apierr.CodeNotFound)

	check.OK(t, s.Note(t.Context(), mac, models.IP{}))
	check.OK(t, strangers.Added(gdb, mac, "52:54:00:4a:10:0b"))
	check.Equal(t, "how many", count(t, gdb, &models.Stranger{}), int64(0))
}

// Anybody on the network can ask, with any MAC.
func TestThereIsABoundOnThem(t *testing.T) {
	t.Parallel()
	s, gdb := open(t)
	const most = 500
	then := db.Now().Add(-time.Minute)
	all := make([]models.Stranger, most)
	events := make([]models.Event, most)
	for i := range all {
		at := then.Add(time.Duration(i) * time.Millisecond)
		all[i] = models.Stranger{MAC: models.MAC(fmt.Sprintf("02:00:00:00:%02x:%02x", i/256, i%256)), Times: 1, FirstAt: at, LastAt: at}
		events[i] = models.Event{Kind: models.EventStranger, MAC: all[i].MAC, At: at}
	}
	check.OK(t, gdb.CreateInBatches(all, 100).Error)
	check.OK(t, gdb.CreateInBatches(events, 100).Error)

	testsupport.FaultsIn(t, gdb).Each(t, func() error { return s.Note(t.Context(), mac, models.IP{}) })
	kept := check.Must[[]models.Stranger](t)(s.All(t.Context()))
	check.Equal(t, "how many are kept", len(kept), most)
	check.Equal(t, "the last one", kept[0].MAC, mac)
	check.Equal(t, "the oldest is gone", kept[most-1].MAC, models.MAC("02:00:00:00:00:01"))
	check.Equal(t, "the history is not flooded", count(t, gdb, &models.Event{}), int64(most))
}

func TestAFaultOfTheDatabaseIsSaid(t *testing.T) {
	t.Parallel()
	s, gdb := open(t)
	faults := testsupport.FaultsIn(t, gdb)
	faults.Each(t, func() error { return s.Note(t.Context(), mac, models.IP{}) })
	ago(t, gdb, 2*time.Hour)
	faults.Each(t, func() error { return s.Note(t.Context(), mac, models.IP{}) })
	faults.Each(t, func() error { _, err := s.All(t.Context()); return err })
	faults.Each(t, func() error { return s.Forget(t.Context(), mac) })
}
