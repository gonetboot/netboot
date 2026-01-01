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
	"strings"
	"testing"
)

// An empty variable reads as unset, so the empty-host case is checked on the
// struct rather than through the environment.
func TestDatabaseValidateRequiresHost(t *testing.T) {
	d := DatabaseConfig{Driver: DriverPostgres, Name: "app", User: "u", MaxOpenConns: 1}
	if err := d.validate(); err == nil || !strings.Contains(err.Error(), "DB_HOST") {
		t.Fatalf("validate() = %v, want an error naming DB_HOST", err)
	}
}

func TestNormalizeDriver(t *testing.T) {
	for in, want := range map[string]string{
		"mariadb": DriverMySQL, "PostgreSQL": DriverPostgres, "sqlite3": DriverSQLite, " pg ": DriverPostgres,
	} {
		if got := normalizeDriver(in); got != want {
			t.Errorf("normalizeDriver(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedactedNeverCarriesThePassword(t *testing.T) {
	d := DatabaseConfig{Driver: DriverPostgres, Host: "db", Name: "app", User: "u", Password: "s3cret"}
	if strings.Contains(d.Redacted(), "s3cret") {
		t.Fatalf("Redacted() leaked the password: %s", d.Redacted())
	}
	if !strings.Contains(d.DSN(), "s3cret") {
		t.Fatalf("DSN() must carry the password")
	}
}
