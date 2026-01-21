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

// Package logbook keeps the last lines of the log, for the page that shows them.
//
// It is no place to keep a log: that goes to standard output, for whatever collects it. This
// is for somebody who wants to know why a machine did not boot, from the page they are on
// already, without going to the server's own screen.
package logbook

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const (
	// kept is how many lines there are at most, which is a few hours of a busy server.
	kept = 5000

	// longest is how much of a line is kept. An address somebody asks for is part of one, and
	// may be as long as they like.
	longest = 2000
)

// Line is one of them.
type Line struct {
	Number  uint64 // which goes up by one with each
	At      time.Time
	Level   slog.Level
	Message string
	Details string // what the message is about, as in machine=web-01
}

// Book is the last lines, and how bad something has to be to be written down at all.
type Book struct {
	// Level can be changed while the server runs.
	Level slog.LevelVar

	mu    sync.Mutex
	lines []Line // a ring, once it is full
	next  uint64
}

// Keep has a book copy what goes to another handler.
func (b *Book) Keep(next slog.Handler) slog.Handler {
	h := &handler{book: b, next: next, words: &words{}}
	h.details = slog.NewTextHandler(&h.words.text, &slog.HandlerOptions{ReplaceAttr: onlyDetails})
	return h
}

// Look says which lines somebody wants to see.
type Look struct {
	Level   slog.Level // and worse
	Search  string     // what a line has to say somewhere, in any case
	Without string     // leaves out the lines with this message, of which there are a great many
	Limit   int
}

// Lines is the newest of those, newest first, and how many of all that match are warnings and
// errors.
func (b *Book) Lines(look Look) (lines []Line, bad int) {
	search := strings.ToLower(strings.TrimSpace(look.Search))

	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range uint64(len(b.lines)) {
		line := b.lines[(b.next-1-i)%kept]
		if (look.Without != "" && line.Message == look.Without) || !line.says(search) {
			continue
		}
		if line.Level >= slog.LevelWarn {
			bad++
		}
		if line.Level >= look.Level && len(lines) < look.Limit {
			lines = append(lines, line)
		}
	}
	return lines, bad
}

func (l Line) says(search string) bool {
	return search == "" || strings.Contains(strings.ToLower(l.Message+" "+l.Details), search)
}

func (b *Book) add(line Line) {
	b.mu.Lock()
	defer b.mu.Unlock()
	line.Number = b.next + 1
	if len(b.lines) < kept {
		b.lines = append(b.lines, line)
	} else {
		b.lines[b.next%kept] = line
	}
	b.next++
}

// handler copies what goes through it into a book.
type handler struct {
	book *Book
	next slog.Handler

	// details writes what a line says besides its message, the way it would be in a log of
	// text. It writes to words, one line at a time.
	details slog.Handler
	words   *words
}

type words struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func onlyDetails(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) == 0 && (attr.Key == slog.TimeKey || attr.Key == slog.LevelKey || attr.Key == slog.MessageKey) {
		return slog.Attr{}
	}
	return attr
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	h.book.add(Line{
		At: record.Time, Level: record.Level, Message: cut(record.Message), Details: cut(h.words.of(ctx, h.details, record)),
	})
	return h.next.Handle(ctx, record)
}

func (w *words) of(ctx context.Context, details slog.Handler, record slog.Record) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.text.Reset()
	_ = details.Handle(ctx, record) // It writes to memory, which does not fail.
	return strings.TrimSpace(w.text.String())
}

func cut(text string) string {
	if len(text) <= longest {
		return text
	}
	return strings.ToValidUTF8(text[:longest], "") + "…"
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	other := *h
	other.next, other.details = h.next.WithAttrs(attrs), h.details.WithAttrs(attrs)
	return &other
}

func (h *handler) WithGroup(name string) slog.Handler {
	other := *h
	other.next, other.details = h.next.WithGroup(name), h.details.WithGroup(name)
	return &other
}

// LevelName is how a level is written where a program reads it.
func LevelName(level slog.Level) string { return strings.ToLower(level.String()) }
