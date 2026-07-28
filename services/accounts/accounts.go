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

// Package accounts is who can use this server, how they show who they are, and what each may
// do. All of that is decided here: a request is somebody's because Who said so.
package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/credential"
)

// Service is all of it.
type Service struct {
	db        *gorm.DB
	log       *slog.Logger
	now       func() time.Time
	directory Directory

	// tries is how often each address can still try a password, names how often each name can be
	// tried that has no account to count at, and unanswered how often an address can have the
	// directory asked while that does not answer.
	tries, names, unanswered *tries

	// setupUntil is when the first account can no longer be made: see setup.go.
	setupUntil time.Time
}

// New makes one, which asks the directory about whoever has no password here. The first account
// can be made for a while from now on.
func New(gdb *gorm.DB, log *slog.Logger, directory Directory) *Service {
	return &Service{
		db:         gdb,
		log:        log,
		now:        db.Now,
		directory:  directory,
		tries:      newTries(),
		names:      newTries(),
		unanswered: newTries(),
		setupUntil: db.Now().Add(setupFor),
	}
}

// Caller is who a request is from. They came with a session or with an API token, and the
// one they did not come with is nothing.
type Caller struct {
	User    models.User
	Session *models.Session
	Token   *models.APIToken

	// Role is what they may do in this request, which for a token can be less than what its
	// owner may.
	Role models.Role
}

// InPerson reports whether they are signed in, rather than a script with a token of theirs.
func (c *Caller) InPerson() bool { return c.Session != nil }

// Actor is them, for what is written down about what they do.
func (c *Caller) Actor() actor.Actor {
	who := actor.Actor{User: c.User.Username}
	if c.Token != nil {
		who.Token = c.Token.Name
	}
	return who
}

// Client is where somebody signs in from: an address, and what their browser says it is.
type Client struct {
	Address string
	Browser string
}

// Who says whose a credential is, which is a session's or an API token. Everything a request
// may do follows from this, so a session that ended or a token that was revoked is refused
// from the next request on.
func (s *Service) Who(ctx context.Context, given string) (*Caller, error) {
	switch {
	case credential.Is(given, credential.Session):
		return s.whoseSession(ctx, given)
	case credential.Is(given, credential.Token):
		return s.whoseToken(ctx, given)
	}
	// Nothing is looked up for what cannot be one.
	return nil, apierr.Unauthorized("What was sent is neither a session nor an API token.")
}

// shut reports whether an account lets nobody in: it was stopped here, or the groups that its
// owner has elsewhere no longer give them a role.
func shut(user *models.User) bool { return user.Disabled || !user.Role.Valid() }

// byName finds an account by what somebody signs in as.
func (s *Service) byName(ctx context.Context, username string) (*models.User, error) {
	if strings.ContainsRune(username, 0) {
		return nil, gorm.ErrRecordNotFound // PostgreSQL has no such texts, and calls it a fault to look for one.
	}
	var user models.User
	err := s.db.WithContext(ctx).Where("username = ?", foldUsername(username)).Take(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// Prune forgets sessions that are over, and tokens and places that have been of no use for
// months.
func (s *Service) Prune(ctx context.Context) error {
	now := s.now()
	ended := s.db.WithContext(ctx).Where("NOT ("+sessionWorks+")", sessionWorksAt(now)...).Delete(&models.Session{})
	long := now.Add(-keepGoneTokens)
	gone := s.db.WithContext(ctx).Where("revoked_at < ? OR expires_at < ?", long, long).Delete(&models.APIToken{})
	left := s.db.WithContext(ctx).Where("last_used_at < ?", now.Add(-keepPlaces)).Delete(&models.Place{})
	if err := errors.Join(ended.Error, gone.Error, left.Error); err != nil {
		return fmt.Errorf("forget old sessions, tokens and places: %w", err)
	}
	if ended.RowsAffected+gone.RowsAffected+left.RowsAffected > 0 {
		s.log.Debug("forgot old sessions, tokens and places",
			"sessions", ended.RowsAffected, "tokens", gone.RowsAffected, "places", left.RowsAffected)
	}
	return nil
}
