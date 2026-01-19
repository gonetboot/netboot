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

// Package config is what the server is told before it starts.
//
// It is read from the environment once, in main, and handed down. Nothing else asks the
// environment for anything, so what a server runs with can be read in one place, and a test
// can give it something else.
package config

import (
	"errors"
	"os"
	"slices"
	"strings"
)

// Config is all of it.
type Config struct {
	// Addr is where the web interface and everything machines fetch over HTTP is served.
	Addr string

	// Settings are the variables of what can also be set on a page, and only those that are
	// set. What they say, and that they win, is services/settings' to know.
	Settings map[string]string

	// LogJSON writes the log for something that collects logs, and not for people.
	LogJSON bool

	// FirstAdmin is made when nobody has an account yet, for a server that is set up without
	// anybody opening a page of it.
	FirstAdmin FirstAdmin

	Database Database

	problems []string
}

// FirstAdmin is the first account. There is none without a name.
type FirstAdmin struct {
	Username string
	Password string
	Email    string
}

// onPages are the variables of what can also be set on a page.
var onPages = []string{"PUBLIC_URL", "TRUSTED_PROXIES", "LOG_LEVEL", "METRICS_TOKEN"}

// Load reads the environment. What is wrong with it, Validate says.
func Load() Config { return read(os.LookupEnv) }

func read(lookup func(string) (string, bool)) Config {
	env := reader{lookup: lookup}
	c := Config{
		Addr:     env.address("ADDR", "0.0.0.0:8080"),
		Settings: env.those(onPages),
		LogJSON:  env.oneOf("LOG_FORMAT", "text", "json") == "json",
		FirstAdmin: FirstAdmin{
			Username: env.word("BOOTSTRAP_ADMIN_USERNAME", ""),
			Password: env.text("BOOTSTRAP_ADMIN_PASSWORD"),
			Email:    env.word("BOOTSTRAP_ADMIN_EMAIL", ""),
		},
		Database: readDatabase(&env),
	}
	if (c.FirstAdmin.Username == "") != (c.FirstAdmin.Password == "") {
		env.problems = append(env.problems, "BOOTSTRAP_ADMIN_USERNAME and BOOTSTRAP_ADMIN_PASSWORD are only good together, and one of them is not set")
	}
	c.problems = env.problems
	return c
}

// Validate refuses settings the server cannot run with, and names all of them at once.
//
// A value that cannot be read is one of them. The default in its place would be a server
// that does something other than it was told, and says nothing about it.
func (c Config) Validate() error {
	problems := slices.Concat(c.problems, c.Database.problems())
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}
