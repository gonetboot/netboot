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

package logbook_test

import (
	"bytes"
	"cmp"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport/check"
)

// open is a book with a logger that writes to it, and to what comes last.
func open() (*logbook.Book, *slog.Logger, *bytes.Buffer) {
	var out bytes.Buffer
	book := &logbook.Book{}
	return book, slog.New(book.Keep(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: &book.Level}))), &out
}

func says(lines []logbook.Line) []string {
	out := []string{}
	for _, l := range lines {
		out = append(out, strings.TrimSpace(logbook.LevelName(l.Level)+": "+l.Message+" "+l.Details))
	}
	return out
}

func TestTheNewestLinesComeFirst(t *testing.T) {
	t.Parallel()
	book, log, out := open()
	log.Debug("too much to say")
	log.Info("a machine asked to boot", "machine", "web-01", "mac", "52:54:00:12:34:56")
	log.With("user", "alice").WithGroup("media").With("size", 7).Warn("fetching is slow", "name", "Debian 13")
	log.WithGroup("").Error("the disk is full")

	lines, bad := book.Lines(logbook.Look{Level: slog.LevelDebug, Limit: 10})
	check.Equal(t, "what was said", says(lines), []string{
		"error: the disk is full",
		`warn: fetching is slow user=alice media.size=7 media.name="Debian 13"`,
		"info: a machine asked to boot machine=web-01 mac=52:54:00:12:34:56",
	})
	check.Equal(t, "how much of it is bad", bad, 2)
	check.Equal(t, "their numbers", []uint64{lines[0].Number, lines[2].Number}, []uint64{3, 1})
	check.True(t, "each has its time", !lines[0].At.IsZero())
	check.Equal(t, "what went on to the log", strings.Count(out.String(), "\n"), 3)
}

func TestLinesAreLookedForByWhatTheySay(t *testing.T) {
	t.Parallel()
	book, log, _ := open()
	log.Info("request", "path", "/")
	log.Info("a machine asked to boot", "machine", "WEB-01")
	log.Warn("a machine has no address", "machine", "web-02")
	log.Error("request", "path", "/web-02")

	for name, c := range map[string]struct {
		look logbook.Look
		want []string
		bad  int
	}{
		"in its details, in any case": {
			logbook.Look{Search: " web-0", Limit: 9, Without: "request"},
			[]string{"warn: a machine has no address machine=web-02", "info: a machine asked to boot machine=WEB-01"}, 1,
		},
		"in its message":        {logbook.Look{Search: "ADDRESS", Limit: 9}, []string{"warn: a machine has no address machine=web-02"}, 1},
		"only what is bad":      {logbook.Look{Level: slog.LevelWarn, Limit: 1}, []string{"error: request path=/web-02"}, 2},
		"what nobody ever said": {logbook.Look{Search: "db-01", Limit: 9}, []string{}, 0},
	} {
		lines, bad := book.Lines(c.look)
		check.Equal(t, name, says(lines), c.want)
		check.Equal(t, name+", and how much of it is bad", bad, c.bad)
	}
}

func TestWhatMachinesDoWhileTheyBootIsAlwaysWrittenDown(t *testing.T) {
	t.Parallel()
	book, log, out := open()
	book.Level.Set(slog.LevelError)
	boots := logbook.Boots(log).With("part", "tftp")
	boots.Debug("a flood")
	boots.WithGroup("file").Info("served", "name", "ipxe.efi")
	boots.Warn("not served", "file", "pxe.efi")
	log.Info("settings were changed")
	log.Error("the disk is full")

	lines, bad := book.Lines(logbook.Look{Level: slog.LevelDebug, Limit: 9})
	check.Equal(t, "what was said", says(lines), []string{
		"error: the disk is full", "warn: not served part=tftp file=pxe.efi", "info: served part=tftp file.name=ipxe.efi",
	})
	check.Equal(t, "how much of it is bad", bad, 2)
	check.Equal(t, "what went on to the log", strings.Count(out.String(), "\n"), 3)

	lines, bad = book.Lines(logbook.Look{Level: slog.LevelDebug, Limit: 9, Boots: true})
	check.Equal(t, "what of it is about machines that boot", says(lines), []string{
		"warn: not served part=tftp file=pxe.efi", "info: served part=tftp file.name=ipxe.efi",
	})
	check.Equal(t, "how much of all of it is bad", bad, 2)

	book.Level.Set(slog.LevelDebug)
	boots.Debug("a flood")
	lines, _ = book.Lines(logbook.Look{Level: slog.LevelDebug, Limit: 1})
	check.Equal(t, "what is only for somebody who wants to know more", says(lines), []string{"debug: a flood part=tftp"})
}

func TestOnlyTheLastThousandsAreKept(t *testing.T) {
	t.Parallel()
	book, log, _ := open()
	for i := range 5003 {
		log.Info("line", "i", i)
	}
	lines, _ := book.Lines(logbook.Look{Limit: 10000})
	check.Equal(t, "how many there are", len(lines), 5000)
	check.Equal(t, "the newest and the oldest", []string{lines[0].Details, lines[4999].Details}, []string{"i=5002", "i=3"})
}

func TestAFloodOfRequestsLeavesWhatMachinesDid(t *testing.T) {
	t.Parallel()
	book, log, _ := open()
	boots := logbook.Boots(log)
	boots.Info("a machine was told to install")
	log.Info("settings were changed")
	for range 5000 {
		log.Info("request")
	}
	boots.Info("a machine finished installing")
	lines, _ := book.Lines(logbook.Look{Limit: 9, Without: "request"})
	check.Equal(t, "what else there is", says(lines), []string{"info: a machine finished installing", "info: a machine was told to install"})
	lines, _ = book.Lines(logbook.Look{Limit: 10000})
	check.Equal(t, "how many there are of both", len(lines), 5002)
	check.True(t, "the newest is first", slices.IsSortedFunc(lines, func(a, b logbook.Line) int { return cmp.Compare(b.Number, a.Number) }))
}

func TestALongLineIsCut(t *testing.T) {
	t.Parallel()
	book, log, _ := open()
	log.Info(strings.Repeat("é", 5000), "path", strings.Repeat("a", 5000))
	lines, _ := book.Lines(logbook.Look{Limit: 1})
	check.True(t, "its message is cut", len(lines[0].Message) < 2010 && strings.HasSuffix(lines[0].Message, "é…"))
	check.True(t, "so are its details", len(lines[0].Details) < 2010 && strings.HasSuffix(lines[0].Details, "a…"))
}

func TestManyWriteAtOnce(t *testing.T) {
	t.Parallel()
	book, log, _ := open()
	var all sync.WaitGroup
	for who := range 8 {
		all.Go(func() {
			mine := log.With("who", who)
			for i := range 100 {
				mine.Info("line", "i", i)
				book.Lines(logbook.Look{Limit: 1})
			}
		})
	}
	all.Wait()
	lines, _ := book.Lines(logbook.Look{Limit: 1000})
	seen := map[string]bool{}
	for _, l := range lines {
		seen[l.Details] = true
	}
	check.Equal(t, "how many different ones there are", len(seen), 800)
	check.True(t, "none is mixed up with another", seen[fmt.Sprintf("who=%d i=%d", 7, 99)])
}
