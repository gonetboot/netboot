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

package initializers

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
)

const (
	// connectFor is how long a database server is waited for. One that starts beside this
	// server, in compose or in Kubernetes, is rarely ready first.
	connectFor = 30 * time.Second
	// connectEvery is how long to wait between one attempt and the next.
	connectEvery = 2 * time.Second
	// pingFor bounds one attempt, or a host that drops packets would hold it for minutes.
	pingFor = 5 * time.Second

	// connections is how many may be open at once, and idle how many of them are kept for the
	// next one. It takes two at least: the lock that keeps two servers from migrating at once is
	// held on one of its own, while the migrations run on another.
	connections = 25
	idle        = 5
	// idleFor is how long one of those to a server is kept. A firewall or a proxy on the way lets
	// go of an idle one without a word: some after five minutes, and HAProxy as Debian sets it up
	// after 50 seconds.
	idleFor = 45 * time.Second
)

// InitDatabase opens the database and waits for it to answer.
func InitDatabase(ctx context.Context, cfg config.Database, log *slog.Logger) (*gorm.DB, error) {
	log.Info("opening the database", "engine", cfg.Engine, "host", cfg.Host, "name", cfg.Name)
	if cfg.Engine == db.SQLite {
		if err := makeFile(cfg.Name); err != nil {
			return nil, err
		}
	}
	return open(ctx, cfg, connectFor, log)
}

// FindDatabase opens the database that a server has made, for a command that works beside it. It
// makes none, because an empty one in the wrong folder would look like a server with nothing on
// it. And it asks once, because somebody is waiting.
func FindDatabase(ctx context.Context, cfg config.Database) (*gorm.DB, error) {
	if cfg.Engine == db.SQLite {
		// Of a file that is somebody else's, SQLite only says that it cannot open it.
		file, err := os.OpenFile(cfg.Name, os.O_RDWR, 0)
		if err != nil {
			return nil, err
		}
		_ = file.Close()
	}
	return open(ctx, cfg, 0, slog.New(slog.DiscardHandler))
}

func open(ctx context.Context, cfg config.Database, wait time.Duration, log *slog.Logger) (*gorm.DB, error) {
	if cfg.Engine == db.MySQL {
		// GORM asks this one for its version as it opens it, so it has to answer before that.
		first, err := sql.Open("mysql", cfg.DSN())
		if err != nil {
			return nil, whyNot(cfg, err)
		}
		err = connect(ctx, first, cfg, wait, log)
		_ = first.Close()
		if err != nil {
			return nil, err
		}
	}
	gdb, err := db.Open(cfg.Engine, cfg.DSN(), queryLog{log.With("component", "database")})
	if err != nil {
		return nil, whyNot(cfg, err)
	}
	pool, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("open the database: %w", err)
	}
	pool.SetMaxOpenConns(connections)
	pool.SetMaxIdleConns(idle)
	pool.SetConnMaxLifetime(time.Hour)
	if cfg.Engine != db.SQLite {
		pool.SetConnMaxIdleTime(idleFor)
	}

	if err := connect(ctx, pool, cfg, wait, log); err != nil {
		_ = pool.Close()
		return nil, err
	}
	return gdb, nil
}

// CloseDatabase lets go of one that InitDatabase or FindDatabase has opened.
func CloseDatabase(gdb *gorm.DB) {
	if pool, err := gdb.DB(); err == nil {
		_ = pool.Close()
	}
}

type pinger interface{ PingContext(context.Context) error }

// connect tries for a while until the database answers, and at least once.
//
// A file is tried once: what is wrong with it is a path or a permission, and no waiting mends
// that.
func connect(ctx context.Context, pool pinger, cfg config.Database, wait time.Duration, log *slog.Logger) error {
	deadline := time.Now().Add(wait)
	for {
		attempt, cancel := context.WithTimeout(ctx, pingFor)
		err := pool.PingContext(attempt)
		cancel()
		if err == nil {
			return nil
		}
		if cfg.Engine == db.SQLite {
			return whyNot(cfg, err)
		}
		if time.Now().Add(connectEvery).After(deadline) {
			return fmt.Errorf("the database at %s:%s does not answer: %w", cfg.Host, cfg.Port, err)
		}
		log.Warn("the database does not answer yet", "error", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(connectEvery):
		}
	}
}

// whyNot says what to look at. What SQLite says of a folder it may not write to is that it is
// out of memory, which leads nobody to the folder.
func whyNot(cfg config.Database, err error) error {
	if cfg.Engine != db.SQLite {
		return fmt.Errorf("open the database: %w", err)
	}
	return fmt.Errorf("open the database in %s, which this server has to be able to write to, "+
		"and to the folder it is in: %w", cfg.Name, err)
}

// makeFile makes the file of a database, and the folder that it is in. SQLite makes no folder,
// and a file that everybody on this computer can read. There is more in it than they are to
// know: what a machine is told when it is installed has passwords in it. What SQLite puts beside
// the file can be read by whoever can read that.
func makeFile(file string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return fmt.Errorf("make the folder for the database: %w", err)
	}
	made, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // whoever runs the server says where
	if err != nil {
		return nil //nolint:nilerr // it is there, or SQLite is about to say what is wrong with it
	}
	return made.Close()
}
