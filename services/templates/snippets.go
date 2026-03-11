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

package templates

import (
	"context"
	"slices"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
)

// Snippet is what is in one, by the name that a file includes it by. That may be written as it
// is in an address: "find-disk" is also what somebody has called Find disk since.
func (s *Service) Snippet(ctx context.Context, name string) (string, error) {
	var all []models.Snippet
	if err := s.db.WithContext(ctx).Select("id", "name").Find(&all).Error; err != nil {
		return "", err
	}
	at := slices.IndexFunc(all, func(one models.Snippet) bool { return one.Name == name })
	if slug := names.Slug(name); at < 0 && slug != "" {
		at = slices.IndexFunc(all, func(one models.Snippet) bool { return names.Slug(one.Name) == slug })
	}
	if at < 0 {
		return "", apierr.NotFound("There is no snippet “%s”.", name)
	}
	var found models.Snippet
	err := s.db.WithContext(ctx).Take(&found, all[at].ID).Error
	return found.Body, err
}
