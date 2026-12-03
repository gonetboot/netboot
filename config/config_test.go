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

package config

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/db"
)

func from(values map[string]string) Config {
	return read(func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	})
}

func TestNothingHasToBeSet(t *testing.T) {
	t.Parallel()
	c := from(nil)
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Addr != "0.0.0.0:8080" || c.DataDir != "./data" || c.LogJSON || c.EncryptionKey != "" || c.FetchFromHere {
		t.Errorf("%+v", c)
	}
	if want := (Ports{TFTP: ":69", DHCP: ":67", DHCPProxy: ":4011", HTTPS: ":443"}); c.Ports != want {
		t.Errorf("%+v, want %+v", c.Ports, want)
	}
	if c.NewestList != "https://raw.githubusercontent.com/gonetboot/manifest/HEAD/v1/catalogue.yaml" {
		t.Errorf("%s is not where servers that were released before ask", c.NewestList)
	}
	if c.Database.Engine != db.SQLite || c.Database.Name != "netboot.db" {
		t.Errorf("%+v", c.Database)
	}
}

func TestWhatIsSetIsRead(t *testing.T) {
	t.Parallel()
	c := from(map[string]string{
		"ADDR": " [::1]:9000 ", "DATA_DIR": " /srv/netboot ", "LOG_FORMAT": "JSON", "AUTH_ENCRYPTION_KEY": " a key ",
		"DB_DRIVER": "MariaDB", "DB_HOST": " db ", "DB_PORT": " ", "DB_NAME": "boot", "DB_USER": "netboot", "DB_PASSWORD": " kept as it is ",
	})
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Addr != "[::1]:9000" || c.DataDir != "/srv/netboot" || !c.LogJSON || c.EncryptionKey != "a key" {
		t.Errorf("%+v", c)
	}
	want := Database{Engine: db.MySQL, Brand: "MariaDB", Host: "db", Port: "3306", Name: "boot", User: "netboot", Password: " kept as it is ", SSLMode: "prefer"}
	if c.Database != want {
		t.Errorf("%+v, want %+v", c.Database, want)
	}
}

func TestWhatCannotBeReadIsRefusedByNameAllAtOnce(t *testing.T) {
	t.Parallel()
	err := from(map[string]string{"ADDR": "8080", "LOG_FORMAT": "xml", "DB_DRIVER": "oracle"}).Validate()
	if err == nil {
		t.Fatal("this should have been refused")
	}
	for _, want := range []string{
		`ADDR is "8080", which is not a host and a port, such as 0.0.0.0:8080`,
		`LOG_FORMAT is "xml", which is not text or json`, `DB_DRIVER is "oracle"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("this should say %s:\n%v", want, err)
		}
	}
}

func TestADatabaseThatCannotWorkIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		set  map[string]string
		want string
	}{
		"a file somewhere below here": {map[string]string{"DB_NAME": "data/netboot.db"}, "give the whole path"},
		"nobody to sign in as":        {map[string]string{"DB_DRIVER": "postgres"}, "DB_USER has to be set"},
	} {
		if err := from(c.set).Validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %s", name, err, c.want)
		}
	}
	if err := from(map[string]string{"DB_NAME": "/data/netboot.db"}).Validate(); err != nil {
		t.Errorf("a file by its whole path: %v", err)
	}
}

func TestDSN(t *testing.T) {
	t.Parallel()
	for engine, want := range map[string]string{
		"postgres": "postgres://net%40boot:p%40ss%2Fword@db:5432/boot?sslmode=prefer",
		"mysql":    "net@boot:p@ss/word@tcp(db:3306)/boot?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s&readTimeout=30s&writeTimeout=30s",
		"sqlite":   "boot?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate",
	} {
		d := from(map[string]string{
			"DB_DRIVER": engine, "DB_HOST": "db", "DB_NAME": "boot", "DB_USER": "net@boot", "DB_PASSWORD": "p@ss/word",
		}).Database
		if got := d.DSN(); got != want {
			t.Errorf("%s\n got: %s\nwant: %s", engine, got, want)
		}
		if strings.Contains(d.String(), "word") {
			t.Errorf("%s: the password is in what is logged: %s", engine, d)
		}
	}
	if d := from(map[string]string{"DB_DRIVER": "mysql", "DB_USER": "u"}).Database; strings.Contains(d.String(), "xxxxx") {
		t.Errorf("a password that is not there should not look as if it were: %s", d)
	}
}

// The example file goes into each release, and is what a server that is a service is set up with.
func TestTheExampleFileHasEveryVariableAndNoOther(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile("../.deploy/.env.example")
	if err != nil {
		t.Fatal(err)
	}
	written := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^([A-Z][A-Z0-9_]+)=(.*)$`).FindAllStringSubmatch(string(file), -1) {
		written[m[1]] = m[2]
	}
	asked := map[string]bool{}
	without := read(func(name string) (string, bool) {
		asked[name] = true
		return "", false
	})
	for name := range asked {
		if _, is := written[name]; !is {
			t.Errorf("%s is read, and not in .env.example", name)
		}
	}
	for name := range written {
		if !asked[name] {
			t.Errorf("%s is in .env.example, and nothing reads it", name)
		}
	}
	if with := from(written); !reflect.DeepEqual(with, without) {
		t.Errorf("a server with it is %+v, and without it %+v", with, without)
	}
}
