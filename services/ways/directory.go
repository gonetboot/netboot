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

package ways

import (
	"context"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/directory"
)

// Directory is the one that the ordinary form asks about whoever has no password here.
func (s *Service) Directory() accounts.Directory { return attached{s} }

type attached struct{ ways *Service }

// Attached is so for one that is on. Whether it answers is another question: one that does not
// is no reason to tell people that they have mistyped their password.
func (a attached) Attached() bool {
	set := a.ways.ways[models.SourceDirectory].now()
	return set.client != nil || set.wrong != nil
}

func (a attached) SignIn(ctx context.Context, name, password string) (accounts.Outsider, error) {
	return a.who(func(d *directory.Directory) (signin.Person, error) { return d.SignIn(ctx, name, password) })
}

func (a attached) Find(ctx context.Context, name string) (accounts.Outsider, error) {
	return a.who(func(d *directory.Directory) (signin.Person, error) { return d.Find(ctx, name) })
}

func (a attached) who(is func(*directory.Directory) (signin.Person, error)) (accounts.Outsider, error) {
	one, set, err := ready[directoryClient](a.ways, models.SourceDirectory)
	if err != nil {
		return accounts.Outsider{}, err
	}
	person, err := is(one.Directory)
	a.ways.ways[models.SourceDirectory].heard(set, err)
	if err != nil {
		return accounts.Outsider{}, err
	}
	return a.ways.outsider(models.SourceDirectory, person, set.values.Directory.Roles), nil
}
