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
	"math"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// How long a password is. There is no rule about what is in it: such rules lead to the same
// few tricks, and it is length that takes long to guess.
const (
	shortestPassword = 12
	longestPassword  = 1024
)

// checkNewPassword says what is wrong with a password somebody wants, if anything.
func checkNewPassword(wrong apierr.Fields, field, password string) {
	// Counted in letters, not in bytes, or some alphabets would get away with fewer.
	switch n := utf8.RuneCountInString(password); {
	case n == 0:
		wrong.Add(field, "A password is needed.")
	case n < shortestPassword:
		wrong.Add(field, "It has %d %s, and needs at least %d.", n, plural(n, "character"), shortestPassword)
	case n > longestPassword:
		wrong.Add(field, "It has %d characters, and may have %d at most.", n, longestPassword)
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// notYourPassword is said of the one that somebody has to know to have another.
const notYourPassword = "This is not your password."

// ChangePassword gives somebody another password, who knows the one they have. Everywhere
// else they are signed out, and their tokens stop working: a password is mostly changed in a
// hurry, and whoever knew the old one may have used it.
func (s *Service) ChangePassword(ctx context.Context, who *Caller, current, next string, from Client) error {
	if who.User.Source != models.SourceLocal {
		return apierr.Conflict("Your organisation looks after your password, so it is not changed here.")
	}
	// Counted as at the door, or an open browser would be a place to guess in peace.
	g, err := s.checkPassword(ctx, &who.User, current, from)
	if err != nil {
		return err
	}
	if g.locked {
		minutes := int(math.Ceil(g.at.LockedUntil.Sub(s.now()).Minutes()))
		return apierr.TooMany("Too many wrong passwords. Try again in %d %s.", minutes, plural(minutes, "minute"))
	}
	wrong := apierr.Fields{}
	if !g.right {
		wrong.Add("current", notYourPassword)
	}
	checkNewPassword(wrong, "password", next)
	if g.right && current == next {
		wrong.Add("password", "This is the password you have now.")
	}
	if err := wrong.Err(); err != nil {
		return err
	}
	hash, err := hashPassword(ctx, next)
	if err != nil {
		return err
	}
	err = db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		user, err := s.stillIn(tx, who)
		if err != nil {
			return err
		}
		if user.PasswordHash != g.user.PasswordHash { // It was changed since that one was checked.
			wrong.Add("current", notYourPassword)
			return wrong.Err()
		}
		return s.setPassword(tx, user.ID, hash, false, who.Session.ID)
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "a password was changed", "user", who.User.Username)
	return nil
}

// ResetPassword gives somebody a password they have to change, for when they have lost
// theirs. It opens an account that is locked, and all the places that it is used from.
func (s *Service) ResetPassword(ctx context.Context, by *Caller, id uint64, password string) error {
	if by.User.ID == id {
		return apierr.Conflict("Change your own password on your profile, where the one you have is asked for.")
	}
	user, err := s.User(ctx, id)
	if err != nil {
		return err
	}
	if user.Source != models.SourceLocal {
		return apierr.Conflict("The password of %s is not kept here.", user.Username)
	}
	wrong := apierr.Fields{}
	checkNewPassword(wrong, "password", password)
	if err := wrong.Err(); err != nil {
		return err
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return err
	}
	if err := db.InTx(ctx, s.db, func(tx *gorm.DB) error { return s.setPassword(tx, id, hash, true) }); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "a password was reset", "user", user.Username)
	return nil
}

func (s *Service) setPassword(tx *gorm.DB, userID uint64, hash string, chosenForThem bool, staySignedIn ...uint64) error {
	err := tx.Model(&models.User{ID: userID}).Updates(map[string]any{
		"password_hash": hash, "must_change_password": chosenForThem, "failed_sign_ins": 0, "locked_until": nil,
	}).Error
	if err != nil {
		return err
	}
	// What was wrong before says nothing about this one, wherever it was tried.
	err = tx.Model(&models.Place{}).Where("user_id = ?", userID).
		UpdateColumns(map[string]any{"failed_sign_ins": 0, "locked_until": nil}).Error
	if err != nil {
		return err
	}
	return s.shutOut(tx, userID, staySignedIn...)
}
