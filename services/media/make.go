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
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/fetch"
	"github.com/gonetboot/netboot/services/images"
)

const (
	// theImage is what an image is called while it comes.
	theImage = "image"
	// wholeImage is what machines fetch one as that is kept as it is. The catalogue knows it by
	// this name too.
	wholeImage = "image.iso"
	// discInMemory is what a kernel unpacks for an installer that looks for its disc in a drive.
	discInMemory = "disc.cpio"
)

// result is what came of a system, once all of it is there.
type result struct {
	names []string // its files, when it is known which these are
	files int
	bytes int64
	notes []string

	boots   entries.Change
	answers string // what its answer file is called
}

// unsigned says that firmware with Secure Boot on does not start it, unless it has a shim.
func (r *result) unsigned(shim string) {
	if shim == "" {
		r.notes = append(r.notes, "A machine needs Secure Boot off to start it.")
	}
}

// needs says how much memory it takes to install, in GB, where most machines may have less.
func (r *result) needs(gigabytes int) {
	const usual = 4
	if gigabytes > usual {
		r.notes = append(r.notes, fmt.Sprintf("A machine needs about %d GB of memory to install it.", gigabytes))
	}
}

// inMemory is how much that is for a system that comes into the memory with all that belongs to
// it. It is there twice for a while, and what works with it needs some as well.
func inMemory(bytes int64) int { return int((2*bytes + 3<<30 - 1) >> 30) }

// get does all there is to do for a system to come.
func (s *Service) get(j *job) error {
	system, release, _ := s.Catalogue.Find(j.media.System, j.media.Version, j.media.Arch)
	if release.Version == "" {
		return unknown(j.media)
	}
	to := s.Store.onItsWay(j.media.ID, made)
	if err := errors.Join(os.RemoveAll(to), os.MkdirAll(to, 0o750), os.MkdirAll(s.Store.onItsWay(j.media.ID, came), 0o750)); err != nil {
		return err
	}
	var r *result
	var err error
	if s.inParts(j.media, j.from()) {
		r, err = s.fromMirror(j, release)
	} else {
		r, err = s.fromImage(j, system, release)
	}
	if err != nil {
		return err
	}
	return s.finish(j, system, r)
}

// inParts reports whether only the few files come that a system starts from, which is what most
// mirrors have. All else is an image, and everything that is installed is in there.
func (s *Service) inParts(m models.Media, from models.MediaSource) bool {
	_, release, _ := s.Catalogue.Find(m.System, m.Version, m.Arch)
	d, _ := release.Download(m.Arch)
	return from == models.MediaMirror && !d.Whole()
}

func unknown(m models.Media) error {
	return apierr.Conflict("%s is no longer among the systems that this server knows.", m.Name)
}

// fromMirror gets the few files that a system starts from. Some are published by themselves, and
// others inside of an archive or an image.
func (s *Service) fromMirror(j *job, release catalogue.Release) (*result, error) {
	d, published := release.Download(j.media.Arch)
	if !published {
		return nil, apierr.Conflict("%s has no mirror any more that a server may fetch from.", j.media.Name)
	}
	boot := release.Boot(j.media.Arch)
	r := &result{names: slices.Sorted(maps.Keys(d.Files)), files: len(d.Files), answers: boot.Template}
	r.needs(release.Memory)
	if d.Kernel != "" { // which the bootloaders have none of
		r.unsigned(d.Shim)
	}
	r.boots = linux(j.media.Slug, d.Kernel, d.Initrd, d.Shim, boot.Cmdline)
	r.boots.Variables = &boot.Variables

	from, to := s.Store.onItsWay(j.media.ID, came), s.Store.onItsWay(j.media.ID, made)
	files, packs := apart(d.Files)
	alone := slices.Sorted(maps.Keys(files))
	for _, one := range packs {
		files[one.name] = one.url
	}
	if err := s.fetch(j, files, len(packs) > 0); err != nil {
		return nil, err
	}
	if err := place(alone, from, to, lend); err != nil {
		return nil, err
	}
	for _, one := range packs {
		if err := one.takeOut(j.ctx, filepath.Join(from, one.name), to); err != nil {
			return nil, s.useless(j, one.name, err)
		}
	}
	var err error
	r.bytes, err = sizeOf(r.names, to)
	return r, err
}

