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

// Package media is the systems that machines boot from here. It gets each, from where its
// makers publish it or from an image that somebody has, and keeps the folder that machines
// fetch them from.
//
// Machines fetch at any time, so what is in that folder is always whole. Whatever is still on
// its way is somewhere else, and takes its place there in one step.
package media

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gonetboot/netboot/services/images"
)

// at is where machines fetch all of it, in an address and in a boot entry.
const at = "/media/"

// Store is the folders that it is in.
type Store struct {
	Data   string // the folder around all of it
	Media  string // the one that machines fetch from, with a folder for each system
	ByHand string // the one that somebody puts images into themselves

	incoming string // like Media, for what is on its way. They are on one disk, so that moving takes no time.
	tree     images.Tree
	swapping sync.RWMutex // held while one folder takes the place of another

	room  func(folder string) (free, all int64, err error)
	flush func(folder string) error
}

// OpenStore makes the folders that are not there. byHand is where images are put by hand, if
// that is not in the folder for the data. Somebody else looks after it then, and it may well
// be missing at times.
func OpenStore(data, byHand string) (*Store, error) {
	data, err := filepath.Abs(data)
	if err != nil {
		return nil, err
	}
	s := &Store{
		Data: data, Media: filepath.Join(data, "media"), ByHand: filepath.Join(data, "iso"),
		incoming: filepath.Join(data, "incoming"),
		room:     room, flush: flush,
	}
	folders := []string{s.Media, s.incoming, s.ByHand}
	if byHand != "" {
		if s.ByHand, err = filepath.Abs(byHand); err != nil {
			return nil, err
		}
		folders = folders[:2]
	}
	for _, folder := range folders {
		if err := os.MkdirAll(folder, 0o750); err != nil {
			return nil, err
		}
	}
	s.tree, err = images.Open(s.Media)
	return s, err
}

// Open opens a file that machines fetch. One that is not there is an fs.ErrNotExist, and so
// is a folder. Nothing outside can be opened, whatever the name.
func (s *Store) Open(name string) (*os.File, error) {
	s.swapping.RLock()
	defer s.swapping.RUnlock()
	file, err := s.tree.Open(name)
	if err != nil {
		return nil, err
	}
	return file.(*os.File), nil // The tree is a folder, which has nothing else.
}

// hands reports whether machines can fetch a file of a system.
func (s *Store) hands(slug, name string) bool {
	file, err := s.Open(slug + "/" + name)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

// Editions is what the image of Windows can install that a file is of. The file is one as a
// boot entry has it, such as /media/windows-11-x86_64/sources/boot.wim. One that is not here
// is of no image.
func (s *Store) Editions(file string) ([]images.Edition, error) {
	image, here, err := s.imageOf(file)
	if !here {
		return nil, err
	}
	return images.Editions(image)
}

// NetworkDrivers is an archive of those that a system in that image has and its Windows PE has
// not: see images.NetworkDrivers. Of an image that is not here there is none.
func (s *Store) NetworkDrivers(file string, number int) ([]byte, error) {
	image, here, err := s.imageOf(file)
	if !here {
		return nil, err
	}
	return images.NetworkDrivers(image, number)
}

// imageOf is the image of Windows that a file is of, if it is here.
func (s *Store) imageOf(file string) (image images.Tree, here bool, err error) {
	name, here := strings.CutPrefix(file, at)
	if !here {
		return nil, false, nil
	}
	opened, err := s.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	_ = opened.Close()
	folder := path.Dir(path.Clean("/" + name))
	if strings.EqualFold(path.Base(folder), "sources") {
		folder = path.Dir(folder)
	}
	return part{s.tree, folder}, true, nil
}

// part is a folder of a tree.
type part struct {
	images.Tree
	folder string
}

func (p part) Open(name string) (images.File, error) { return p.Tree.Open(path.Join(p.folder, name)) }

// Image is one that somebody put on this server by hand.
type Image struct {
	Name  string
	Bytes int64
	At    time.Time // when it was last written to
}

// Images is those there are, the newest first. A folder that is missing has none.
func (s *Store) Images() ([]Image, error) {
	list, err := os.ReadDir(s.ByHand)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []Image
	for _, e := range list {
		// Nothing else is an image: a link could lead anywhere, and what begins with a dot was
		// put there by some program.
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // It has gone since.
		}
		all = append(all, Image{Name: e.Name(), Bytes: info.Size(), At: info.ModTime()})
	}
	slices.SortStableFunc(all, func(a, b Image) int { return b.At.Compare(a.At) })
	return all, nil
}

