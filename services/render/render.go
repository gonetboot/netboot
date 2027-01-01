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

// Package render fills in a template for one machine, which makes the file that the machine
// is sent.
//
// Templates are written in Jinja, as such files are elsewhere, so that one that somebody has
// already mostly works. What they can use is less than all of Jinja: a snippet takes the
// place of whatever else makes one template out of others.
//
// Nothing in a template reaches a file of the server's. A mistake in one is told with its
// line, in words for whoever wrote it, and neither stops the server nor keeps it busy nor
// fills its memory. That is no wall against somebody who means harm: whoever may write a
// template may have every machine wiped as well.
package render

import (
	"context"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

const (
	// longest is how long a file may take to fill in. An answer file takes a millisecond.
	longest = 5 * time.Second
	// largest is how much may come out of a template.
	largest = 8 << 20
	// mostSnippets is how many a file may be made of, each as often as it is included.
	mostSnippets = 256
	// room is what a template may hold, which is all that can be kept of one, and as much as
	// it may put aside under a name.
	room = models.BodySize
)

// Snippets finds what a template includes, by its name. A snippet that is not there is an
// apierr.NotFound.
type Snippets func(ctx context.Context, name string) (string, error)

// Renderer fills in templates.
type Renderer struct {
	snippets Snippets
	engine   *exec.Environment
	config   *config.Config
}

// New makes one.
func New(snippets Snippets) *Renderer {
	return &Renderer{snippets: snippets, engine: newEngine(), config: newConfig()}
}

// Render fills in a template with values. What is wrong with the template is a *Mistake, and
// any other error is this server's own.
func (r *Renderer) Render(ctx context.Context, body string, values map[string]any) (string, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, longest, tooSlow)
	defer cancel()
	f := &filling{Renderer: r, ctx: ctx, read: map[string]*file{}}
	if err := f.fill(body, values); err != nil {
		return "", err
	}
	return f.out.String(), nil
}

// Check says what is wrong with how a template is written, which can be known without a
// machine to fill it in for. Whether the snippets are there that it includes is not part of
// that.
func (r *Renderer) Check(body string) error {
	file, err := r.open("", body)
	if err != nil {
		return err
	}
	for _, t := range file.tags {
		if why := r.unknown(t); why != "" {
			return &Mistake{Line: t.line, Why: why}
		}
	}
	return nil
}

// asks is what a tag goes by a name for: | a filter, or is a test. What is in quotes only looks
// like it.
var asks = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\|\s*([A-Za-z_]\w*)|\bis\s+(?:not\s+)?([A-Za-z_]\w*)`)

// unknown is what a tag asks for that there is none of. The engine says so too, but only of a
// tag that it gets to, which for most is only on some machines.
func (r *Renderer) unknown(t tag) string {
	about := t.about
	if t.word == "filter" {
		about = "|" + about
	}
	for _, asked := range asks.FindAllStringSubmatch(about, -1) {
		switch filter, test := asked[1], asked[2]; {
		case filter != "" && !r.engine.Filters.Exists(filter):
			return fmt.Sprintf("There is no filter called “%s”.", filter)
		case test != "" && !r.engine.Tests.Exists(test):
			return fmt.Sprintf("There is no test called “%s”.", test)
		}
	}
	return ""
}

// file is a template or a snippet that can be read.
type file struct {
	body string // as the engine is to read it
	tags []tag
}

// open reads a file, whose name is empty for the template itself.
func (r *Renderer) open(name, body string) (_ *file, err error) {
	defer unlessItPanics(name, &err)
	tags, mistake := readTags(body)
	if mistake == nil {
		body = forEngine(body, tags)
		mistake = r.parse(body, tags)
	}
	if mistake != nil {
		mistake.Snippet = name
		return nil, mistake
	}
	return &file{body, tags}, nil
}

// filling is one template while it is filled in.
type filling struct {
	*Renderer
	ctx  context.Context
	read map[string]*file // what has been read by now, by its name
	out  strings.Builder

	turned   int // how much its loops may have written
	included int
	missing  *Mistake // the last snippet that was not there
	stopped  error    // why this cannot go on, where it is not the engine that says so
}

func (f *filling) fill(body string, values map[string]any) (err error) {
	defer unlessItPanics("", &err)
	if f.read[""], err = f.open("", body); err != nil {
		return err
	}
	template, err := exec.NewTemplate("", f.config, source{f, nil}, f.engine)
	if err != nil {
		return err
	}
	given := map[string]any{atEachTurn: f.turn}
	maps.Copy(given, values)
	err = template.Execute(f, exec.NewContext(given))
	switch {
	case f.stopped != nil: // which the engine passes over where a snippet may be missing
		return f.stopped
	case err != nil:
		return f.explain(err)
	default:
		return nil
	}
}

// goOn says why this has to stop, if it does.
func (f *filling) goOn() error {
	if f.stopped == nil && f.ctx.Err() != nil {
		f.stopped = context.Cause(f.ctx)
	}
	return f.stopped
}

// turn is asked by a loop each time before it goes round, with how much it may write then.
// What a loop writes does not always come out here: a filter has all of it first.
func (f *filling) turn(size int) error {
	const least = 100 // so that one that writes next to nothing ends as soon
	if f.turned += max(size, least); f.turned > largest {
		return errTurns
	}
	return f.goOn()
}

// Write takes what comes out of the template.
func (f *filling) Write(p []byte) (int, error) {
	if err := f.goOn(); err != nil {
		return 0, err
	}
	if f.out.Len()+len(p) > largest {
		f.stopped = tooLarge
		return 0, f.stopped
	}
	return f.out.Write(p)
}

// source is where the engine has its files from.
type source struct {
	*filling
	way []string // the snippets that are inside each other here, the innermost last
}

// Resolve and Inherit are for files in folders, where a name depends on where it is said.
func (s source) Resolve(name string) (string, error) { return name, nil }

// Inherit is the source for a snippet and for what it includes itself.
func (s source) Inherit(name string) (loaders.Loader, error) {
	return source{s.filling, append(slices.Clip(s.way), name)}, nil
}

// Read gives the engine the template or a snippet. What it says of an error is never seen.
func (s source) Read(name string) (io.Reader, error) {
	if len(s.way) > 0 {
		if err := s.include(name, s.way[:len(s.way)-1]); err != nil {
			return nil, err
		}
	}
	return strings.NewReader(s.read[name].body), nil
}

// include reads a snippet into what is there, by way of those that it is inside of.
func (s source) include(name string, way []string) error {
	if s.included++; s.included > mostSnippets {
		s.stopped = tooManySnippets
		return s.stopped
	}
	from := ""
	if len(way) > 0 {
		from = way[len(way)-1]
	}
	if slices.Contains(way, name) {
		s.stopped = &Mistake{Snippet: from, Line: s.read[from].includes(name), Why: "The snippet “" + name + "” includes itself."}
		return s.stopped
	}
	if s.read[name] != nil {
		return nil
	}

	body, err := s.snippets(s.ctx, name)
	if apierr.CodeOf(err) == apierr.CodeNotFound {
		s.missing = &Mistake{Snippet: from, Line: s.read[from].includes(name), Why: apierr.Message(err)}
		return s.missing
	}
	if err == nil {
		s.read[name], err = s.open(name, body)
	}
	s.stopped = err
	return err
}

// includes is the line of a file that includes a snippet.
func (f *file) includes(name string) int {
	i := slices.IndexFunc(f.tags, func(t tag) bool { return t.snippet == name })
	return f.tags[i].line
}
