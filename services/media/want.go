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
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/fetch"
	"github.com/gonetboot/netboot/services/names"
)

const (
	longestVersion = 64  // which is what its column holds
	longestSlug    = 200 // of the 255 that most disks take for a folder
)

// Want is a system that somebody wants to have here.
type Want struct {
	System  string // what the catalogue calls it, or other
	Version string
	Arch    models.Arch

	// Name and Icon are for what is not in the catalogue.
	Name string
	Icon string

	From From
}

// From is where a system is to come from.
type From struct {
	Source models.MediaSource
	What   string // the address, or what the image is called
	Bytes  int64  // how large the image is that somebody is about to upload
}

// Add gets a system that is not here, and answers as soon as it is on its way.
func (s *Service) Add(ctx context.Context, want Want) (*System, error) {
	row, need, err := s.check(ctx, want)
	if err != nil {
		return nil, err
	}
	if err := s.Store.enough(takes(row.System, need, want.From)); err != nil {
		return nil, err
	}
	return s.begin(ctx, row.Slug, func(there *models.Media) (*models.Media, error) {
		switch {
		case there == nil:
			return row, nil
		case there.State == models.MediaComing:
			return nil, apierr.Conflict("%s is on its way already.", there.Name)
		case there.Here() && s.Store.has(there.Slug):
			return nil, apierr.Conflict("%s is here already.", there.Name)
		}
		row.ID = there.ID
		return row, nil
	})
}

// Again gets one that is here once more, or one that did not get here. Without from it comes
// from where it did. What machines boot until then stays until all of it is here.
func (s *Service) Again(ctx context.Context, id uint64, from *From) (*System, error) {
	row, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if from == nil {
		last := row.Coming()
		if last.Source == models.MediaUpload {
			return nil, apierr.Conflict("%s came from somebody’s computer, so somebody has to upload it again.", row.Name)
		}
		from = &From{Source: last.Source, What: last.From}
	}
	_, release, _ := s.Catalogue.Find(row.System, row.Version, row.Arch)
	if release.Version == "" {
		return nil, unknown(*row)
	}
	wrong := apierr.Fields{}
	// Its boot entry names the files that it has now, and what comes from the other has others.
	if row.Here() && (row.Origin.Source == models.MediaMirror) != (from.Source == models.MediaMirror) {
		wrong.Add("source", "The files of its mirror and of an image are not the same. Remove it first, and then get it from there.")
	}
	origin, need, err := s.origin(ctx, wrong, release, row.Arch, *from)
	if err != nil {
		return nil, err
	}
	if err := wrong.Err(); err != nil {
		return nil, err
	}
	if err := s.Store.enough(takes(row.System, need, *from)); err != nil {
		return nil, err
	}
	return s.begin(ctx, row.Slug, func(there *models.Media) (*models.Media, error) {
		if there == nil {
			return nil, apierr.NotFound("This system is not here.")
		}
		return onceMore(there, origin, from.Bytes)
	})
}

// takes is how much room there has to be for so many bytes. Of a system that is known the files
// are taken out of its image, and that can only go once they are.
func takes(system string, bytes int64, from From) int64 {
	if system != catalogue.Other && from.Source == models.MediaUpload {
		return 2 * bytes
	}
	return bytes
}

// onceMore is the row of a system that is got again.
func onceMore(there *models.Media, origin models.Origin, bytes int64) (*models.Media, error) {
	if there.State == models.MediaComing {
		return nil, apierr.Conflict("%s is on its way already.", there.Name)
	}
	row := *there
	if row.Here() {
		row.Again = &origin
	} else {
		row.Origin, row.Again = origin, nil
	}
	row.State, row.Reason = models.MediaComing, ""
	row.Came, row.All = 0, bytes
	row.StartedAt, row.EndedAt = db.Now(), nil
	return &row, nil
}

// AddBootloaders gets what every machine loads first, whether it is here or not.
func (s *Service) AddBootloaders(ctx context.Context) (*System, error) {
	if s.loaders.Releases == nil {
		return nil, apierr.Conflict("The catalogue of this server has no bootloaders.")
	}
	release := s.loaders.Releases[0]
	from, _ := release.Download(release.Arches[0])
	origin := models.Origin{Source: models.MediaMirror, From: from.URL, By: actor.From(ctx).User}
	return s.begin(ctx, s.loaders.Folder, func(there *models.Media) (*models.Media, error) {
		if there == nil {
			there = &models.Media{
				Name: s.loaders.Label, Slug: s.loaders.Folder, System: s.loaders.ID,
				Version: release.Version, Arch: release.Arches[0], Icon: "other",
			}
		}
		return onceMore(there, origin, 0)
	})
}

// begin keeps what becomes of a row, or of none, and has the system come.
func (s *Service) begin(ctx context.Context, slug string, becomes func(there *models.Media) (*models.Media, error)) (*System, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	var row *models.Media
	err := db.InTx(ctx, s.DB, func(tx *gorm.DB) error {
		if err := db.Alone(tx, models.Media{}.TableName()); err != nil {
			return err
		}
		var rows []models.Media
		if err := tx.Where("slug = ?", slug).Find(&rows).Error; err != nil {
			return err
		}
		var there *models.Media
		if len(rows) > 0 {
			there = &rows[0]
		}
		var err error
		if row, err = becomes(there); err != nil {
			return err
		}
		if there == nil {
			row.ID = 0 // which it has if this is tried again
			return tx.Create(row).Error
		}
		return tx.Select("*").Updates(row).Error
	})
	if err != nil {
		return nil, err
	}
	s.Log.InfoContext(ctx, "a system is on its way", "system", row.Name, "from", from(row.Coming()))
	j := newJob(ctx, *row)
	if j.from() == models.MediaUpload {
		j.uploads = make(chan upload, 1)
	}
	return &System{Media: *row, Progress: s.start(j).progress()}, nil
}

