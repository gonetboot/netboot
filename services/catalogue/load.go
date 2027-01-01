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

package catalogue

import (
	"bytes"
	"cmp"
	_ "embed" // for the file that is compiled in
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/models"
)

//go:embed catalogue.yaml
var builtIn []byte

// What a file says, as it is written.
type (
	file struct {
		Updated  time.Time    `yaml:"updated"`
		Families []fileSystem `yaml:"families"`
	}
	fileSystem struct {
		ID        string        `yaml:"id"`
		Name      string        `yaml:"name"`
		Label     string        `yaml:"label"`
		Kind      string        `yaml:"kind"`
		Directory string        `yaml:"directory"`
		Hidden    bool          `yaml:"hidden"`
		Needs     int           `yaml:"needs"`
		Boot      *fileBoot     `yaml:"boot"`
		Image     *fileBoot     `yaml:"image"`
		Releases  []fileRelease `yaml:"releases"`
	}
	fileRelease struct {
		Version       string                            `yaml:"version"`
		Label         string                            `yaml:"label"`
		Arches        []models.Arch                     `yaml:"arches"`
		Megabytes     map[models.Arch]int64             `yaml:"megabytes"`
		Memory        int                               `yaml:"memory"`
		EOL           time.Time                         `yaml:"eol"`
		Hidden        bool                              `yaml:"hidden"`
		Needs         int                               `yaml:"needs"`
		MirrorURL     string                            `yaml:"mirror_url"`
		MirrorURLs    map[models.Arch]string            `yaml:"mirror_urls"`
		SyncFiles     map[string]string                 `yaml:"sync_files"`
		Shim          map[models.Arch]string            `yaml:"shim"`
		Boot          *fileBoot                         `yaml:"boot"`
		Image         *fileBoot                         `yaml:"image"`
		Variables     map[string]string                 `yaml:"variables"`
		ArchVariables map[models.Arch]map[string]string `yaml:"arch_variables"`
	}
	fileBoot struct {
		Cmdline   string            `yaml:"cmdline"`
		Template  string            `yaml:"template"`
		Variables map[string]string `yaml:"variables"`
	}
)

// Load reads what a server knows: the list that is compiled in, or a newer one that somebody got
// since, and over that what whoever runs the server has written into catalogue.yaml. The last two
// are in folder.
//
// Their file has to make sense: somebody put it there for a reason, and without it machines would
// be given something else. A newer list that makes none is passed over, and the log says so.
func Load(folder string, log *slog.Logger) (*Catalogue, error) {
	path := filepath.Join(folder, "catalogue.yaml")
	text, err := os.ReadFile(path) //nolint:gosec // whoever runs the server says where it is
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the catalogue: %w", err)
	}
	said, err := parse(text, true)
	c := &Catalogue{own: said.Families, path: filepath.Join(folder, "manifest.yaml")}
	var now *list
	if err == nil {
		now, err = c.with(parse(builtIn, true))
	}

	text, why := os.ReadFile(c.path)
	if why == nil {
		// What is in their file may be of a system that only the newer list has.
		var newer *list
		if newer, why = c.newer(text); why == nil && (now == nil || !newer.updated.Before(now.updated)) {
			now, err = newer, nil
		}
	}
	if why != nil && !errors.Is(why, fs.ErrNotExist) {
		log.Warn("the newer list of systems makes no sense, so the one that this Netboot came with counts", "file", c.path, "error", why)
	}
	if err != nil {
		return nil, fmt.Errorf("the catalogue in %s: %w", path, err)
	}
	c.now.Store(now)
	return c, nil
}

// with is what counts when what whoever runs the server says is laid over a list.
func (c *Catalogue) with(said file, err error) (*list, error) {
	if err != nil {
		return nil, err
	}
	l := &list{updated: said.Updated}
	for _, s := range lay(said.Families, c.own) {
		if s.Hidden {
			continue
		}
		system, err := s.system()
		if err != nil {
			return nil, err
		}
		if len(system.Releases) > 0 {
			l.systems = append(l.systems, system)
		}
	}
	return l, nil
}

// parse reads a file. One in several parts is read to its end, and one with nothing but
// comments says nothing. With strict a word that nobody knows is an error: one that is misspelt
// would only be missed later, by a machine.
func parse(text []byte, strict bool) (all file, err error) {
	in := yaml.NewDecoder(bytes.NewReader(text))
	in.KnownFields(strict)
	for {
		var part file
		err := in.Decode(&part)
		if errors.Is(err, io.EOF) {
			return all, nil
		}
		if err != nil {
			return file{}, err
		}
		if part.Updated.After(all.Updated) {
			all.Updated = part.Updated
		}
		all.Families = append(all.Families, part.Families...)
	}
}

