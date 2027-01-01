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

package accounts

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/signin"
)

// Directory is where people can have their password in place of here. What its errors mean is
// in services/signin: only an Unauthorized is a wrong guess, and an Unavailable says nothing
// about anybody.
type Directory interface {
	// Attached reports whether there is one to ask.
	Attached() bool
	// SignIn is who has a name and a password there.
	SignIn(ctx context.Context, name, password string) (Outsider, error)
	// Find is who has a name there. That nobody does is a NotFound.
	Find(ctx context.Context, name string) (Outsider, error)
}

// signInThere asks the directory about a name that nobody has a password for here. The user is
// whose name it is, if it is anybody's.
//
// It is asked no more often than a password here can be tried. One that does not answer costs
// nobody a try, because then somebody else would have none left for an account that is kept
// here. How often it can be asked in vain is counted by itself.
func (s *Service) signInThere(ctx context.Context, user *models.User, with Credentials, from Client) (*Signed, error) {
	name := typedName(with.Username)
	g, err := s.countThere(ctx, user, name, from)
	if err != nil {
		return nil, err
	}
	if g.locked {
		if err := likeNobodys(ctx, with.Password); err != nil {
			return nil, err
		}
		s.sayRefused(ctx, user, from)
		return nil, dontGoTogether()
	}
	var who Outsider
	wait := s.unanswered.take(from.Address, name, s.now())
	if wait == 0 {
		who, err = s.askThere(ctx, with)
	}
	if wait > 0 || apierr.CodeOf(err) == apierr.CodeUnavailable {
		s.tries.putBack(from.Address, name, s.now())
		if wait > 0 {
			err = tooMany(wait)
		}
		return nil, cmp.Or(s.takeBack(ctx, g), err)
	}
	s.unanswered.putBack(from.Address, name, s.now())
	if err != nil && apierr.CodeOf(err) == "" {
		return nil, err // They have gone, or it is a fault of ours.
	}

	// Whatever else is wrong with them, the password was right.
	g.right = apierr.CodeOf(err) != apierr.CodeUnauthorized
	if err := s.settle(ctx, g); err != nil {
		return nil, err
	}
	if !g.right {
		s.sayRefused(ctx, user, from)
		return nil, err
	}
	if err != nil {
		known := ""
		if user != nil {
			known = user.Username
		}
		s.log.InfoContext(ctx, "somebody was kept out by the directory", "user", known, "from", from.Address, "why", apierr.Message(err))
		return nil, err
	}
	signed, err := s.LetIn(ctx, who, with.Remember, from)
	if err != nil {
		return nil, err
	}
	s.tries.giveBack(from.Address, name, s.now())
	return signed, nil
}

// countThere counts a password that the directory is about to be asked about: at the account of
// whose name it is, and by the name where nobody has come with that yet.
func (s *Service) countThere(ctx context.Context, user *models.User, name string, from Client) (g guess, err error) {
	if user != nil && user.Source == models.SourceDirectory {
		g, err = s.count(ctx, user.ID, from)
	}
	if err == nil && g.user == nil {
		g = guess{name: name, locked: s.names.take(name, name, s.now()) > 0}
	}
	return g, err
}

// typedName is what a name is counted by that was typed. It is of any length, and may be a
// password in the wrong field, so it is not kept as it is.
func typedName(name string) string {
	sum := sha256.Sum256([]byte(foldUsername(name)))
	return hex.EncodeToString(sum[:])
}

// askThere has a password checked there, and here against nobody's at the same time. A directory
// is mostly quicker than that, and then nobody can tell from how long it takes which of the
// two has an account by that name.
func (s *Service) askThere(ctx context.Context, with Credentials) (Outsider, error) {
	var here error
	var hash sync.WaitGroup
	hash.Go(func() { here = likeNobodys(ctx, with.Password) })
	who, err := s.directory.SignIn(ctx, with.Username, with.Password)
	hash.Wait()
	if here != nil { // Whoever asked has gone.
		return Outsider{}, here
	}
	return who, err
}

// addFromDirectory makes the account of somebody who has not been here yet. They are looked for
// there, because the account belongs to whom the directory means and not to a name, and because
// their groups say what they may do.
func (s *Service) addFromDirectory(ctx context.Context, name string) (*models.User, error) {
	refuse := func(field, format string, args ...any) error {
		wrong := apierr.Fields{}
		wrong.Add(field, format, args...)
		return wrong.Err()
	}
	if name = strings.TrimSpace(name); name == "" {
		return nil, refuse("username", nameNeeded)
	}
	if !s.directory.Attached() {
		return nil, refuse("source", "There is no directory to have them from.")
	}
	who, err := s.directory.Find(ctx, name)
	if apierr.CodeOf(err) == apierr.CodeNotFound {
		return nil, refuse("username", "%s", apierr.Message(err))
	}
	if err != nil {
		return nil, err
	}
	if !who.Role.Valid() {
		return nil, refuse("username", "They are in no group that can use Netboot.")
	}

	var made *change
	err = s.orAgain(ctx, func(tx *gorm.DB) error {
		user, err := known(tx, who)
		if err == nil {
			return refuse("username", "%s is here already.", user.Username)
		}
		if !db.IsNotFound(err) {
			return err
		}
		if made, err = newcomer(tx, who); err != nil {
			return err
		}
		return made.write(tx)
	})
	if errors.Is(err, errTaken) {
		return nil, refuse("username", "Somebody else is called %s here.", foldUsername(cleaned(who.Username)))
	}
	if err != nil {
		return nil, err
	}
	s.tell(ctx, made)
	return made.user, nil
}

// triedOut is what a password is tried on where the directory is set up, whosever it is.
const triedOut = "the settings"

// TakeTry is for whoever tries a password out where the directory is set up. It is counted as at
// the door, and EndTry says how it went.
func (s *Service) TakeTry(from Client) error {
	if wait := s.tries.take(from.Address, triedOut, s.now()); wait > 0 {
		return tooMany(wait)
	}
	return nil
}

// EndTry gives that one back when the password was right, or nobody was asked about it. The
// others stay spent: the settings can also be those of a directory that says yes to anybody.
func (s *Service) EndTry(from Client, went signin.State) {
	if went != signin.Failed {
		s.tries.putBack(from.Address, triedOut, s.now())
	}
}

// KeptHere reports whether a name is that of an account whose password is here. The directory is
// never asked about such a name.
func (s *Service) KeptHere(ctx context.Context, name string) (bool, error) {
	user, err := s.byName(ctx, name)
	if db.IsNotFound(err) {
		return false, nil
	}
	return err == nil && user.Source == models.SourceLocal, err
}

// Neighbourhood is what counts as one address: see tries.
func Neighbourhood(address string) string { return neighbourhood(address) }
