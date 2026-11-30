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
	"strings"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

const (
	// mostOfAList is how large the list of systems may get. The first one had 19 KB.
	mostOfAList = 1 << 20
	// listFor is how long it may take, while somebody looks at the button that they have pressed.
	listFor = 20 * time.Second
)

// Newest gets the newest list of what there is to get, and says what is new in it. That can be had
// at once.
func (s *Service) Newest(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, listFor, apierr.Unavailable("The newest list did not come within 20 seconds. This server may have no way to GitHub."))
	defer cancel()
	text, err := s.Fetch.Read(ctx, s.NewestList, mostOfAList)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, system := range s.Catalogue.Systems() {
		for _, release := range system.Releases {
			known[system.ID+" "+release.Version] = true
		}
	}
	if err := s.Catalogue.Renew(text); err != nil {
		return nil, err
	}
	added := []string{}
	for _, system := range s.Catalogue.Systems() {
		for _, release := range system.Releases {
			if !system.Bootloader && !known[system.ID+" "+release.Version] {
				added = append(added, nameOf(system.Label, release, models.ArchX8664))
			}
		}
	}
	s.Log.InfoContext(ctx, "somebody got the newest list of systems", "of", s.Catalogue.Updated().Format(time.DateOnly), "new", strings.Join(added, ", "))
	return added, nil
}