// lay puts one file over another. What the upper one says of a system wins, and it replaces
// each release that it has as a whole. Its new releases come before those that were known.
func lay(under, over []fileSystem) []fileSystem {
	for _, o := range over {
		at := slices.IndexFunc(under, func(u fileSystem) bool { return u.ID == o.ID })
		if at < 0 {
			under = append(under, o)
			continue
		}
		u := &under[at]
		u.Name, u.Label = cmp.Or(o.Name, u.Name), cmp.Or(o.Label, u.Label)
		u.Kind, u.Directory = cmp.Or(o.Kind, u.Kind), cmp.Or(o.Directory, u.Directory)
		if o.Boot != nil {
			u.Boot, u.Image = o.Boot, nil // It starts like that from an image too, if nobody says otherwise.
		}
		u.Image, u.Hidden = cmp.Or(o.Image, u.Image), o.Hidden

		var added []fileRelease
		for _, r := range o.Releases {
			if at := slices.IndexFunc(u.Releases, func(k fileRelease) bool { return k.Version == r.Version }); at >= 0 {
				u.Releases[at] = r
			} else {
				added = append(added, r)
			}
		}
		u.Releases = append(added, u.Releases...)
	}
	return under
}

// system checks what the files say of one.
func (f fileSystem) system() (System, error) {
	s := System{ID: f.ID, Name: f.Name, Label: cmp.Or(f.Label, f.Name), Folder: f.Directory, Bootloader: f.Kind == "bootloader"}
	switch {
	case strings.TrimSpace(f.ID) == "":
		return s, errors.New("a family has no id")
	case f.ID == Other:
		return s, fmt.Errorf("the id %q is for what is in no catalogue", Other)
	case s.Label == "":
		return s, fmt.Errorf("%s has no name", f.ID)
	case f.Needs > understands:
		return s, fmt.Errorf("%s needs a newer Netboot", f.ID)
	case f.Kind != "" && !s.Bootloader:
		return s, fmt.Errorf("%s is of the kind %q, and the only one there is is bootloader", f.ID, f.Kind)
	case s.Bootloader != (f.Directory != ""):
		return s, fmt.Errorf("%s has to have both a kind and a directory, or neither", f.ID)
	case s.Bootloader && !inside(f.Directory):
		return s, fmt.Errorf("%s cannot have the directory %q", f.ID, f.Directory)
	}
	for _, r := range f.Releases {
		if r.Hidden {
			continue
		}
		if r.Boot == nil {
			// One that starts in a way of its own does so from an image too.
			r.Boot, r.Image = f.Boot, cmp.Or(r.Image, f.Image)
		}
		release, err := r.release(s)
		if err != nil {
			return s, fmt.Errorf("%s %s: %w", f.ID, r.Version, err)
		}
		if slices.ContainsFunc(s.Releases, func(other Release) bool { return other.Version == r.Version }) {
			return s, fmt.Errorf("%s has two releases %s", f.ID, r.Version)
		}
		s.Releases = append(s.Releases, release)
	}
	return s, nil
}

// inside reports whether something that is called this is within the folder that it is put in.
func inside(name string) bool { return fs.ValidPath(name) && name != "." }

// release checks what the files say of one.
func (f fileRelease) release(s System) (Release, error) {
	r := Release{Version: f.Version, Label: cmp.Or(f.Label, f.Version), EndOfLife: f.EOL, Arches: f.Arches, Memory: f.Memory, system: s, says: f}
	if _, name, found := strings.Cut(r.Label, "("); found {
		r.Codename = strings.TrimSuffix(name, ")")
	}
	if strings.TrimSpace(f.Version) == "" {
		return r, errors.New("a release has no version")
	}
	if f.Needs > understands {
		return r, errors.New("it needs a newer Netboot")
	}
	if len(f.Arches) == 0 {
		return r, errors.New("it is for no architecture")
	}
	arches := slices.AppendSeq(slices.Clone(f.Arches), maps.Keys(f.MirrorURLs))
	arches = slices.AppendSeq(arches, maps.Keys(f.ArchVariables))
	arches = slices.AppendSeq(arches, maps.Keys(f.Shim))
	arches = slices.AppendSeq(arches, maps.Keys(f.Megabytes))
	if at := slices.IndexFunc(arches, unheardOf); at >= 0 {
		return r, fmt.Errorf("there is no architecture %q", arches[at])
	}
	for name := range f.SyncFiles {
		if !inside(name) {
			return r, fmt.Errorf("a file cannot be called %q", name)
		}
	}

	published := false
	for _, arch := range f.Arches {
		d, ok := r.Download(arch)
		if !ok {
			continue
		}
		published = true
		switch {
		case !isAddress(d.URL) || d.Host() == "":
			return r, fmt.Errorf("the mirror %q is no address", d.URL)
		case d.Whole():
			continue // What it has inside is found when it is here.
		case len(d.Files) == 0:
			return r, errors.New("it has a mirror, and does not say which files to fetch")
		case d.Kernel == "" && !s.Bootloader:
			return r, errors.New("none of its files is called vmlinuz, linux or kernel, so nothing would start")
		}
		for name, file := range d.Files {
			if file.Inside != "" && !file.InArchive() && !file.InImage() {
				return r, fmt.Errorf("%s is to be inside of %s, which is no .tar.gz and no .iso", name, file.URL)
			}
		}
	}
	if !published && len(f.SyncFiles)+len(f.Shim) > 0 {
		return r, errors.New("it has files, and does not say from which mirror")
	}
	return r, nil
}