// image is one of them by its name, if it is there.
func (s *Store) image(name string) (Image, bool, error) {
	all, err := s.Images()
	at := slices.IndexFunc(all, func(i Image) bool { return i.Name == name })
	if at < 0 {
		return Image{}, false, err
	}
	return all[at], true, nil
}

// The folders of a system that is on its way.
const (
	came   = "came"   // what came, as it came
	made   = "made"   // what machines will fetch, made of that
	before = "before" // what they fetched until now
)

// onItsWay is where a system is that is on its way. That goes by its number, because what it
// is called may only be known once it is here.
func (s *Store) onItsWay(id uint64, which string) string {
	return filepath.Join(s.incoming, strconv.FormatUint(id, 10), which)
}

// folder is what machines fetch a system from.
func (s *Store) folder(slug string) string { return filepath.Join(s.Media, slug) }

// has reports whether they can fetch anything of it.
func (s *Store) has(slug string) bool {
	info, err := os.Stat(s.folder(slug))
	return err == nil && info.IsDir()
}

// publish has what was made for a system take the place of what machines fetched.
func (s *Store) publish(id uint64, slug string) error {
	s.swapping.Lock()
	defer s.swapping.Unlock()
	if err := s.takeAway(id, slug); err != nil {
		return err
	}
	if err := os.Rename(s.onItsWay(id, made), s.folder(slug)); err != nil {
		return errors.Join(err, s.putBack(id, slug))
	}
	return nil
}

// withdraw has machines fetch nothing more of a system, until restore. It is gone for good once
// it is forgotten.
func (s *Store) withdraw(id uint64, slug string) error {
	s.swapping.Lock()
	defer s.swapping.Unlock()
	return s.takeAway(id, slug)
}

func (s *Store) restore(id uint64, slug string) error {
	s.swapping.Lock()
	defer s.swapping.Unlock()
	return s.putBack(id, slug)
}

func (s *Store) takeAway(id uint64, slug string) error {
	aside := s.onItsWay(id, before)
	if err := errors.Join(os.RemoveAll(aside), os.MkdirAll(filepath.Dir(aside), 0o750)); err != nil {
		return err
	}
	return thereOrNot(os.Rename(s.folder(slug), aside))
}

func (s *Store) putBack(id uint64, slug string) error {
	return thereOrNot(os.Rename(s.onItsWay(id, before), s.folder(slug)))
}

func thereOrNot(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// forget deletes everything of a system but what machines fetch.
func (s *Store) forget(id uint64) error { return os.RemoveAll(s.onItsWay(id, "")) }

// sweep forgets every system but these.
func (s *Store) sweep(but []uint64) error {
	list, err := os.ReadDir(s.incoming)
	for _, e := range list {
		if id, wrong := strconv.ParseUint(e.Name(), 10, 64); wrong != nil || !slices.Contains(but, id) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(s.incoming, e.Name())))
		}
	}
	return err
}

// place gives files of one folder their place in another. Each takes that of one of its name,
// and what else is there stays.
func place(names []string, from, to string, how func(from, to string) error) error {
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(to, name)), 0o750); err != nil {
			return err
		}
		if err := how(filepath.Join(from, name), filepath.Join(to, name)); err != nil {
			return err
		}
	}
	return nil
}

// lend has a file be at another place as well. So it is still where it came to if nothing comes
// of the rest, and does not have to come again. A disk that cannot do that has it moved.
func lend(from, to string) error {
	if os.Link(from, to) == nil {
		return nil
	}
	return os.Rename(from, to)
}