// from says where something comes from, for the log. An address may have a password after its
// question mark.
func from(o models.Origin) string {
	what, _, _ := strings.Cut(o.From, "?")
	return strings.TrimSpace(string(o.Source) + " " + what)
}

// check is the row of what somebody wants, and how many bytes the disk has to have room for.
func (s *Service) check(ctx context.Context, want Want) (*models.Media, int64, error) {
	system, release, err := s.Catalogue.Find(want.System, want.Version, want.Arch)
	if err != nil && system.ID != catalogue.Other {
		return nil, 0, err // Nothing else can be said of what nobody knows.
	}
	wrong := apierr.Fields{}
	maps.Copy(wrong, apierr.FieldsOf(err))
	if system.Bootloader {
		wrong.Add("system", "Netboot does not know this system.")
	}
	row := &models.Media{
		System: system.ID, Version: release.Version, Arch: want.Arch, Icon: iconOf(system.ID),
		State: models.MediaComing, All: want.From.Bytes, StartedAt: db.Now(),
	}
	name, called := system.Name, system.Label
	if system.ID == catalogue.Other {
		name = names.Clean(wrong, "name", want.Name)
		called = name
		checkOther(wrong, name, release.Version, want.Icon)
		row.Icon = want.Icon
	}
	row.Name = nameOf(called, release, want.Arch)
	if row.Slug = catalogue.Slug(name, release.Version, want.Arch); len(row.Slug) > longestSlug {
		wrong.Add("name", "This is too long for the name of a folder.")
	}
	var need int64
	if row.Origin, need, err = s.origin(ctx, wrong, release, want.Arch, want.From); err != nil {
		return nil, 0, err
	}
	return row, need, wrong.Err()
}

// checkOther says what is wrong with what somebody says of a system that is in no catalogue.
// Its files get a folder that is called what it is, and an address with that.
func checkOther(wrong apierr.Fields, name, version, icon string) {
	const letters = "There has to be a letter from A to Z in this or a digit, because a folder is called it."
	if names.Slug(name) == "" {
		wrong.Add("name", letters)
	}
	switch {
	case utf8.RuneCountInString(version) > longestVersion:
		wrong.Add("version", "This may have %d characters at most.", longestVersion)
	case names.Slug(version) == "":
		wrong.Add("version", letters)
	}
	if !slices.Contains(entries.Icons, icon) {
		wrong.Add("icon", "There is no such icon. It can be one of %s.", strings.Join(entries.Icons, ", "))
	}
}

// origin is where a system comes from, and how many bytes the disk has to have room for. It is
// 0 where nobody knows that yet.
func (s *Service) origin(
	ctx context.Context, wrong apierr.Fields, release catalogue.Release, arch models.Arch, from From,
) (o models.Origin, need int64, err error) {
	o = models.Origin{Source: from.Source, From: strings.TrimSpace(from.What), By: actor.From(ctx).User}
	switch from.Source {
	case models.MediaMirror:
		download, published := release.Download(arch)
		if !published {
			wrong.Add("source", "This has no mirror that a server may fetch from. It takes an image that somebody has.")
		}
		return withFrom(o, download.URL), download.Bytes, nil
	case models.MediaAddress:
		if o.From, err = fetch.Address(from.What); err != nil {
			wrong.Add("from", "%s", apierr.Message(err))
		}
		return o, 0, nil
	case models.MediaUpload:
		if from.Bytes <= 0 {
			wrong.Add("bytes", "Say how large the image is, so that it is known whether there is room for it.")
		}
		// Only what it is called is of interest, and not where it was on somebody's computer.
		return withFrom(o, path.Base(strings.ReplaceAll("/"+o.From, `\`, "/"))), from.Bytes, nil
	case models.MediaServer:
		image, found, err := s.Store.image(o.From)
		if !found {
			wrong.Add("from", "There is no image on this server that is called this.")
		}
		return o, image.Bytes, err
	default:
		wrong.Add("source", "This has to be mirror, upload, address or server.")
		return o, 0, nil
	}
}

func withFrom(o models.Origin, from string) models.Origin {
	o.From = from
	return o
}

// nameOf is what a system is called here: Debian 13, and Debian 13 (aarch64). What is made for
// most machines does not have to say so, and what is always the newest has no version.
func nameOf(system string, release catalogue.Release, arch models.Arch) string {
	if release.Label == release.Version || strings.ContainsAny(release.Version, "0123456789") {
		system += " " + release.Version
	}
	return forArch(system, arch)
}

func forArch(name string, arch models.Arch) string {
	if arch == models.ArchX8664 {
		return name
	}
	return name + " (" + string(arch) + ")"
}

// iconOf is the picture of a system in the catalogue. Two have the logo of another one.
func iconOf(system string) string {
	icon, same := map[string]string{"centos-stream": "centos", "windows-server": "windows"}[system]
	switch {
	case same:
		return icon
	case slices.Contains(entries.Icons, system):
		return system
	default:
		return "other"
	}
}
