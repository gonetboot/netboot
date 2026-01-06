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
	"log/slog"
	"net/netip"
	"os"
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
	if c.Addr != "0.0.0.0:8080" || c.Log.Level != slog.LevelInfo || c.Log.JSON || c.MetricsToken != "" || c.TrustedProxies != nil {
		t.Errorf("%+v", c)
	}
	if c.Database.Engine != db.SQLite || c.Database.Name != "netboot.db" {
		t.Errorf("%+v", c.Database)
	}
}

func TestWhatIsSetIsRead(t *testing.T) {
	t.Parallel()
	c := from(map[string]string{
		"ADDR": " [::1]:9000 ", "TRUSTED_PROXIES": "10.1.2.3/8, 192.0.2.7,, ::ffff:192.0.2.8", "METRICS_TOKEN": " kept as it is ",
		"LOG_LEVEL": "WARN", "LOG_FORMAT": "JSON", "DB_DRIVER": "MariaDB", "DB_USER": "netboot", "DB_MAX_OPEN_CONNS": "7",
	})
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Addr != "[::1]:9000" || c.MetricsToken != " kept as it is " || c.Log.Level != slog.LevelWarn || !c.Log.JSON {
		t.Errorf("%+v", c)
	}
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.7/32"), netip.MustParsePrefix("192.0.2.8/32")}
	if len(c.TrustedProxies) != len(want) {
		t.Fatalf("%v, want %v", c.TrustedProxies, want)
	}
	for i := range want {
		if c.TrustedProxies[i] != want[i] {
			t.Errorf("%v, want %v", c.TrustedProxies[i], want[i])
		}
	}
	if d := c.Database; d.Engine != db.MySQL || d.Port != "3306" || d.MaxOpenConns != 7 {
		t.Errorf("%+v", d)
	}
}

func TestWhatCannotBeReadIsRefusedByNameAllAtOnce(t *testing.T) {
	t.Parallel()
	err := from(map[string]string{
		"ADDR": "8080", "TRUSTED_PROXIES": "10.0.0.0/8,proxy,10.0.0.0/99", "LOG_LEVEL": "loud", "LOG_FORMAT": "xml",
		"DB_DRIVER": "oracle", "DB_MAX_OPEN_CONNS": "many",
	}).Validate()
	if err == nil {
		t.Fatal("this should have been refused")
	}
	for _, want := range []string{
		`ADDR is "8080", which is not a host and a port, such as 0.0.0.0:8080`,
		`TRUSTED_PROXIES is "proxy"`, `TRUSTED_PROXIES is "10.0.0.0/99"`,
		`LOG_LEVEL is "loud", which is not debug, info, warn or error`,
		`LOG_FORMAT is "xml", which is not text or json`,
		`DB_DRIVER is "oracle"`, `DB_MAX_OPEN_CONNS is "many", which is not a number of at least 1`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("this should say %s:\n%v", want, err)
		}
	}
}

func TestTheFirstAccountTakesANameAndAPassword(t *testing.T) {
	t.Parallel()
	c := from(map[string]string{"BOOTSTRAP_ADMIN_USERNAME": " alice ", "BOOTSTRAP_ADMIN_PASSWORD": " as it is ", "BOOTSTRAP_ADMIN_EMAIL": "alice@example.net"})
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if want := (FirstAdmin{Username: "alice", Password: " as it is ", Email: "alice@example.net"}); c.FirstAdmin != want {
		t.Errorf("%+v, want %+v", c.FirstAdmin, want)
	}
	for _, half := range []string{"BOOTSTRAP_ADMIN_USERNAME", "BOOTSTRAP_ADMIN_PASSWORD"} {
		if err := from(map[string]string{half: "alice"}).Validate(); err == nil || !strings.Contains(err.Error(), "only good together") {
			t.Errorf("only %s should have been refused, and gave %v", half, err)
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
		"one connection for a lock and the work under it": {
			map[string]string{"DB_DRIVER": "mysql", "DB_USER": "u", "DB_MAX_OPEN_CONNS": "1"}, "DB_MAX_OPEN_CONNS has to be at least 2",
		},
	} {
		if err := from(c.set).Validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %s", name, err, c.want)
		}
	}
	if err := from(map[string]string{"DB_NAME": "/data/netboot.db", "DB_MAX_OPEN_CONNS": "1"}).Validate(); err != nil {
		t.Errorf("a file by its whole path, on one connection: %v", err)
	}
}

func TestDSN(t *testing.T) {
	t.Parallel()
	for engine, want := range map[string]string{
		"postgres": "postgres://net%40boot:p%40ss%2Fword@db:5432/boot?TimeZone=UTC&sslmode=prefer",
		"mysql":    "net@boot:p@ss/word@tcp(db:3306)/boot?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s&readTimeout=30s&writeTimeout=30s",
		"sqlite":   "boot?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)",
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

// The example file says of itself that everything is in it.
func TestTheExampleFileHasEverySettingAndNoOther(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile("../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	written := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^#?([A-Z][A-Z0-9_]+)=`).FindAllStringSubmatch(string(file), -1) {
		written[m[1]] = true
	}
	asked := map[string]bool{}
	read(func(name string) (string, bool) {
		asked[name] = true
		return "", false
	})
	for name := range asked {
		if !written[name] {
			t.Errorf("%s is read, and not in .env.example", name)
		}
	}
	for name := range written {
		if !asked[name] {
			t.Errorf("%s is in .env.example, and nothing reads it", name)
		}
	}
}
