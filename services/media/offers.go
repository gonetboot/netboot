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
	"slices"
	"time"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
)

// Offer is a system that somebody can get.
type Offer struct {
	ID    string
	Label string
	Icon  string
	// Mirror is set when its files are published where a server may fetch them. Of any other
	// it takes an image that somebody has.
	Mirror   bool
	Releases []Release // the newest first. What is in no catalogue has none.
}

// Release is one version of it.
type Release struct {
	Version  string
	Name     string // what it is called with that: Debian 13
	Codename string
	Life

	// Answers is the answer file that goes with it, without what is in it. It is nil when there
	// is none on this server.
	Answers *models.Template

	Arches []Build
}

// Life is until when whoever makes a release mends it.
type Life struct {
	EndOfLife time.Time // the last day of that, or zero when nobody has said
	Ended     bool      // that day is over
}

func lifeOf(r catalogue.Release) Life { return Life{r.EndOfLife, r.Ended(db.Now())} }

// Build is a version for one kind of machine.
type Build struct {
	Arch models.Arch
	// Host is who publishes it, and Bytes about how much that is. Both are empty when nobody
	// does.
	Host  string
	Bytes int64
}

// Offers is all there are, in the order of the catalogue. The last is whatever else somebody
// has an image of.
func (s *Service) Offers(ctx context.Context) ([]Offer, error) {
	answers := map[string]*models.Template{} // Several systems share one.
	var all []Offer
	for _, system := range s.Catalogue.Systems() {
		if system.Bootloader {
			continue
		}
		offer := Offer{ID: system.ID, Label: system.Label, Icon: iconOf(system.ID), Releases: []Release{}}
		for _, r := range system.Releases {
			name := r.Boot(r.Arches[0]).Template
			if _, known := answers[name]; !known {
				file, err := s.answers(ctx, name)
				if err != nil {
					return nil, err
				}
				answers[name] = file
			}
			release := offered(system, r, answers[name])
			offer.Mirror = offer.Mirror || slices.ContainsFunc(release.Arches, func(b Build) bool { return b.Host != "" })
			offer.Releases = append(offer.Releases, release)
		}
		all = append(all, offer)
	}
	return all, nil
}

func offered(system catalogue.System, r catalogue.Release, answers *models.Template) Release {
	release := Release{
		Version: r.Version, Name: nameOf(system.Label, r, models.ArchX8664), Codename: r.Codename, Life: lifeOf(r), Answers: answers,
	}
	for _, arch := range r.Arches {
		from, _ := r.Download(arch)
		release.Arches = append(release.Arches, Build{Arch: arch, Host: from.Host(), Bytes: from.Bytes})
	}
	return release
}

// LoaderHosts is who publishes the bootloaders.
func (s *Service) LoaderHosts() []string {
	var hosts []string
	for _, r := range s.Catalogue.Loaders().Releases {
		from, _ := r.Download(r.Arches[0])
		for _, file := range from.Files {
			hosts = append(hosts, file.Host())
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts)
}

// Loaders is the last time that somebody got the bootloaders, or nil when nobody has.
func (s *Service) Loaders(ctx context.Context) (*System, error) {
	jobs := s.allJobs()
	var rows []models.Media
	if err := s.DB.WithContext(ctx).Where("system_name = ?", s.Catalogue.Loaders().ID).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	loaders := s.asItIs(rows[0], jobs[rows[0].ID])
	return &loaders, nil
}
