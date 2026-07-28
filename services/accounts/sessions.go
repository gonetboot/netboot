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
	"github.com/gonetboot/netboot/services/credential"
)

const (
	// sessionFor is how long a session lasts, and idleFor how long it may go unused, so that a
	// browser left open somewhere is of no use to whoever finds it the next day.
	sessionFor = 12 * time.Hour
	idleFor    = 8 * time.Hour

	// rememberFor is how long one lasts for somebody who asked to stay signed in, used or not.
	rememberFor = 30 * 24 * time.Hour

	// noteEvery is how often it is written down that a session was used. It is worth less than
	// a write with every request.
	noteEvery = time.Minute
)

// sessionWorks is which sessions still let anybody in, and sessionWorksAt its values.
const sessionWorks = "expires_at > ? AND (remembered = ? OR last_seen_at > ?)"

func sessionWorksAt(now time.Time) []any { return []any{now, true, now.Add(-idleFor)} }

func (s *Service) whoseSession(ctx context.Context, given string) (*Caller, error) {
	now := s.now()
	var session models.Session
	err := s.db.WithContext(ctx).Preload("User").
		Where("digest = ?", credential.Digest(given)).Where(sessionWorks, sessionWorksAt(now)...).
		Take(&session).Error
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	if err != nil || shut(&session.User) {
		return nil, notSignedIn()
	}
	if now.Sub(session.LastSeenAt) >= noteEvery {
		s.note(ctx, &models.Session{ID: session.ID}, "last_seen_at", now)
		session.LastSeenAt = now
	}
	return &Caller{User: session.User, Session: &session, Role: session.User.Role}, nil
}

func notSignedIn() error {
	return apierr.Unauthorized("You are not signed in any more. Sign in again.")
}

// stillIn holds the account of somebody who is signed in, and refuses them if they are not any
// more. It is for what outlasts their session. They can have been shut out since the request
// was let in, and whoever did that takes it that nothing of theirs is left.
func (s *Service) stillIn(tx *gorm.DB, who *Caller) (*models.User, error) {
	user, err := hold(tx, who.User.ID)
	if apierr.CodeOf(err) == apierr.CodeNotFound {
		return nil, notSignedIn()
	}
	if err != nil {
		return nil, err
	}
	var sessions []uint64
	err = tx.Model(&models.Session{}).Where("id = ?", who.Session.ID).
		Where(sessionWorks, sessionWorksAt(s.now())...).Pluck("id", &sessions).Error
	if err == nil && (len(sessions) == 0 || shut(user)) {
		err = notSignedIn()
	}
	return user, err
}

// note writes down when a session or a token was used. A request is not refused because that
// did not work.
func (s *Service) note(ctx context.Context, what any, column string, now time.Time) {
	if err := s.db.WithContext(ctx).Model(what).UpdateColumn(column, now).Error; err != nil {
		s.log.WarnContext(ctx, "could not write down that a credential was used", "error", err)
	}
}

// Sessions is where somebody is signed in, the last used first.
func (s *Service) Sessions(ctx context.Context, who *Caller) ([]models.Session, error) {
	var sessions []models.Session
	err := s.db.WithContext(ctx).
		Where("user_id = ?", who.User.ID).Where(sessionWorks, sessionWorksAt(s.now())...).
		Order("last_seen_at DESC, id DESC").Find(&sessions).Error
	return sessions, err
}

// EndSession signs one of somebody's browsers out.
func (s *Service) EndSession(ctx context.Context, who *Caller, id uint64) error {
	result := s.db.WithContext(ctx).Where("user_id = ?", who.User.ID).Delete(&models.Session{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apierr.NotFound("That browser is signed out already.")
	}
	s.log.InfoContext(ctx, "a session was ended", "session", id)
	return nil
}

// EndOtherSessions signs somebody out everywhere but where they are.
func (s *Service) EndOtherSessions(ctx context.Context, who *Caller) error {
	result := s.db.WithContext(ctx).Where("user_id = ? AND id <> ?", who.User.ID, who.Session.ID).Delete(&models.Session{})
	if result.RowsAffected > 0 {
		s.log.InfoContext(ctx, "every other session was ended", "sessions", result.RowsAffected)
	}
	return result.Error
}
