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

//go:build !windows

package media

import (
	"errors"

	"golang.org/x/sys/unix"
)

// room is how much is free on the disk that a folder is on, for whoever this server runs as,
// and how much there is.
func room(folder string) (free, all int64, err error) {
	var disk unix.Statfs_t
	if err := unix.Statfs(folder, &disk); err != nil {
		return 0, 0, err
	}
	return times(disk.Bavail, disk.Bsize), times(disk.Blocks, disk.Bsize), nil
}

// times takes any two numbers, because each system counts blocks in a type of its own.
func times[A, B int32 | int64 | uint32 | uint64](a A, b B) int64 { return int64(a) * int64(b) }

func isFull(err error) bool { return errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) }
