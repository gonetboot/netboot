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

// Package initializers builds the process's external dependencies — the logger
// and the database handle — from a validated config.
//
// Each function here takes what it needs as arguments and returns what it made.
// Nothing is stored in a package-level variable, so main decides the order
// things are constructed in and every one of them can be built differently in a
// test.
package initializers

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// LoadEnv loads a .env file into the environment if one is present.
//
// A missing file is not an error: .env is a convenience for running from a
// checkout, and every deployed form of this server — container, systemd unit,
// Kubernetes — sets real environment variables instead. An unparseable file is
// an error, because it means someone intended settings that are not being
// applied, and starting with silently-default configuration is worse than not
// starting.
//
// Values already present in the environment win. godotenv.Load does not
// overwrite, which is what makes `DB_DRIVER=postgres ./netboot` work in a
// directory that has a .env naming SQLite.
func LoadEnv(path string) error {
	if path == "" {
		path = ".env"
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if err := godotenv.Load(path); err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}
	return nil
}