// pack is an archive or an image that files are inside of.
type pack struct {
	name  string // that it has while it comes
	url   string
	image bool
	files map[string]string // what each is to be called, and its name in there
}

// apart tells the files that can be fetched by themselves from those that are inside of others, of
// which each is only fetched once.
func apart(files map[string]catalogue.File) (alone map[string]string, packs []pack) {
	alone = map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file := files[name]
		if file.Inside == "" {
			alone[name] = file.URL
			continue
		}
		at := slices.IndexFunc(packs, func(p pack) bool { return p.url == file.URL })
		if at < 0 {
			at = len(packs)
			packs = append(packs, pack{name: fmt.Sprintf("pack-%d", at+1), url: file.URL, image: file.InImage(), files: map[string]string{}})
		}
		packs[at].files[name] = file.Inside
	}
	return alone, packs
}

// takeOut takes the files out of it, once it is here.
func (p pack) takeOut(ctx context.Context, from, to string) error {
	if !p.image {
		archive, err := os.Open(from) //nolint:gosec // it was fetched to there
		if err != nil {
			return err
		}
		defer func() { _ = archive.Close() }()
		_, err = images.TakeFromArchive(ctx, archive, p.files, to)
		return err
	}
	tree, err := images.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	_, err = images.Take(ctx, tree, p.files, to)
	return err
}

// sizeOf is how many bytes files are together.
func sizeOf(names []string, folder string) (sum int64, err error) {
	for _, name := range names {
		info, err := os.Stat(filepath.Join(folder, name))
		if err != nil {
			return 0, err
		}
		sum += info.Size()
	}
	return sum, nil
}

