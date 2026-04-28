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
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/db"
)

// Config is all of it.
type Config struct {
	// Addr is where the web interface and everything machines fetch over HTTP is served.
	Addr string

	// DataDir is the folder of the files that are not in the database: what machines boot from.
	// ImageDir is where somebody puts installation images by hand. It is empty for a folder of
	// the first.
	DataDir  string
	ImageDir string

	// FetchFromHere lets systems be fetched from the computer that this server runs on itself.
	FetchFromHere bool

	// Ports are where machines ask, and they cannot be told another place. Only Load puts them
	// here, and without one TFTP and DHCP do not run. So a server that a test puts together never
	// answers the machines on the network of whoever runs it.
	Ports Ports

	// Settings are the variables of what can also be set on a page, and only those that are
	// set. What they say, and that they win, is services/settings' to know.
	Settings map[string]string

	// EncryptionKey is what the passwords and keys are sealed with that are in the database. Without
	// one it is in a file in DataDir. What it has to look like is services/signin/secret's to know.
	EncryptionKey string

	// LogJSON writes the log for something that collects logs, and not for people.
	LogJSON bool

	// FirstAdmin is made when nobody has an account yet, for a server that is set up without
	// anybody opening a page of it.
	FirstAdmin FirstAdmin

	Database Database

	problems []string
}

// Ports are where TFTP and DHCP listen when no setting says another place.
type Ports struct {
	TFTP      string
	DHCP      string
	DHCPProxy string // where some machines ask once more, beside another DHCP server
}

// FirstAdmin is the first account. There is none without a name.
type FirstAdmin struct {
	Username string
	Password string
	Email    string
}

// onPages are the variables of what can also be set on a page.
var onPages = []string{
	"PUBLIC_URL", "TRUSTED_PROXIES", "LOG_LEVEL", "METRICS_TOKEN",
	"TFTP_ENABLED", "TFTP_ADDR", "DHCP_MODE", "DHCP_ADDR", "DHCP_PROXY_ADDR", "DHCP_SERVER_IP", "MEDIA_ALLOWED_CIDRS",
	"DIRECTORY_ENABLED", "DIRECTORY_URL", "DIRECTORY_START_TLS", "DIRECTORY_INSECURE_SKIP_VERIFY", "DIRECTORY_CA_CERTIFICATE",
	"DIRECTORY_BIND_DN", "DIRECTORY_BIND_PASSWORD", "DIRECTORY_BASE_DN", "DIRECTORY_USER_FILTER", "DIRECTORY_ATTR_USERNAME",
	"DIRECTORY_ATTR_EMAIL", "DIRECTORY_ATTR_FULL_NAME", "DIRECTORY_GROUP_ROLES", "DIRECTORY_DEFAULT_ROLE", "DIRECTORY_TIMEOUT",
	"OIDC_ENABLED", "OIDC_NAME", "OIDC_ISSUER", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_REDIRECT_URL", "OIDC_SCOPES",
	"OIDC_USERNAME_CLAIM", "OIDC_GROUPS_CLAIM", "OIDC_GROUP_ROLES", "OIDC_DEFAULT_ROLE",
	"SAML_ENABLED", "SAML_NAME", "SAML_METADATA_URL", "SAML_METADATA_XML", "SAML_ROOT_URL", "SAML_ENTITY_ID", "SAML_CERTIFICATE",
	"SAML_PRIVATE_KEY", "SAML_ATTR_USERNAME", "SAML_ATTR_EMAIL", "SAML_ATTR_FULL_NAME", "SAML_ATTR_GROUPS", "SAML_GROUP_ROLES",
	"SAML_DEFAULT_ROLE",
}

// Load reads the environment. What is wrong with it, Validate says.
func Load() Config { return read(os.LookupEnv) }

func read(lookup func(string) (string, bool)) Config {
	env := reader{lookup: lookup}
	c := Config{
		Addr:          env.address("ADDR", "0.0.0.0:8080"),
		DataDir:       env.word("DATA_DIR", "./data"),
		ImageDir:      env.word("MEDIA_IMPORT_DIR", ""),
		FetchFromHere: env.oneOf("MEDIA_ALLOW_LOOPBACK", "false", "true") == "true",
		Ports:         Ports{TFTP: ":69", DHCP: ":67", DHCPProxy: ":4011"},
		Settings:      env.those(onPages),
		LogJSON:       env.oneOf("LOG_FORMAT", "text", "json") == "json",
		EncryptionKey: env.word("AUTH_ENCRYPTION_KEY", ""),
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
	problems := slices.Concat(c.problems, c.Database.problems(), c.imageProblems())
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}

// imageProblems refuses to take images from a folder that the server keeps a file of its own
// in, such as the key in DataDir. Any file that lies there can be had for an image, and is sent
// to every machine then.
func (c Config) imageProblems() []string {
	own := []string{c.DataDir}
	if c.Database.Engine == db.SQLite {
		own = append(own, filepath.Dir(c.Database.Name))
	}
	if c.ImageDir == "" || !slices.ContainsFunc(own, func(folder string) bool { return sameFolder(folder, c.ImageDir) }) {
		return nil
	}
	return []string{fmt.Sprintf("MEDIA_IMPORT_DIR is %q, where the server keeps files of its own: give the images a folder that has nothing else in it", c.ImageDir)}
}

// sameFolder goes by where two paths lead. Of one that is still to be made there are only the words.
func sameFolder(one, other string) bool {
	a, errA := os.Stat(one)
	b, errB := os.Stat(other)
	if errA == nil && errB == nil {
		return os.SameFile(a, b)
	}
	one, errA = filepath.Abs(one)
	other, errB = filepath.Abs(other)
	return errA == nil && errB == nil && one == other
}
