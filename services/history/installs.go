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

package history

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/gonetboot/netboot/models"
)

// Day is how many installs ended on one, each way.
type Day struct {
	Date     string // such as 2000-12-23
	Finished int
	Stopped  int
}

// Installs is how they went over some days.
type Installs struct {
	Days []Day
	// Usual is how long one took that went well, or nothing when none did.
	Usual time.Duration
}

// Installs is how they went on each of so many days, the last of which is that of now. A day
// is from one midnight to the next where now is told.
func (s *Service) Installs(ctx context.Context, now time.Time, days int) (*Installs, error) {
	// At noon, because there are places where a day in spring has no midnight.
	noon := func(i int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()-days+1+i, 12, 0, 0, 0, now.Location())
	}
	went := &Installs{Days: make([]Day, days)}
	on := make(map[string]*Day, days)
	for i := range went.Days {
		went.Days[i].Date = noon(i).Format(time.DateOnly)
		on[went.Days[i].Date] = &went.Days[i]
	}

	var ended []models.Install
	// They are found by when they began, which there is an index on. None takes half a day.
	err := s.db.WithContext(ctx).Select("started_at", "ended_at", "outcome").
		Where("started_at > ? AND outcome IN ?", noon(-1).UTC(), []models.Outcome{models.OutcomeFinished, models.OutcomeStopped}).
		Find(&ended).Error
	if err != nil {
		return nil, err
	}
	var took []time.Duration
	for _, install := range ended {
		// Of one that somebody else said had finished, nobody knows when that was.
		day := on[cmp.Or(install.EndedAt, &install.StartedAt).In(now.Location()).Format(time.DateOnly)]
		switch {
		case day == nil: // It ended before the first of them.
		case install.Outcome == models.OutcomeStopped:
			day.Stopped++
		default:
			day.Finished++
			if install.EndedAt != nil {
				took = append(took, install.Took())
			}
		}
	}
	if len(took) > 0 {
		slices.Sort(took)
		went.Usual = took[len(took)/2]
	}
	return went, nil
}
