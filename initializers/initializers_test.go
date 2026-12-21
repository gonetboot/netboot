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
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestLoadEnv(t *testing.T) {
	dir := t.TempDir()
	check.OK(t, LoadEnv(filepath.Join(dir, "none")))

	file := filepath.Join(dir, ".env")
	check.OK(t, os.WriteFile(file, []byte("NETBOOT_TEST_FILE=from the file\nNETBOOT_TEST_BOTH=from the file\n"), 0o600))
	t.Setenv("NETBOOT_TEST_BOTH", "from the environment")
	t.Setenv("NETBOOT_TEST_FILE", "") // so that it is put back afterwards
	check.OK(t, os.Unsetenv("NETBOOT_TEST_FILE"))
	check.OK(t, LoadEnv(file))
	check.Equal(t, "what only the file has", os.Getenv("NETBOOT_TEST_FILE"), "from the file")
	check.Equal(t, "what both have", os.Getenv("NETBOOT_TEST_BOTH"), "from the environment")

	check.Fails(t, LoadEnv(dir), dir)
	check.OK(t, os.WriteFile(file, []byte("NETBOOT_TEST_NUL=\x00\n"), 0o600)) // which no variable can have
	check.Fails(t, LoadEnv(file), file)
}

// It is what systemd makes of it that the server has, so a password must not be another one here.
func TestLoadServiceEnv(t *testing.T) {
	dir := t.TempDir()
	check.OK(t, LoadServiceEnv(filepath.Join(dir, "none")))
	check.Fails(t, LoadServiceEnv(dir), dir)

	want := map[string]string{
		"NETBOOT_TEST_PLAIN": "pa$SWORD", "NETBOOT_TEST_ESCAPED": "pa$SWORD", "NETBOOT_TEST_SINGLE": "pa$SWORD ${HOME}",
		"NETBOOT_TEST_DOUBLE": `a "$HOME"`, "NETBOOT_TEST_NONE": "", "NETBOOT_TEST_SET": "in the environment",
	}
	for name := range want {
		t.Setenv(name, "in the environment") // so that it is put back afterwards
		if name != "NETBOOT_TEST_SET" {
			check.OK(t, os.Unsetenv(name))
		}
	}
	file := filepath.Join(dir, "netboot.env")
	check.OK(t, os.WriteFile(file, []byte(`# a comment
NETBOOT_TEST_PLAIN=pa$SWORD
NETBOOT_TEST_ESCAPED=pa\$SWORD
NETBOOT_TEST_SINGLE='pa$SWORD ${HOME}'
NETBOOT_TEST_DOUBLE="a \"$HOME\""

NETBOOT_TEST_NONE=
NETBOOT_TEST_SET=in the file
`), 0o600))
	check.OK(t, LoadServiceEnv(file))
	for name, value := range want {
		check.Equal(t, name, os.Getenv(name), value)
	}

	check.OK(t, os.WriteFile(file, []byte("this is something else\n"), 0o600))
	check.Fails(t, LoadServiceEnv(file), file)
}

func TestNewLogger(t *testing.T) {
	was := slog.Default()
	t.Cleanup(func() { slog.SetDefault(was) })

	var text, json bytes.Buffer
	log, book := NewLogger(false, &text)
	log.Debug("nobody asked")
	check.Equal(t, "what is logged below its level", text.String(), "")
	book.Level.Set(slog.LevelDebug)
	log.Debug("now they do", "machine", "web-01")
	check.Contains(t, text.String(), `msg="now they do" machine=web-01`)
	lines, _ := book.Lines(logbook.Look{Level: slog.LevelDebug, Limit: 10})
	check.Equal(t, "what is kept of it", []string{lines[0].Message, lines[0].Details}, []string{"now they do", "machine=web-01"})

	NewLogger(true, &json)
	slog.Warn("from a library")
	check.Contains(t, json.String(), `"msg":"from a library"`)
}

func TestQueriesAreLoggedByHowTheyWent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		took time.Duration
		err  error
		want string
	}{
		"a good one":               {0, nil, `level=DEBUG msg=query`},
		"one that found nothing":   {0, gorm.ErrRecordNotFound, `level=DEBUG msg=query`},
		"one that was given up on": {0, context.Canceled, `level=DEBUG msg=query`},
		"one that failed":          {0, errors.New("no such table"), `level=ERROR msg="query failed"`},
		"one that took long":       {time.Second, nil, `level=WARN msg="slow query"`},
	} {
		var out bytes.Buffer
		q := queryLog{slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))}
		q.Trace(t.Context(), time.Now().Add(-c.took), func() (string, int64) { return "SELECT 1", 1 }, c.err)
		if !strings.Contains(out.String(), c.want) {
			t.Errorf("%s: %s, want %s", name, out.String(), c.want)
		}
	}

	var out bytes.Buffer
	q := queryLog{slog.New(slog.NewTextHandler(&out, nil))}
	q.Trace(t.Context(), time.Now(), func() (string, int64) { t.Error("this need not be worked out"); return "", 0 }, nil)
	q.Info(t.Context(), "one %d", 1)
	q.LogMode(0).Warn(t.Context(), "two %d", 2)
	q.Error(t.Context(), "three %d", 3)
	for _, want := range []string{"one 1", "two 2", "three 3"} {
		check.Contains(t, out.String(), want)
	}
}

