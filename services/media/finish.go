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

package media

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/names"
)

// finish has machines fetch what came of a system, and boot it.
func (s *Service) finish(j *job, system catalogue.System, r *result) error {
	m := j.media
	from := s.Store.onItsWay(m.ID, made)
	// The power can fail as soon as somebody reads that it is here. What is only in the memory by
	// then would be lost, and nobody would notice that before a machine does.
	if err := s.Store.flush(from); err != nil {
		return err
	}
	if system.Bootloader {
		// Somebody may have put files of their own beside these.
		if err := place(r.names, from, s.Store.folder(m.Slug), os.Rename); err != nil {
			return err
		}
	} else {
		if err := s.giveWay(j); err != nil {
			return err
		}
		if err := s.insist(j, func(ctx context.Context) error { return s.bring(ctx, j, r) }); err != nil {
			return err
		}
		if err := s.Store.publish(m.ID, m.Slug); err != nil {
			if j.entry != 0 {
				err = errors.Join(err, s.Entries.Delete(context.WithoutCancel(j.ctx), j.entry)) // It would boot nothing.
			}
			return err
		}
	}
	// It is written down by now, but not that this is its place. When that fails, it is here all the same.
	_ = s.Store.flush(s.Store.folder(m.Slug))
	m.Origin, m.Again = m.Coming(), nil
	m.Files, m.Bytes, m.Note = r.files, r.bytes, strings.Join(r.notes, " ")
	m.State, m.Came, m.All, m.EndedAt = models.MediaReady, j.came, j.all, new(db.Now())
	if err := s.insist(j, func(ctx context.Context) error { return s.DB.WithContext(ctx).Select("*").Updates(&m).Error }); err != nil {
		return err
	}
	if err := s.Store.forget(m.ID); err != nil {
		s.Log.WarnContext(j.ctx, "what is not needed any more of a system could not be deleted", "system", m.Name, "error", err)
	}
	return nil
}

// giveWay returns once what came of a system can take the place of what is here of it.
func (s *Service) giveWay(j *job) error {
	for waited := false; ; waited = true {
		if j.ctx.Err() != nil {
			return context.Cause(j.ctx)
		}
		var by usedBy
		var at []string
		err := s.insist(j, func(ctx context.Context) error {
			uses, err := s.uses(ctx)
			if err != nil {
				return err
			}
			by = uses[j.media.Slug]
			// An installer goes on fetching from an image until it is done, and the next one has other
			// packages. What is here from a mirror is only what a machine starts from, which it has in
			// a few seconds.
			if j.media.Here() && j.from() != models.MediaMirror {
				at, err = installs.At(s.DB.WithContext(ctx), by.ids()...)
			}
			return err
		})
		if err != nil {
			return err
		}
		if err := s.suffices(j, by); err != nil {
			return err
		}
		j.waitFor(at)
		if at == nil {
			return nil
		}
		if !waited {
			s.Log.InfoContext(j.ctx, "a system waits until machines are done that install from what is here of it",
				"system", j.media.Name, "machines", names.Some(at))
		}
		select {
		case <-j.ctx.Done():
		case <-time.After(s.pause):
		}
	}
}

// suffices refuses what came of a system when a boot entry loads something that this does not
// have. Machines would stop at that, on a screen that nobody looks at.
func (s *Service) suffices(j *job, by usedBy) error {
	tree, err := images.Open(s.Store.onItsWay(j.media.ID, made))
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	for _, entry := range by {
		needs := entry.loads
		for _, name := range entry.mentions {
			if s.Store.hands(j.media.Slug, name) {
				needs = append(needs, name)
			}
		}
		for _, name := range needs {
			file, err := tree.Open(name)
			if errors.Is(err, fs.ErrNotExist) {
				return apierr.Conflict("The boot entry %s loads %s, and what came has no such file. Change the boot entry first.",
					entry.name, at+path.Join(j.media.Slug, name))
			}
			if err != nil {
				return err
			}
			_ = file.Close()
		}
	}
	return nil
}

// bring makes the boot entry of a system. One that boots its files already is somebody's own,
// or was made the last time that it was got, and stays as it is.
func (s *Service) bring(ctx context.Context, j *job, r *result) error {
	uses, err := s.uses(ctx)
	if err != nil {
		return err
	}
	if id, _ := uses[j.media.Slug].boots(); id != nil {
		return nil
	}
	entry := r.boots
	entry.Arch, entry.Icon = &j.media.Arch, &j.media.Icon
	if entry.Name, err = s.freeName(ctx, j.media.Name); err != nil {
		return err
	}
	file, err := s.answers(ctx, r.answers)
	if err != nil {
		return err
	}
	if file != nil {
		entry.TemplateID = new(&file.ID)
	}
	added, err := s.Entries.Add(ctx, entry)
	if err != nil {
		if apierr.CodeOf(err) != "" {
			return apierr.Invalid("Its boot entry can’t be made. %s", apierr.Message(err)).Because(err)
		}
		return err
	}
	j.entry = added.ID
	return nil
}

// freeName is a name that no boot entry has: Debian 13, or Debian 13 (2) when somebody has made
// one of that name themselves.
func (s *Service) freeName(ctx context.Context, name string) (*string, error) {
	var taken []string
	if err := s.DB.WithContext(ctx).Model(&models.BootEntry{}).Pluck("name", &taken).Error; err != nil {
		return nil, err
	}
	free := name
	for n := 2; slices.ContainsFunc(taken, func(other string) bool { return names.Taken("boot entry", other, free) != "" }); n++ {
		free = fmt.Sprintf("%s (%d)", name, n)
	}
	return &free, nil
}

// answers is the answer file that the catalogue has a name for. It is nil when this server has
// none, or there is no name.
func (s *Service) answers(ctx context.Context, name string) (*models.Template, error) {
	if name == "" {
		return nil, nil
	}
	return s.Templates.Starter(ctx, name)
}
