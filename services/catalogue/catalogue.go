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

// Package catalogue is the systems that Netboot knows how to get.
//
// Which there are, where their boot files are published and how each is installed is in a list.
// One is compiled in, and a newer one can take its place while the server runs, so that a new
// release of a system does not have to wait for a new Netboot. Whoever runs a server can lay a
// file of their own over either.
package catalogue

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

// Catalogue is what this server knows. A newer list can come at any time, so whoever asks twice
// may be told more. What it gives away is not to be changed.
type Catalogue struct {
	own  []fileSystem // what whoever runs the server says, which counts more than any list
	path string       // where a newer list is kept for the next start

	renewing sync.Mutex
	now      atomic.Pointer[list]
}

// list is what counts at some time.
type list struct {
	systems []System
	updated time.Time
}

// Other is the id of whatever is not in the catalogue. Somebody who has an image of it says
// what it is.
const Other = "other"

// other is that system.
var other = System{ID: Other, Label: "Something else"}

// System is an operating system, or the bootloaders that come before all of them.
type System struct {
	ID    string // in requests
	Name  string // what Slug makes a path of, such as Windows-Server
	Label string // for people

	// Bootloader is for what a machine starts before any system. Nothing boots into it, and
	// its files go to Folder, because that is where machines are sent.
	Bootloader bool
	Folder     string

	Releases []Release // the newest first
}

// Systems is all there are, in the order of the files. The last is for everything else, and
// has no releases.
func (c *Catalogue) Systems() []System { return append(slices.Clip(c.now.Load().systems), other) }

// Updated is the day that the list is of.
func (c *Catalogue) Updated() time.Time { return c.now.Load().updated }

// Loaders is the bootloaders, or nothing where whoever runs the server wants none.
func (c *Catalogue) Loaders() System {
	systems := c.now.Load().systems
	if at := slices.IndexFunc(systems, func(s System) bool { return s.Bootloader }); at >= 0 {
		return systems[at]
	}
	return System{}
}

// Find is what somebody chose, if the three go together. Of what is not in the catalogue any
// version will do, as long as there is one.
func (c *Catalogue) Find(system, version string, arch models.Arch) (System, Release, error) {
	wrong := apierr.Fields{}
	if system == Other {
		version = strings.TrimSpace(version)
		if version == "" {
			wrong.Add("version", "Say which version it is.")
		}
		if !slices.Contains(models.Arches, arch) {
			wrong.Add("arch", "Netboot does not know this architecture.")
		}
		return other, Release{Version: version, Label: version, Arches: []models.Arch{arch}}, wrong.Err()
	}

	systems := c.now.Load().systems
	at := slices.IndexFunc(systems, func(s System) bool { return s.ID == system })
	if at < 0 {
		wrong.Add("system", "Netboot does not know this system.")
		return System{}, Release{}, wrong.Err()
	}
	s := systems[at]
	at = slices.IndexFunc(s.Releases, func(r Release) bool { return r.Version == version })
	if at < 0 {
		wrong.Add("version", "Netboot does not know this version of %s.", s.Label)
		return s, Release{}, wrong.Err()
	}
	r := s.Releases[at]
	if !slices.Contains(r.Arches, arch) {
		wrong.Add("arch", "There is no %s %s for this architecture.", s.Label, r.Version)
	}
	return s, r, wrong.Err()
}

// Slug is what a release is called in paths, such as debian-13-x86_64. The name is that of its
// system, or what somebody calls something that is not in the catalogue.
func Slug(name, version string, arch models.Arch) string {
	return names.Slug(name + " " + version + " " + string(arch))
}
