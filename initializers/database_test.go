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

package initializers_test

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/initializers"
)

func TestInitDatabaseSQLite(t *testing.T) {
	dir := t.TempDir()

	cfg := config.Config{
		App: config.AppConfig{Env: config.EnvDevelopment, Version: "test", LogFormat: "text"},
		Database: config.DatabaseConfig{
			Driver: config.DriverSQLite,
			Name:   filepath.Join(dir, "netboot.db"),

			MaxOpenConns: 25, // must be capped to 8 for SQLite
			MaxIdleConns: 5,
		},
	}

	gdb, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err != nil {
		t.Fatalf("InitDatabase = %v", err)
	}
	pool, err := gdb.DB()
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })

	if err := pool.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}
	// One writer at a time regardless of pool size, so a large pool buys
	// nothing and costs file descriptors.
	if got := pool.Stats().MaxOpenConnections; got != 8 {
		t.Errorf("MaxOpenConnections = %d, want the SQLite cap of 8", got)
	}
}

// A fresh container with a volume mounted at /data must just work. SQLite will
// not create a missing directory and reports the failure as "unable to open
// database file", which says nothing about the path being wrong.
func TestInitDatabaseCreatesSQLiteDirectory(t *testing.T) {
	nested := filepath.Join(t.TempDir(), "does", "not", "exist", "netboot.db")

	cfg := config.Config{
		App: config.AppConfig{Env: config.EnvDevelopment, LogFormat: "text"},
		Database: config.DatabaseConfig{
			Driver: config.DriverSQLite, Name: nested, MaxOpenConns: 4, MaxIdleConns: 2,
		},
	}

	gdb, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err != nil {
		t.Fatalf("InitDatabase = %v", err)
	}
	if pool, err := gdb.DB(); err == nil {
		t.Cleanup(func() { _ = pool.Close() })
	}
	if _, err := os.Stat(filepath.Dir(nested)); err != nil {
		t.Fatalf("the parent directory was not created: %v", err)
	}
}

func TestInitDatabaseRejectsUnknownDriver(t *testing.T) {
	cfg := config.Config{
		App:      config.AppConfig{LogFormat: "text"},
		Database: config.DatabaseConfig{Driver: "oracle", MaxOpenConns: 1},
	}

	_, err := initializers.InitDatabase(t.Context(), cfg, testLogger())
	if err == nil {
		t.Fatal("InitDatabase accepted an unknown driver")
	}
	if !strings.Contains(err.Error(), "oracle") {
		t.Errorf("error should name the driver: %v", err)
	}
}

// SQLite fails for local reasons and none of them get better by waiting, so it
// must not sit through the retry schedule before reporting.
func TestInitDatabaseDoesNotRetrySQLite(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Skipf("cannot make the directory read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if os.Geteuid() == 0 {
		t.Skip("running as root; a read-only directory is not read-only")
	}

	cfg := config.Config{
		App: config.AppConfig{LogFormat: "text"},
		Database: config.DatabaseConfig{
			Driver:         config.DriverSQLite,
			Name:           filepath.Join(dir, "sub", "netboot.db"),
			MaxOpenConns:   1,
			ConnectRetries: 20,
			ConnectBackoff: 5, // nanoseconds; the test would hang if retried
		},
	}

	if _, err := initializers.InitDatabase(t.Context(), cfg, testLogger()); err == nil {
		t.Fatal("InitDatabase succeeded against a read-only directory")
	}
}

// testLogger discards output: a passing test should print nothing, and these
// exercise paths that deliberately log warnings.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
