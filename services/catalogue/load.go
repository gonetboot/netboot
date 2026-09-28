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
	"maps"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/models"
)

//go:embed catalogue.yaml
var builtIn []byte

// What a file says, as it is written.
type (
	file struct {
		Families []fileSystem `yaml:"families"`
	}
	fileSystem struct {
		ID        string        `yaml:"id"`
		Name      string        `yaml:"name"`
		Label     string        `yaml:"label"`
		Kind      string        `yaml:"kind"`
		Directory string        `yaml:"directory"`
		Hidden    bool          `yaml:"hidden"`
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
		EOL           bool                              `yaml:"eol"`
		Hidden        bool                              `yaml:"hidden"`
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

// Load reads the file that is compiled in, and lays the one at path over it if there is one.
// One that makes no sense is an error: somebody put it there for a reason, and without it
// machines would be given something else.
func Load(path string) (*Catalogue, error) {
	over, err := os.ReadFile(path) //nolint:gosec // whoever runs the server says where it is
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the catalogue: %w", err)
	}
	c, err := load(builtIn, over)
	if err != nil {
		// The tests have read the first file, so it is the second that is wrong.
		return nil, fmt.Errorf("the catalogue in %s: %w", path, err)
	}
	return c, nil
}

func load(files ...[]byte) (*Catalogue, error) {
	var all []fileSystem
	for _, text := range files {
		said, err := parse(text)
		if err != nil {
			return nil, err
		}
		all = lay(all, said)
	}
	c := &Catalogue{}
	for _, s := range all {
		if s.Hidden {
			continue
		}
		system, err := s.system()
		if err != nil {
			return nil, err
		}
		if len(system.Releases) > 0 {
			c.systems = append(c.systems, system)
		}
	}
	return c, nil
}

// parse reads a file. One in several parts is read to its end, and one with nothing but
// comments says nothing.
func parse(text []byte) ([]fileSystem, error) {
	in := yaml.NewDecoder(bytes.NewReader(text))
	in.KnownFields(true) // a word that is misspelt would only be missed later, by a machine
	var systems []fileSystem
	for {
		var f file
		err := in.Decode(&f)
		if errors.Is(err, io.EOF) {
			return systems, nil
		}
		if err != nil {
			return nil, err
		}
		systems = append(systems, f.Families...)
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
	r := Release{Version: f.Version, Label: cmp.Or(f.Label, f.Version), Ended: f.EOL, Arches: f.Arches, Memory: f.Memory, system: s, says: f}
	if _, name, found := strings.Cut(r.Label, "("); found {
		r.Codename = strings.TrimSuffix(name, ")")
	}
	if strings.TrimSpace(f.Version) == "" {
		return r, errors.New("a release has no version")
	}
	if len(f.Arches) == 0 {
		return r, errors.New("it is for no architecture")
	}
	arches := slices.AppendSeq(slices.Clone(f.Arches), maps.Keys(f.MirrorURLs))
	arches = slices.AppendSeq(arches, maps.Keys(f.ArchVariables))
	arches = slices.AppendSeq(arches, maps.Keys(f.Shim))
	for _, arch := range slices.AppendSeq(arches, maps.Keys(f.Megabytes)) {
		if !slices.Contains(models.Arches, arch) {
			return r, fmt.Errorf("there is no architecture %q", arch)
		}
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
