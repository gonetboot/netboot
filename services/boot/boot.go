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

// Package boot writes what a machine is sent: the script that tells it what to load, and what
// its installer asks for after that.
//
// What comes after the script of an install wipes a disk, with nobody in front of it. So the
// script is where whatever cannot go well has to be refused, while nothing is lost yet.
package boot

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/render"
)

// Editions says what an image of Windows can install, by the path that a boot entry has for
// its boot.wim. It has nothing to say of an image that is not on this server.
type Editions func(file string) ([]images.Edition, error)

// Drivers is an archive of the drivers for network cards that a system in such an image has, by
// its number, and the Windows PE beside it has not. What could not be had is the error.
type Drivers func(file string, number int) ([]byte, error)

// Added is such an archive, and beside it the drivers that people have added for a Windows on a
// processor, by its build. That is 0 for one that nobody knows it of.
type Added func(archive []byte, arch models.Arch, build int) ([]byte, error)

// Writer writes it.
type Writer struct {
	plans    *plan.Service
	renderer *render.Renderer
	editions Editions
	drivers  Drivers
	added    Added
	tools    fs.FS
}

// New makes one. The tools are the programs that Windows PE is given along: see
// build.WindowsPE.
func New(plans *plan.Service, renderer *render.Renderer, editions Editions, drivers Drivers, added Added, tools fs.FS) *Writer {
	return &Writer{plans: plans, renderer: renderer, editions: editions, drivers: drivers, added: added, tools: tools}
}

// Sent is what one machine is sent.
type Sent struct {
	*plan.Plan

	by     *Writer
	base   string
	values map[string]any
	wrong  error // why what it installs cannot be installed
}

// For works out what a machine is sent that reaches this server at base, such as
// http://10.20.0.5:8080.
func (w *Writer) For(ctx context.Context, what plan.For, base string) (*Sent, error) {
	p, err := w.plans.Make(ctx, what)
	if err != nil {
		return nil, err
	}
	s := &Sent{Plan: p, by: w, base: strings.TrimSuffix(base, "/"), values: p.Values()}
	s.values["base_url"] = s.base
	s.values["autoinstall_url"] = s.answersAt()
	s.values["report_url"] = s.base + "/install/" + p.Machine.Token + "/done"
	s.values["report_failed_url"] = s.base + "/install/" + p.Machine.Token + "/failed"
	if s.values["windows_sources"] = ""; p.Entry.Method == models.MethodWindows {
		if err := s.windows(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// answersAt is where a machine has its answer file from. It is the machine's token that is in
// there and not its number, because the file can have a password in it, and is given to
// whoever asks.
func (s *Sent) answersAt() string { return s.base + "/autoinstall/" + s.Machine.Token }

// at is the whole address of something that a boot entry has only the path of, when it is on
// this server. iPXE knows no other addresses.
func (s *Sent) at(location string) string {
	if strings.HasPrefix(location, "/") {
		return s.base + location
	}
	return location
}

// AnswerFile is what answers its installer.
func (s *Sent) AnswerFile(ctx context.Context) (string, error) {
	text, err := s.answers(ctx)
	if err != nil {
		return "", err
	}
	return swapped(text, s.hides(text)), nil
}

// hides is what is not sent the way that the file has it.
func (s *Sent) hides(text string) []swap {
	if s.Entry.Method != models.MethodWindows && s.Answers.File.Format != models.FormatUnattend {
		return nil
	}
	return passwords(text)
}

// answers is the answer file with all filled in, as whoever wrote it has it.
func (s *Sent) answers(ctx context.Context) (string, error) {
	file := s.Answers.File
	if file == nil {
		return "", apierr.NotFound("%s boots %s, and has no answer file for that.", s.Machine.Name, s.Entry.Name)
	}
	if s.Answers.Wrong != nil {
		return "", s.Answers.Wrong
	}
	if card := s.Unplaced(); card != nil {
		return "", apierr.Invalid("%s has the address %s, which is on none of the networks here. So nobody knows its netmask.", card.Name, card.Address)
	}
	if s.wrong != nil {
		return "", s.wrong
	}
	return s.fill(ctx, "The answer file "+file.Name, file.Body)
}

// FilledIn is what of AnswerFile was not written there, but is a value of the machine or a snippet.
func (s *Sent) FilledIn(ctx context.Context) []render.Filled {
	text, err := s.answers(ctx)
	if err != nil {
		return nil
	}
	all, hides := s.by.renderer.Trace(ctx, s.Answers.File.Body, s.values, text), s.hides(text)
	for i, f := range all {
		all[i].From, all[i].To = stretch(f.From, f.To, hides)
	}
	return all
}

// fill fills in a template. It takes what the template is called, for when it cannot be.
func (s *Sent) fill(ctx context.Context, what, body string) (string, error) {
	text, err := s.by.renderer.Render(ctx, body, s.values)
	mistake, ok := errors.AsType[*render.Mistake](err)
	if !ok {
		return text, err
	}
	why := mistake.Error()
	if mistake.Snippet == "" && !strings.Contains(body, "\n") {
		why = mistake.Why // Nobody has to be told which line it is of one.
	}
	return "", apierr.Invalid("%s can’t be filled in. %s", what, why).Because(mistake)
}
