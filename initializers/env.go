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

// Package initializers makes what the server cannot do without before it can do anything
// else: the environment from a file, the logger, and the database handle.
package initializers

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// LoadEnv puts what a .env file says into the environment, where what is there already wins.
//
// No file is no error: it is for running from a checkout, and a deployed server is given its
// environment. One that cannot be read is, or the server would start without the settings
// somebody wrote down for it.
func LoadEnv(path string) error {
	if err := godotenv.Load(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

// LoadServiceEnv does the same with the file that systemd gives a service its environment from.
// There a $ is only a $, and in a .env file it stands for a variable.
func LoadServiceEnv(path string) error {
	text, err := os.ReadFile(path) //nolint:gosec // it is named by this program, and by nobody else
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	values, wrong := godotenv.Unmarshal(strings.ReplaceAll(string(text), "$", `\$`))
	if err := errors.Join(err, wrong); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	for name, value := range values {
		if _, set := os.LookupEnv(name); set {
			continue
		}
		if err := os.Setenv(name, strings.ReplaceAll(value, `\$`, "$")); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
	return nil
}
