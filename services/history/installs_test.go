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
	_ "time/tzdata"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func TestInstallsAreCountedOnTheDaysOfWhoeverAsks(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web01, debian := seed.Machine(t, gdb, "web01"), seed.Entry(t, gdb, "Debian 13")
	at := func(text string) time.Time {
		t.Helper()
		return check.Must[time.Time](t)(time.Parse(time.RFC3339, text))
	}
	install := func(began string, minutes int, outcome models.Outcome) {
		t.Helper()
		seed.Install(t, gdb, web01, debian, func(i *models.Install) {
			i.StartedAt, i.Outcome = at(began), outcome
			if minutes > 0 {
				ended := i.StartedAt.Add(time.Duration(minutes) * time.Minute)
				i.EndedAt = &ended
			}
		})
	}
	install("2000-12-23T04:50:00Z", 9, models.OutcomeFinished)  // 11:50 PM in New York, the day before
	install("2000-12-23T04:55:00Z", 11, models.OutcomeFinished) // which it began on, and ended after midnight
	install("2000-12-23T19:03:00Z", 3, models.OutcomeStopped)
	install("2000-12-23T15:00:00Z", 0, models.OutcomeFinished) // as somebody said, who does not know when
	install("2000-12-23T19:00:00Z", 1, models.OutcomeReplaced) // which counts for nothing
	install("2000-12-23T19:20:00Z", 0, models.OutcomeNone)     // and so does one that goes on
	install("2000-12-20T20:00:00Z", 7, models.OutcomeFinished) // in New York no longer one of them, and nowhere else
	went := func(zone string) *history.Installs {
		t.Helper()
		in := check.Must[*time.Location](t)(time.LoadLocation(zone))
		return check.Must[*history.Installs](t)(reader(gdb).Installs(t.Context(), at("2000-12-24T03:00:00Z").In(in), 3))
	}

	newYork := went("America/New_York")
	check.Equal(t, "in New York, where it is still the 23rd", newYork.Days, []history.Day{
		{Date: "2000-12-21"}, {Date: "2000-12-22", Finished: 1}, {Date: "2000-12-23", Finished: 2, Stopped: 1},
	})
	check.Equal(t, "how long one takes", newYork.Usual, 11*time.Minute)
	check.Equal(t, "in Tokyo, where it is noon on the 24th", went("Asia/Tokyo").Days, []history.Day{
		{Date: "2000-12-22"}, {Date: "2000-12-23", Finished: 2}, {Date: "2000-12-24", Finished: 1, Stopped: 1},
	})

	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		_, err := reader(gdb).Installs(t.Context(), at("2000-12-24T03:00:00Z"), 3)
		return err
	})
}

func TestEveryDayIsThereAlsoWhereTheClocksAreChanged(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	cairo := check.Must[*time.Location](t)(time.LoadLocation("Africa/Cairo"))
	// The clocks went from midnight to 1 AM there on April 24.
	went, err := reader(gdb).Installs(t.Context(), time.Date(2000, 4, 29, 0, 30, 0, 0, cairo), 4)
	check.OK(t, err)
	check.Equal(t, "the days", went.Days, []history.Day{{Date: "2000-04-26"}, {Date: "2000-04-27"}, {Date: "2000-04-28"}, {Date: "2000-04-29"}})
	check.Equal(t, "how long one takes where none did", went.Usual, time.Duration(0))
}
