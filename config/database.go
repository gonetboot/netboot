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
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/gonetboot/netboot/utils"
)

// Supported database drivers. These are the canonical spellings; normalizeDriver
// maps the common aliases onto them.
const (
	DriverSQLite   = "sqlite"
	DriverMySQL    = "mysql"
	DriverPostgres = "postgres"
)

// DatabaseConfig covers the connection to whichever engine is in use.
type DatabaseConfig struct {
	Driver   string
	Host     string
	Port     string
	Name     string
	User     string
	Password string
	SSLMode  string

	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration

	// ConnectRetries is how many times to retry the initial connection beyond
	// the first attempt. It exists for compose and Kubernetes, where the server
	// routinely starts before its database is accepting connections.
	ConnectRetries int
	ConnectBackoff time.Duration

	// SlowQueryThreshold is the duration above which a query is logged at warn.
	SlowQueryThreshold time.Duration
}

// loadDatabase reads the database settings.
func loadDatabase() DatabaseConfig {
	return DatabaseConfig{
		Driver:   normalizeDriver(utils.GetEnv("DB_DRIVER", DriverSQLite)),
		Host:     utils.GetEnv("DB_HOST", "127.0.0.1"),
		Port:     utils.GetEnv("DB_PORT", ""),
		Name:     utils.GetEnv("DB_NAME", "netboot.db"),
		User:     utils.GetEnv("DB_USER", ""),
		Password: utils.GetEnv("DB_PASSWORD", ""),
		SSLMode:  utils.GetEnv("DB_SSLMODE", "disable"),

		MaxOpenConns:    utils.GetEnvAsInt("DB_MAX_OPEN_CONNS", 25),
		MaxIdleConns:    utils.GetEnvAsInt("DB_MAX_IDLE_CONNS", 5),
		ConnMaxLifetime: utils.GetEnvAsDuration("DB_CONN_MAX_LIFETIME", time.Hour),
		ConnMaxIdleTime: utils.GetEnvAsDuration("DB_CONN_MAX_IDLE_TIME", 10*time.Minute),

		ConnectRetries: utils.GetEnvAsInt("DB_CONNECT_RETRIES", 5),
		ConnectBackoff: utils.GetEnvAsDuration("DB_CONNECT_BACKOFF", 2*time.Second),

		SlowQueryThreshold: utils.GetEnvAsDuration("DB_SLOW_QUERY_THRESHOLD", 200*time.Millisecond),
	}
}

func (d DatabaseConfig) validate() error {
	switch d.Driver {
	case DriverSQLite:
		if d.Name == "" {
			return errors.New("DB_NAME must be set: on SQLite it is the path to the database file")
		}
		// A relative path is resolved against the working directory, which for
		// a systemd unit or a container is rarely where anyone expects.
		if !filepath.IsAbs(d.Name) && strings.Contains(d.Name, string(filepath.Separator)) {
			return fmt.Errorf("DB_NAME %q is a relative path with directories in it; use an absolute path or a bare filename", d.Name)
		}

	case DriverMySQL, DriverPostgres:
		if d.Host == "" {
			return errors.New("DB_HOST must be set")
		}
		if d.Name == "" {
			return errors.New("DB_NAME must be set")
		}
		if d.User == "" {
			return errors.New("DB_USER must be set")
		}

	default:
		return fmt.Errorf("DB_DRIVER must be one of %q, %q, %q (or an alias such as mariadb or postgresql), got %q",
			DriverSQLite, DriverMySQL, DriverPostgres, d.Driver)
	}

	if d.MaxOpenConns < 1 {
		return fmt.Errorf("DB_MAX_OPEN_CONNS must be at least 1, got %d", d.MaxOpenConns)
	}
	if d.MaxIdleConns < 0 {
		return fmt.Errorf("DB_MAX_IDLE_CONNS cannot be negative, got %d", d.MaxIdleConns)
	}
	// More idle connections than the pool may open is not an error in
	// database/sql — it silently reduces MaxIdleConns to match — but it always
	// means one of the two numbers is not what the operator intended.
	if d.MaxIdleConns > d.MaxOpenConns {
		return fmt.Errorf("DB_MAX_IDLE_CONNS (%d) cannot exceed DB_MAX_OPEN_CONNS (%d)", d.MaxIdleConns, d.MaxOpenConns)
	}
	if d.ConnectRetries < 0 {
		return fmt.Errorf("DB_CONNECT_RETRIES cannot be negative, got %d", d.ConnectRetries)
	}
	return nil
}

// DSN builds the connection string for the configured driver.
func (d DatabaseConfig) DSN() string { return d.buildDSN(d.Password) }

// Redacted returns the DSN with the password replaced, for logging.
//
// The server logs which database it is connecting to on every start, and that
// line is the one most likely to be pasted into an issue. It must never be able
// to carry a credential.
func (d DatabaseConfig) Redacted() string {
	if d.Password == "" {
		return d.buildDSN("")
	}
	return d.buildDSN("xxxxx")
}

func (d DatabaseConfig) buildDSN(password string) string {
	switch d.Driver {
	case DriverSQLite:
		// busy_timeout turns "database is locked" into a wait. journal_mode=WAL
		// lets reads proceed during a write. foreign_keys is off by default in
		// SQLite and has to be asked for per connection, and synchronous=NORMAL
		// is safe under WAL.
		return d.Name + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)" +
			"&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"

	case DriverMySQL:
		port := d.Port
		if port == "" {
			port = "3306"
		}
		// parseTime makes the driver return time.Time rather than []byte, and
		// loc=UTC with a UTC NowFunc on the GORM side keeps timestamps in UTC
		// end to end regardless of the host's timezone.
		return fmt.Sprintf(
			"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s&readTimeout=30s&writeTimeout=30s",
			d.User, password, d.Host, port, d.Name,
		)

	case DriverPostgres:
		port := d.Port
		if port == "" {
			port = "5432"
		}
		sslMode := d.SSLMode
		if sslMode == "" {
			sslMode = "disable"
		}
		// URL form rather than keyword/value, so a password containing spaces
		// or quotes survives without needing escaping rules nobody remembers.
		u := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(d.User, password),
			Host:   net.JoinHostPort(d.Host, port),
			Path:   "/" + d.Name,
		}
		q := url.Values{}
		q.Set("sslmode", sslMode)
		q.Set("TimeZone", "UTC")
		u.RawQuery = q.Encode()
		return u.String()

	default:
		return ""
	}
}

// normalizeDriver maps the names people actually type onto the three the code
// branches on. MariaDB speaks the MySQL protocol and uses the same dialector,
// so it is not a separate driver here even though it is a separate engine.
func normalizeDriver(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "sqlite", "sqlite3", "file":
		return DriverSQLite
	case "mysql", "mariadb":
		return DriverMySQL
	case "postgres", "postgresql", "pgsql", "pg":
		return DriverPostgres
	default:
		return strings.ToLower(strings.TrimSpace(v))
	}
}
