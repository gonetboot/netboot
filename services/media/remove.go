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

	"github.com/gonetboot/netboot/models"
)

// Delete removes a system with its files and its boot entries. It is refused while something
// is set to one of these, and says what. One that is on its way is stopped.
func (s *Service) Delete(ctx context.Context, id uint64) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	row, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	// Nothing is stopped for something that is then refused.
	if row.Here() {
		if _, err := s.unused(ctx, row.Slug); err != nil {
			return err
		}
	}
	return s.remove(ctx, id, s.end(id, errGivenUp))
}

// Cancel stops getting a system, or leaves it at that when it did not get here. What was here
// before stays. If nothing was, then nothing is left.
func (s *Service) Cancel(ctx context.Context, id uint64) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	if _, err := s.find(ctx, id); err != nil {
		return err
	}
	ended := s.end(id, errGivenUp)
	row, err := s.find(ctx, id)
	switch {
	case err != nil:
		return err
	case row.State == models.MediaReady:
		return nil // It was quicker.
	case !row.Here():
		return s.remove(ctx, id, ended)
	}
	err = s.DB.WithContext(ctx).Model(row).Select("state", "reason", "again").
		Updates(models.Media{State: models.MediaReady}).Error
	if err != nil {
		return err
	}
	s.Log.InfoContext(ctx, "a system stays as it was", "system", row.Name)
	return s.Store.forget(id)
}

// remove removes a system that is not on its way any more. The last job for it is given for
// one that never got here: a boot entry that this has made goes too, and one that somebody
// has made for when it is here stays.
func (s *Service) remove(ctx context.Context, id uint64, last *job) error {
	row, err := s.find(ctx, id)
	if err != nil {
		return err
	}
	var entries []uint64
	if row.Here() {
		if entries, err = s.unused(ctx, row.Slug); err != nil {
			return err
		}
	} else if last != nil && last.entry != 0 {
		entries = append(entries, last.entry)
	}
	if err := s.Store.withdraw(id, row.Slug); err != nil {
		return err
	}
	if err = s.Entries.Delete(ctx, entries...); err == nil {
		err = s.DB.WithContext(ctx).Delete(row).Error
	}
	if err != nil {
		if back := s.Store.restore(id, row.Slug); back != nil {
			s.Log.ErrorContext(ctx, "the files of a system could not be put back", "system", row.Name, "error", back)
		}
		return err
	}
	s.Log.InfoContext(ctx, "a system was removed", "system", row.Name)
	return s.Store.forget(id)
}

// unused is the boot entries that go with a system. It is an error when something is set to one
// that has anything of it. That may also be a script that somebody has written, which stays.
func (s *Service) unused(ctx context.Context, slug string) ([]uint64, error) {
	uses, err := s.uses(ctx)
	if err != nil {
		return nil, err
	}
	by := uses[slug]
	return by.those(true), s.Entries.Unused(ctx, by.ids()...)
}