// fetch gets files, each to the name that it has here.
func (s *Service) fetch(j *job, files map[string]string, unpacked bool) error {
	names := slices.Sorted(maps.Keys(files))
	all, known := int64(0), true
	for _, name := range names {
		size, err := s.Fetch.Size(j.ctx, files[name])
		if err != nil {
			return err // One that is missing is better found out before the others are here.
		}
		all += size
		known = known && size > 0
	}
	ctx, tell, stop := s.watch(j, j.tell, unpacked)
	defer stop(nil)
	var sum int64
	for _, name := range names {
		to := filepath.Join(s.Store.onItsWay(j.media.ID, came), name)
		if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
			return err
		}
		before := sum
		err := s.Fetch.Save(ctx, files[name], to, func(here, whole int64) {
			if sum = before + here; known {
				whole = all
			} else if len(names) > 1 {
				whole = 0
			}
			tell(sum, whole)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// watch passes on how far something is, and ends ctx when the disk has no room for the rest.
// What is going to be unpacked then needs as much once more.
func (s *Service) watch(j *job, tell func(came, all int64), unpacked bool) (context.Context, func(came, all int64), context.CancelCauseFunc) {
	const every = 32_000_000 // bytes
	ctx, stop := context.WithCancelCause(j.ctx)
	next := int64(0)
	return ctx, func(came, all int64) {
		tell(came, all)
		if came < next {
			return
		}
		next = came + every
		need := max(all-came, 0)
		if unpacked {
			need += all
		}
		if err := s.Store.Enough(need); err != nil {
			stop(err)
		}
	}, stop
}

// because is why something ended early. Whoever has ended it knows that better than what was.
func because(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

// useless deletes what was fetched when something is wrong with that itself. Whoever tries
// again would otherwise have the same once more.
func (s *Service) useless(j *job, what string, err error) error {
	if apierr.CodeOf(err) == apierr.CodeInvalid && !errors.Is(err, errNoRoom) && keeps(j.from()) {
		j.tell(0, 0)
		return errors.Join(err, fetch.Forget(filepath.Join(s.Store.onItsWay(j.media.ID, came), what)))
	}
	return err
}

// fromImage gets a system out of an image that somebody has.
func (s *Service) fromImage(j *job, system catalogue.System, release catalogue.Release) (*result, error) {
	image, err := s.image(j)
	if err != nil {
		return nil, err
	}
	found, err := look(image)
	if system.ID == catalogue.Other && apierr.CodeOf(err) == apierr.CodeInvalid {
		found, err = images.System{Method: models.MethodImage, Note: "Netboot can’t look into this image, so it is started whole."}, nil
	}
	if err == nil {
		err = suits(j.media, system, release, found)
	}
	if err != nil {
		return nil, s.useless(j, theImage, err)
	}

	r := &result{notes: notesOn(j.media, found)}
	if found.Method == models.MethodLinux {
		r.unsigned(found.Shim)
	}
	if found.Arch != "" && found.Arch != j.media.Arch {
		if err := s.isFor(j, found.Arch); err != nil {
			return nil, err
		}
	}
	boot := release.FromImage(j.media.Arch, strings.ReplaceAll(found.Cmdline, "{here}", "{{ base_url }}"+at+j.media.Slug))
	r.boots, r.answers = entryFor(j.media.Slug, boot, found)
	switch {
	case found.Method == models.MethodImage:
		return r, s.keepWhole(j, image, r)
	case found.WantsDisc, found.Method == models.MethodLinux && strings.Contains(boot.Cmdline, "/"+wholeImage):
		rest := s.keepWhole // It fetches the image itself, and with that everything but what it starts from.
		if found.WantsDisc {
			rest = s.packDisc
		}
		if err := s.takeStart(j, image, found, r); err != nil {
			return nil, s.useless(j, theImage, err)
		}
		err := rest(j, image, r)
		r.needs(inMemory(r.bytes))
		return r, s.useless(j, theImage, err)
	default:
		all, err := s.unpack(j, image)
		r.files, r.bytes = all.Files, all.Bytes
		return r, s.useless(j, theImage, err)
	}
}

// entryFor is the boot entry of what an image turned out to be, and what its answer file is
// called. An image that is started whole takes no answers.
func entryFor(slug string, boot catalogue.Boot, found images.System) (entry entries.Change, answers string) {
	folder := at + slug + "/"
	switch found.Method {
	case models.MethodImage:
		return entries.Change{Method: &found.Method, Image: new(folder + wholeImage)}, ""
	case models.MethodWindows:
		files := map[string]string{}
		for name, file := range found.Files {
			files[name] = folder + file
		}
		entry = entries.Change{Method: &found.Method, Files: &files}
	default:
		entry = linux(slug, found.Kernel, found.Initrd, found.Shim, boot.Cmdline)
		if found.WantsDisc {
			*entry.Initrds = append(*entry.Initrds, folder+discInMemory)
			*entry.Cmdline = strings.TrimSpace(*entry.Cmdline + " " + roomForDisc(found.Arch))
		}
	}
	entry.Variables = &boot.Variables
	return entry, boot.Template
}

// roomForDisc is what a kernel is told, so that a whole disc fits into memory.
//
// It unpacks that into a filesystem that may take half of what is free at that moment, when with
// UEFI there are two copies of the disc already. An installer whose disc did not fit comes up, and
// just waits. The other kind of filesystem has no limit.
//
// A kernel of 32 bits wants the disc in one piece, within the first GB. It would put itself
// anywhere in there, to be hard to find, and when that is in the middle there is no such piece.
func roomForDisc(arch models.Arch) string {
	if arch == models.ArchI386 {
		return "rootfstype=ramfs nokaslr"
	}
	return "rootfstype=ramfs"
}

// takeStart takes only what a machine starts from out of an image.
func (s *Service) takeStart(j *job, image string, found images.System, r *result) error {
	tree, err := images.Open(image)
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	files := map[string]string{}
	for _, name := range []string{found.Kernel, found.Initrd, found.Shim} {
		if name != "" {
			files[name] = name
		}
	}
	r.files = len(files)
	r.bytes, err = images.Take(j.ctx, tree, files, s.Store.onItsWay(j.media.ID, made))
	return err
}

// packDisc has the disc of an installer come along with it, for machines that have no drive with
// that in it.
func (s *Service) packDisc(j *job, image string, r *result) error {
	tree, err := images.Open(image)
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	to, err := os.OpenFile(filepath.Join(s.Store.onItsWay(j.media.ID, made), discInMemory), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640) //nolint:gosec // any machine may have it
	if err != nil {
		return err
	}
	ctx, tell, stop := s.watch(j, j.unpack, false)
	defer stop(nil)
	_, err = images.DiscInMemory(ctx, tree, to, func(p images.Progress) { tell(p.Bytes, p.AllBytes) })
	size, sizeErr := to.Seek(0, io.SeekCurrent)
	r.files++
	r.bytes += size
	return because(ctx, errors.Join(err, sizeErr, to.Close()))
}

// image is where the image of a system is, once all of it is there.
func (s *Service) image(j *job) (string, error) {
	image, from := filepath.Join(s.Store.onItsWay(j.media.ID, came), theImage), j.media.Coming()
	switch from.Source {
	case models.MediaServer:
		byHand, found, err := s.Store.image(from.From)
		if err == nil && !found {
			err = apierr.Invalid("%s is no longer on this server.", from.From)
		}
		return filepath.Join(s.Store.ByHand, byHand.Name), err
	case models.MediaUpload:
		return image, s.receive(j, image)
	default:
		if fetch.Whole(from.From, image) {
			return image, nil // It came before, and only what is made of it did not.
		}
		return image, s.fetch(j, map[string]string{theImage: from.From}, j.unpacks())
	}
}

func look(image string) (images.System, error) {
	tree, err := images.Open(image)
	if err != nil {
		return images.System{}, err
	}
	defer func() { _ = tree.Close() }()
	return images.Detect(tree), nil
}

func (s *Service) unpack(j *job, image string) (images.Progress, error) {
	tree, err := images.Open(image)
	if err != nil {
		return images.Progress{}, err
	}
	defer func() { _ = tree.Close() }()
	ctx, tell, stop := s.watch(j, j.unpack, false)
	defer stop(nil)
	all, err := images.Unpack(ctx, tree, s.Store.onItsWay(j.media.ID, made), func(p images.Progress) { tell(p.Bytes, p.AllBytes) })
	return all, because(ctx, err)
}

// keepWhole has machines fetch an image as it is. One that somebody has put on this server is
// theirs, and stays where it is.
func (s *Service) keepWhole(j *job, image string, r *result) error {
	to := filepath.Join(s.Store.onItsWay(j.media.ID, made), wholeImage)
	info, err := os.Stat(image)
	if err != nil {
		return err
	}
	r.files++
	r.bytes += info.Size()
	if j.from() != models.MediaServer {
		return lend(image, to)
	}
	file, err := os.Open(image) //nolint:gosec // it is one of those that Images has found
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	ctx, tell, stop := s.watch(j, j.tell, false)
	defer stop(nil)
	return because(ctx, write(ctx, to, file, func(here int64) { tell(here, info.Size()) }))
}

// linux is what a machine loads of a system that is here.
func linux(slug, kernel, initrd, shim, cmdline string) entries.Change {
	change := entries.Change{Method: new(models.MethodLinux), Kernel: new(at + slug + "/" + kernel), Cmdline: &cmdline}
	if initrd != "" {
		change.Initrds = &[]string{at + slug + "/" + initrd}
	}
	if shim != "" {
		change.Shim = new(at + slug + "/" + shim)
	}
	return change
}

// isFor has a system be for the machines that its image is for, when somebody chose others. It
// is not here yet, so nothing knows it by what it was called.
func (s *Service) isFor(j *job, arch models.Arch) error {
	m := j.media
	m.Slug = strings.TrimSuffix(m.Slug, string(m.Arch)) + string(arch)
	m.Name = forArch(strings.TrimSuffix(m.Name, " ("+string(m.Arch)+")"), arch)
	m.Arch = arch
	err := s.insist(j, func(ctx context.Context) error {
		err := s.DB.WithContext(ctx).Select("name", "slug", "arch").Updates(&m).Error
		if db.IsDuplicateKey(err) {
			return apierr.Conflict("This image is for %s, and %s is here already, or on its way.", arch, m.Name)
		}
		return err
	})
	if err == nil {
		j.media = m
	}
	return err
}

// families is what the images of each system in the catalogue say that they are.
var families = map[string]images.Family{
	"debian": images.FamilyDebian, "ubuntu": images.FamilyUbuntu, "opensuse": images.FamilySUSE,
	"alpine": images.FamilyAlpine, "arch": images.FamilyArch,
	"rocky": images.FamilyRHEL, "almalinux": images.FamilyRHEL, "centos-stream": images.FamilyRHEL, "centos": images.FamilyRHEL, "fedora": images.FamilyRHEL, "rhel": images.FamilyRHEL,
	"windows": images.FamilyWindows, "windows-server": images.FamilyWindowsServer,
}

// inWords is what each family is called in a sentence.
var inWords = map[images.Family]string{
	images.FamilyDebian: "Debian", images.FamilyUbuntu: "Ubuntu", images.FamilySUSE: "openSUSE",
	images.FamilyAlpine: "Alpine Linux", images.FamilyArch: "Arch Linux",
	images.FamilyRHEL: "a system of the Red Hat family", images.FamilyWindows: "Windows", images.FamilyWindowsServer: "Windows Server",
}

// suits refuses an image that is of something else than what was chosen: its installer would be
// told what only another one understands. It also refuses one that nothing can be installed from,
// which a machine would only find out in the middle of it.
func suits(m models.Media, system catalogue.System, release catalogue.Release, found images.System) error {
	family, known := families[system.ID]
	if found.Method == models.MethodWindows && found.NoPackages && (family == images.FamilyWindows || family == images.FamilyWindowsServer) {
		return apierr.Invalid("%s", cmp.Or(found.Note, "This image has no install.wim and no install.esd, so nothing can be installed from it."))
	}
	if known && found.Family != "" && found.Family != family {
		return apierr.Invalid("This is an image of %s, and not of %s.", inWords[found.Family], system.Label)
	}
	if known && found.NoPackages {
		or := ""
		if _, published := release.Download(m.Arch); published {
			or = ", or get it from its mirror"
		}
		return apierr.Invalid("There are no packages in this image, so nothing can be installed from it. Take a larger one, such as the DVD%s.", or)
	}
	// Its boot entry is set for the machines that it was for until now.
	if m.Here() && found.Arch != "" && found.Arch != m.Arch {
		return apierr.Invalid("This image is for %s, and %s is here for %s.", found.Arch, m.Name, m.Arch)
	}
	return nil
}

// notesOn is what somebody has to know of an image, and would not expect.
func notesOn(m models.Media, found images.System) []string {
	const digits = "0123456789"
	var notes []string
	if found.Arch != "" && found.Arch != m.Arch {
		notes = append(notes, fmt.Sprintf("Its image is for %s, and not for %s, which was chosen.", found.Arch, m.Arch))
	}
	if found.Version != "" && strings.ContainsAny(m.Version, digits) {
		rest, begins := strings.CutPrefix(found.Version, m.Version)
		if !begins || strings.IndexAny(rest, digits) == 0 {
			notes = append(notes, fmt.Sprintf("Its image says that it is version %s.", found.Version))
		}
	}
	if found.Note != "" {
		notes = append(notes, found.Note)
	}
	return notes
}
