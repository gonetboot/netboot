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

package media

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gonetboot/netboot/apierr"
)

// mostKept is how much of a disk stays free, or a fiftieth of a small one. The database may be
// on it too, and a server that cannot write that is worse off than one that lacks a system.
const mostKept = 1_000_000_000

// Disk is how full the disk is that all of it is on, in bytes.
type Disk struct{ Free, All int64 }

// Disk says it.
func (s *Store) Disk() (Disk, error) {
	free, all, err := s.room(s.Data)
	return Disk{free, all}, err
}

// errNoRoom is in every error that says so. Nothing is wrong with what was to be written then.
var errNoRoom = errors.New("the disk has no room for it")

// enough refuses what there is no room for. Where nobody can say how much there is, it is
// found out by writing.
func (s *Store) enough(bytes int64) error {
	disk, err := s.Disk()
	if err != nil {
		return nil //nolint:nilerr // as it says above
	}
	left := max(disk.Free-min(disk.All/50, mostKept), 0)
	switch {
	case bytes <= left && left > 0:
		return nil
	case left == 0:
		return full()
	default:
		return apierr.Invalid("There is not enough room on this server’s disk. This takes %s, and there is room for %s.", amount(bytes), amount(left)).
			Because(errNoRoom)
	}
}

func full() *apierr.Error {
	return apierr.Invalid("The disk of this server is full.").Because(errNoRoom)
}

// amount is a number of bytes for people. As on the box of a disk, a GB is a thousand MB.
func amount(bytes int64) string {
	units := []string{"bytes", "KB", "MB", "GB", "TB"}
	value, unit := float64(bytes), 0
	for value >= 999.5 && unit < len(units)-1 {
		value /= 1000
		unit++
	}
	if value >= 9.95 {
		return fmt.Sprintf("%.0f %s", value, units[unit])
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0") + " " + units[unit]
}