func TestValuesStayOutOfTheLog(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	gdb, err := InitDatabase(t.Context(), config.Database{Engine: db.SQLite, Name: filepath.Join(t.TempDir(), "deep", "er", "n.db")}, log)
	check.OK(t, err)
	check.OK(t, gdb.Exec("SELECT ?", "a password").Error)
	check.Contains(t, out.String(), "SELECT ?")
	check.Lacks(t, out.String(), "a password")
	pool, err := gdb.DB()
	check.OK(t, err)
	check.OK(t, pool.Close())
}

func TestInitDatabaseSaysWhatIsWrongWithAFile(t *testing.T) {
	t.Parallel()
	dir, log := t.TempDir(), slog.New(slog.DiscardHandler)
	_, err := InitDatabase(t.Context(), config.Database{Engine: db.SQLite, Name: dir}, log)
	check.Fails(t, err, dir, "write to")

	file := filepath.Join(dir, "file")
	check.OK(t, os.WriteFile(file, nil, 0o600))
	_, err = InitDatabase(t.Context(), config.Database{Engine: db.SQLite, Name: filepath.Join(file, "n.db")}, log)
	check.Fails(t, err, "make the folder")

	_, err = InitDatabase(t.Context(), config.Database{Engine: "oracle"}, log)
	check.Fails(t, err, "oracle")
}

func TestOnlyWhoeverRunsItCanReadTheDatabase(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "made", "netboot.db")
	open := func() *gorm.DB {
		gdb, err := InitDatabase(t.Context(), config.Database{Engine: db.SQLite, Name: file}, slog.New(slog.DiscardHandler))
		check.OK(t, err)
		pool, err := gdb.DB()
		check.OK(t, err)
		t.Cleanup(func() { check.OK(t, pool.Close()) })
		return gdb
	}
	check.OK(t, open().Exec("CREATE TABLE secrets (word TEXT)").Error)
	for _, name := range []string{file, file + "-wal", file + "-shm"} {
		about, err := os.Stat(name)
		check.OK(t, err)
		check.Equal(t, "who may read "+filepath.Base(name), about.Mode().Perm(), os.FileMode(0o600))
	}

	// Somebody who lets a group read it, for a backup, goes on doing that.
	check.OK(t, os.Chmod(file, 0o640)) //nolint:gosec // which is what this is about
	open()
	about, err := os.Stat(file)
	check.OK(t, err)
	check.Equal(t, "who may read one that was there", about.Mode().Perm(), os.FileMode(0o640))
}

// pool answers after it has been asked a number of times.
type pool struct{ silent int }

func (p *pool) PingContext(context.Context) error {
	if p.silent--; p.silent >= 0 {
		return errors.New("connection refused")
	}
	return nil
}

func TestConnectWaitsForAServer(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.DiscardHandler)
	check.OK(t, connect(t.Context(), &pool{silent: 1}, config.Database{Engine: db.Postgres}, connectFor, log))

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	err := connect(ctx, &pool{silent: 1000}, config.Database{Engine: db.Postgres}, connectFor, log)
	check.True(t, "it stops when the server is told to", errors.Is(err, context.DeadlineExceeded))

	ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err = InitDatabase(ctx, config.Database{Engine: db.MySQL, Host: "127.0.0.1", Port: "1", User: "n", Name: "n"}, log)
	check.True(t, "MySQL is waited for as well", errors.Is(err, context.DeadlineExceeded))
}

func TestFindDatabaseMakesNoneAndDoesNotWait(t *testing.T) {
	t.Parallel()
	cfg := config.Database{Engine: db.SQLite, Name: filepath.Join(t.TempDir(), "deep", "n.db")}
	_, err := FindDatabase(t.Context(), cfg)
	check.True(t, "it is not there", errors.Is(err, os.ErrNotExist))
	_, err = os.Stat(filepath.Dir(cfg.Name))
	check.True(t, "nor is a folder for it", errors.Is(err, os.ErrNotExist))

	made, err := InitDatabase(t.Context(), cfg, slog.New(slog.DiscardHandler))
	check.OK(t, err)
	found, err := FindDatabase(t.Context(), cfg)
	check.OK(t, err)
	for _, gdb := range []*gorm.DB{made, found} {
		pool, err := gdb.DB()
		check.OK(t, err)
		check.OK(t, pool.Close())
	}

	for _, engine := range []string{db.Postgres, db.MySQL} {
		began := time.Now()
		_, err = FindDatabase(t.Context(), config.Database{Engine: engine, Host: "127.0.0.1", Port: "1", User: "n", Name: "n"})
		check.Fails(t, err, "the database at 127.0.0.1:1 does not answer")
		check.True(t, "it does not try again", time.Since(began) < connectEvery)
	}
}
