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

package variables_test

import (
	"os"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // so that it is the same on every computer

	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestATimeZoneIsKeptByTheNameThatItHasNow(t *testing.T) {
	t.Parallel()
	table := string(check.Must[[]byte](t)(os.ReadFile("zones.txt")))
	seen := 0
	for line := range strings.Lines(table) {
		old, now, _ := strings.Cut(strings.TrimSpace(line), " ")
		check.Equal(t, old, variables.Zone(old), now)
		check.Equal(t, now+", which "+old+" is", variables.Zone(now), now)

		// It must not be another time that machines have by the new name.
		one, other := check.Must[*time.Location](t)(time.LoadLocation(old)), check.Must[*time.Location](t)(time.LoadLocation(now))
		for day := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC); day.Year() < 2028; day = day.AddDate(0, 0, 7) {
			check.Equal(t, old+" and "+now, day.In(one).Format(time.DateTime), day.In(other).Format(time.DateTime))
		}
		seen++
	}
	check.True(t, "there are some", seen > 100)
	for _, name := range []string{"UTC", "Europe/Berlin", "Etc/GMT-3", "America/Coyhaique", "of/nobody", ""} {
		check.Equal(t, name, variables.Zone(name), name)
	}
}
