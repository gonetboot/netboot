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

// Package drivers keeps the drivers that people have added for Windows. A system in an image of
// Windows has most of what a machine needs, and the small Windows that installs it has fewer:
// neither knows the cards and the disks of KVM, nor those of many a server.
//
// They are files in a folder and nothing else: one for each driver, and in it one for each Windows
// that there is another of it for.
package drivers

import (
	"archive/zip"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

// Kind is what a driver is for, as far as an install cares.
type Kind string

// The kinds. System is what a card can be on, and nothing finds it without a driver for that too.
const (
	Network Kind = "network"
	Storage Kind = "storage"
	System  Kind = "system"
	Other   Kind = "other"
)

// classes is what Windows has for them.
var classes = map[string]Kind{
	"{4d36e972-e325-11ce-bfc1-08002be10318}": Network,
	"{4d36e97b-e325-11ce-bfc1-08002be10318}": Storage, // SCSI and RAID
	"{4d36e96a-e325-11ce-bfc1-08002be10318}": Storage, // ATA
	"{4d36e97d-e325-11ce-bfc1-08002be10318}": System,
}

// Driver is one of them.
type Driver struct {
	ID    string // its folder, such as red-hat-inc-netkvm
	Name  string // of the file that it is installed by, such as netkvm.inf
	Title string
	Maker string
	Kind  Kind

	// Variants are for one Windows and another, the one for the newest first.
	Variants []Variant

	hardware map[string]bool
}

// Variant is a driver as it is for one Windows, and for those after it until there is another.
type Variant struct {
	Since   int // the build that it is for first, and 0 for any
	Arches  []models.Arch
	Version string
	Date    time.Time
	Bytes   int64

	folder string
}

// Store is where they are.
type Store struct {
	dir      string
	incoming string // on the same disk, for what is not all here yet
}

// Open uses the folder drivers in that of the server.
func Open(data string) (*Store, error) {
	s := &Store{dir: filepath.Join(data, "drivers"), incoming: filepath.Join(data, "incoming")}
	return s, errors.Join(os.MkdirAll(s.dir, 0o750), os.MkdirAll(s.incoming, 0o750))
}

// All is every driver there is, by name.
func (s *Store) All() ([]Driver, error) {
	folders, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	all := make([]Driver, 0, len(folders))
	for _, folder := range folders {
		one, err := s.driver(folder.Name())
		if err != nil {
			return nil, err
		}
		if len(one.Variants) > 0 { // What somebody has put there by hand may be none.
			all = append(all, one)
		}
	}
	slices.SortStableFunc(all, func(a, b Driver) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.ID, b.ID))
	})
	return all, nil
}

func (s *Store) driver(id string) (Driver, error) {
	d := Driver{ID: id, hardware: map[string]bool{}}
	files, _ := fs.Glob(os.DirFS(s.dir), id+"/*/*.inf") // No name that it gives one is a wrong pattern.
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(name)))
		if err != nil {
			return d, err
		}
		v := Variant{folder: filepath.Join(s.dir, filepath.FromSlash(path.Dir(name)))}
		if _, err := fmt.Sscanf(path.Base(path.Dir(name)), "%d-", &v.Since); err != nil {
			continue
		}
		about := readINF(raw)
		v.read(about)
		maps.Copy(d.hardware, about.hardware())
		if v.Bytes, err = sizeOf(v.folder); err != nil {
			return d, err
		}
		if len(d.Variants) == 0 || v.Since > d.Variants[0].Since {
			d.Name, d.Title, d.Maker, d.Kind = path.Base(name), cmp.Or(about.title(), path.Base(name)), about.maker(), kindOf(about)
		}
		d.Variants = append(d.Variants, v)
		slices.SortStableFunc(d.Variants, func(a, b Variant) int {
			return cmp.Or(cmp.Compare(b.Since, a.Since), slices.Compare(a.Arches, b.Arches))
		})
	}
	return d, nil
}

func (v *Variant) read(about *inf) {
	since, _ := about.targets()
	v.Arches = slices.Sorted(maps.Keys(since))
	slices.Reverse(v.Arches) // x86_64 is before aarch64 everywhere.
	is := about.about("DriverVer")
	v.Date, _ = time.Parse("1/2/2006", is.value(0)) // Without one it is that of no day.
	v.Version = is.value(1)
}

func (f *inf) maker() string { return f.said(f.about("Provider").value(0)) }

func kindOf(about *inf) Kind {
	return cmp.Or(classes[strings.ToLower(about.about("ClassGuid").value(0))], Other)
}

func sizeOf(folder string) (all int64, err error) {
	err = filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err == nil {
			all += info.Size()
		}
		return err
	})
	return all, err
}

// Remove removes one. A machine that is being installed has what it needs of it already.
func (s *Store) Remove(id string) error {
	folders, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(folders, func(one fs.DirEntry) bool { return one.Name() == id })
	if at < 0 {
		return apierr.NotFound("There is no such driver.")
	}
	return os.RemoveAll(filepath.Join(s.dir, folders[at].Name()))
}

// Where they are in the archive that Windows PE is given: those that it needs itself to get to the
// server and to the disk, and those that only the Windows needs that it installs.
const (
	atOnce = "netboot-drivers/first/"
	after  = "netboot-drivers/later/"
)

// With is an archive, and beside what is in it every driver there is for a Windows of that build
// on that processor. Of a build that nobody knows it is all of them, and Windows takes what it
// can use.
func (s *Store) With(archive []byte, arch models.Arch, build int) ([]byte, error) {
	all, err := s.All()
	if err != nil || len(all) == 0 {
		return archive, err
	}
	from, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return archive, err
	}
	var both bytes.Buffer
	to := zip.NewWriter(&both)
	for _, file := range from.File {
		if err := to.Copy(file); err != nil {
			return archive, err
		}
	}
	for _, d := range all {
		place := atOnce
		if d.Kind == Other {
			place = after
		}
		for n, v := range d.fits(arch, build) {
			if err := pack(to, fmt.Sprintf("%s%s-%d", place, d.ID, n), v.folder); err != nil {
				return archive, fmt.Errorf("the driver %s is left out: %w", d.Name, err)
			}
		}
	}
	if err := to.Close(); err != nil {
		return archive, err
	}
	return both.Bytes(), nil
}

// fits is the variant for a Windows: the one that is for the newest that is not newer than it.
func (d Driver) fits(arch models.Arch, build int) []Variant {
	var fit []Variant
	for _, v := range d.Variants {
		if slices.Contains(v.Arches, arch) && (build == 0 || v.Since <= build) {
			fit = append(fit, v)
		}
	}
	if build != 0 && len(fit) > 1 {
		return fit[:1]
	}
	return fit
}

func pack(to *zip.Writer, place, folder string) error {
	from := os.DirFS(folder)
	return fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(from, name)
		if err != nil {
			return err
		}
		file, err := to.Create(place + "/" + name)
		if err == nil {
			_, err = file.Write(data)
		}
		return err
	})
}
