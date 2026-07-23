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
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// How many wrong passwords in a row lock an account, or one of the places that it is used from,
// and for how long. That opens by itself, because otherwise anybody could lock anybody out for
// good.
const (
	wrongToLock = 10
	lockedFor   = 15 * time.Minute
)

// guess is a password that somebody tries. It counts as a wrong one from before it is looked at.
// Of many that are sent at once, those after the tenth would otherwise be looked at as well while
// the first are being counted, and one of them can be the right one.
type guess struct {
	// user is whose account it is tried at, as that was when it was counted, and at is what it was
	// counted by. Where nobody has the name there is neither, and in a directory it is counted by
	// the name that was typed then.
	user *models.User
	at   counter
	name string

	right  bool
	locked bool // There were too many before it, so it is not looked at.
	last   bool // It is one too many, unless it is right.
}

// checkPassword says whether a password is that of an account, which is none where nobody has
// the name.
func (s *Service) checkPassword(ctx context.Context, user *models.User, password string, from Client) (guess, error) {
	var g guess
	nobodys := nobodysHash() // The first time, that waits for its turn as well.
	err := inTurn(ctx, func() (err error) {
		if user != nil && user.PasswordHash != "" {
			if g, err = s.count(ctx, user.ID, from); err != nil {
				return err
			}
		}
		if g.user == nil || g.locked {
			passwordIs(password, nobodys)
			return nil
		}
		g.right = passwordIs(password, g.user.PasswordHash)
		return nil
	})
	if err == nil {
		err = s.settle(ctx, g)
	}
	return g, err
}

// count writes down that a wrong password was tried at an account, before anybody has looked at
// whether it was.
func (s *Service) count(ctx context.Context, userID uint64, from Client) (guess, error) {
	var g guess
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		user, err := hold(tx, userID)
		if err != nil {
			return err
		}
		at, err := counterOf(tx, user, from)
		if err != nil {
			return err
		}
		now := s.now()
		g = guess{user: user, at: at, locked: at.Locked(now)}
		if g.locked {
			return nil
		}
		if at.FailedSignIns+1 < wrongToLock {
			return at.set(tx, at.FailedSignIns+1, nil)
		}
		g.last = true
		// Counted from the beginning after a lock, so that one more mistake is not a new one.
		return at.set(tx, 0, new(now.Add(lockedFor)))
	})
	if apierr.CodeOf(err) == apierr.CodeNotFound {
		return guess{}, nil // They were removed since somebody looked.
	}
	return g, err
}

// settle is for once it is known whether a guess was right. If it was, those before it were
// mistakes, and the count begins again, whether or not whoever made it is still there.
func (s *Service) settle(ctx context.Context, g guess) error {
	switch {
	case g.right && g.user == nil:
		s.names.giveBack(g.name, g.name, s.now())
	case g.right:
		return g.at.set(s.db.WithContext(context.WithoutCancel(ctx)), 0, nil)
	case g.last && g.at.place != "":
		s.log.WarnContext(ctx, "an account is locked for a place that it is used from, after too many wrong passwords from there",
			"user", g.user.Username, "from", g.at.place, "for", lockedFor)
	case g.last:
		s.log.WarnContext(ctx, "an account is locked after too many wrong passwords", "user", g.user.Username, "for", lockedFor)
	}
	return nil
}

// takeBack has a guess not count, because nobody could say whether it was right.
func (s *Service) takeBack(ctx context.Context, g guess) error {
	if g.user == nil {
		s.names.putBack(g.name, g.name, s.now())
		return nil
	}
	// Where that is locked, this is one of the ten that did it. That is looked at before it is
	// opened, also by MySQL, which goes by what it has set already, in the order of the names.
	oneLess := gorm.Expr("CASE WHEN locked_until > ? THEN ? WHEN failed_sign_ins > 0 THEN failed_sign_ins - 1 ELSE 0 END",
		s.now(), wrongToLock-1)
	return g.at.set(s.db.WithContext(context.WithoutCancel(ctx)), oneLess, nil)
}
