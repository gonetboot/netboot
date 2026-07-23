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
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/credential"
)

// Credentials is what somebody signs in with.
type Credentials struct {
	Username string
	Password string
	// Remember is that they want to stay signed in.
	Remember bool
}

// Signed is somebody who has signed in.
type Signed struct {
	Caller
	// Credential is what their browser shows from now on. It is here and nowhere else.
	Credential string
}

// SignIn lets somebody in with their password.
//
// A name nobody has, a wrong password and an account that is locked are answered alike, and
// take as long. Told apart, they would say who has an account, and to somebody guessing at a
// locked one, which guess was right.
func (s *Service) SignIn(ctx context.Context, with Credentials, from Client) (signed *Signed, err error) {
	name := typedName(with.Username)
	if wait := s.tries.take(from.Address, name, s.now()); wait > 0 {
		return nil, tooMany(wait)
	}
	defer func() {
		// It is not for them to pay for what goes wrong here, unless they did not wait for it.
		if err != nil && apierr.CodeOf(err) == "" && ctx.Err() == nil {
			s.tries.putBack(from.Address, name, s.now())
		}
	}()
	user, err := s.byName(ctx, with.Username)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	if (user == nil || user.Source != models.SourceLocal) && s.directory.Attached() {
		return s.signInThere(ctx, user, with, from)
	}
	g, err := s.checkPassword(ctx, user, with.Password, from)
	if err != nil {
		return nil, err
	}
	if !g.right {
		s.sayRefused(ctx, user, from)
		return nil, dontGoTogether()
	}
	signed, err = s.begin(ctx, s.db, g.user, with.Remember, from)
	switch apierr.CodeOf(err) {
	case apierr.CodeUnauthorized:
		s.sayRefused(ctx, user, from)
	case apierr.CodeForbidden:
		// Whoever gets this far has shown that the account is theirs, and can be told.
		s.log.InfoContext(ctx, "a sign-in was refused, to an account that is stopped", "user", user.Username, "from", from.Address)
	}
	if err != nil {
		return nil, err
	}
	s.tries.giveBack(from.Address, name, s.now())
	s.renewHash(ctx, g.user, with.Password)
	return signed, nil
}

// sayRefused writes down that somebody was, and to whose account if it is anybody's.
func (s *Service) sayRefused(ctx context.Context, user *models.User, from Client) {
	if user == nil {
		// The name is not written down: some of these are passwords, in the wrong field.
		s.log.InfoContext(ctx, "a sign-in was refused, by a name that nobody has", "from", from.Address)
		return
	}
	s.log.InfoContext(ctx, "a sign-in was refused", "user", user.Username, "from", from.Address)
}

func tooMany(wait time.Duration) error {
	return apierr.TooMany("Too many tries. Wait a minute, then try again.").
		With(apierr.RetryAfter, int(math.Ceil(wait.Seconds())))
}

func dontGoTogether() error {
	return apierr.Unauthorized("That name and that password don’t go together.")
}

func stopped() error {
	return apierr.Forbidden("This account can’t sign in here any more. Ask whoever looks after Netboot.")
}

// renewHash makes the hash again when it cost less than one does now. This is the only time
// the password is there to make it from.
func (s *Service) renewHash(ctx context.Context, user *models.User, password string) {
	if !cheaper(user.PasswordHash) {
		return
	}
	hash, err := hashPassword(ctx, password)
	if err == nil {
		err = db.InTx(ctx, s.db, func(tx *gorm.DB) error {
			is, err := hold(tx, user.ID)
			if err != nil || is.PasswordHash != user.PasswordHash {
				return err // They have another password by now.
			}
			return tx.Model(is).UpdateColumn("password_hash", hash).Error
		})
	}
	if err != nil {
		// They are who they say they are all the same.
		s.log.WarnContext(ctx, "a password could not be kept in today’s form", "user", user.Username, "error", err)
	}
}

// begin gives somebody who has shown who they are a session. To check a password takes a while,
// in which they can have been given another, and whoever came with the old one was signed out
// then. So it still has to be the one that was checked.
func (s *Service) begin(ctx context.Context, gdb *gorm.DB, user *models.User, remember bool, from Client) (*Signed, error) {
	now := s.now()
	cookie, digest := credential.New(credential.Session)
	session := models.Session{
		UserID:     user.ID,
		Digest:     digest,
		Remembered: remember,
		Browser:    cut(from.Browser, 512),
		Address:    from.Address,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(sessionFor),
	}
	if remember {
		session.ExpiresAt = now.Add(rememberFor)
	}
	var is *models.User
	err := db.InTx(ctx, gdb, func(tx *gorm.DB) (err error) {
		is, err = hold(tx, user.ID)
		switch {
		case apierr.CodeOf(err) == apierr.CodeNotFound, err == nil && is.PasswordHash != user.PasswordHash:
			return dontGoTogether()
		case err != nil:
			return err
		case is.Disabled:
			return stopped()
		}
		if err := tx.Model(is).UpdateColumn("last_sign_in_at", now).Error; err != nil {
			return err
		}
		if err := notePlace(tx, is, from, now); err != nil {
			return err
		}
		session.ID = 0 // From a try that was undone.
		return tx.Omit("User").Create(&session).Error
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "signed in", "user", is.Username, "from", from.Address, "with", is.Source)
	return &Signed{Credential: cookie, User: *is, Session: &session, Role: is.Role}, nil
}

// cut keeps as much of a text as a column holds, and no half letters.
func cut(text string, longest int) string {
	letters := []rune(text)
	return string(letters[:min(len(letters), longest)])
}
