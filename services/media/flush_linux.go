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
	"os"

	"golang.org/x/sys/unix"
)

// flush has all that is in a folder outlast a power cut, and what it is called. The whole disk is
// asked for that at once: an image can have many thousands of files.
func flush(folder string) error {
	disk, err := os.Open(folder) //nolint:gosec // a folder of the store
	if err != nil {
		return err
	}
	return errors.Join(unix.Syncfs(int(disk.Fd())), disk.Close())
}
