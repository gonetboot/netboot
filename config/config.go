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
//
// It is as little as can be: what the server needs before it has its database. Everything else
// is set on its pages and kept in there, by services/settings.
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

	// DataDir is the folder of the files that are not in the database: what machines boot from.
	DataDir string

	// Ports are where machines ask, and they cannot be told another place. Only Load puts them
	// here, and without one TFTP and DHCP do not run. So a server that a test puts together never
	// answers the machines on the network of whoever runs it.
	Ports Ports

	// FetchFromHere lets systems be fetched from the computer that this server runs on itself.
	// Only tests set it, because their mirror is there.
	FetchFromHere bool

	// NewestList is where the newest list of systems is published. Only Load puts it here, so that no
	// server that a test puts together asks anybody outside.
	NewestList string

	// EncryptionKey is what the passwords and keys are sealed with that are in the database. Without
	// one it is in a file in DataDir. What it has to look like is services/signin/secret's to know.
	EncryptionKey string

	// LogJSON writes the log for something that collects logs, and not for people.
	LogJSON bool

	Database Database

	problems []string
}

// Ports are where TFTP, DHCP and HTTPS listen when no setting says another place.
type Ports struct {
	TFTP      string
	DHCP      string
	DHCPProxy string // where some machines ask once more, beside another DHCP server
	HTTPS     string // which only browsers use
}

// newestList is asked by every Netboot that was ever released, so it stays where it is.
const newestList = "https://raw.githubusercontent.com/gonetboot/manifest/HEAD/v1/catalogue.yaml"

// Load reads the environment. What is wrong with it, Validate says.
func Load() Config { return read(os.LookupEnv) }

func read(lookup func(string) (string, bool)) Config {
	env := reader{lookup: lookup}
	c := Config{
		Addr:          env.address("ADDR", "0.0.0.0:8080"),
		DataDir:       env.word("DATA_DIR", "./data"),
		Ports:         Ports{TFTP: ":69", DHCP: ":67", DHCPProxy: ":4011", HTTPS: ":443"},
		NewestList:    newestList,
		LogJSON:       env.oneOf("LOG_FORMAT", "text", "json") == "json",
		EncryptionKey: env.word("AUTH_ENCRYPTION_KEY", ""),
		Database:      readDatabase(&env),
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
