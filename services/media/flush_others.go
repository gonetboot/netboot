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

//go:build !linux

package media

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// flush has all that is in a folder outlast a power cut, and what it is called. That can only be
// asked for file by file here.
func flush(folder string) error {
	flushNames(filepath.Dir(folder))
	return filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			flushNames(path)
			return nil
		}
		file, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // Windows does it only for whoever may write
		if err != nil {
			return err
		}
		return errors.Join(file.Sync(), file.Close())
	})
}

// flushNames does it for what is called something in a folder. Windows cannot be asked for that.
func flushNames(folder string) {
	if names, err := os.Open(folder); err == nil { //nolint:gosec // a folder of the store
		_ = names.Sync()
		_ = names.Close()
	}
}
