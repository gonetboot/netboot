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
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/credential"
)

const (
	// prefixShown is how much of a token is kept to know it by, which leaves far too much to
	// guess.
	prefixShown = len(credential.Token) + 4

	// keepGoneTokens is how long a token that no longer works stays on its owner's list.
	keepGoneTokens = 90 * 24 * time.Hour
)

func (s *Service) whoseToken(ctx context.Context, given string) (*Caller, error) {
	var token models.APIToken
	err := s.db.WithContext(ctx).Preload("User").Where("digest = ?", credential.Digest(given)).Take(&token).Error
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	now := s.now()
	if err != nil || !token.Works(now) || shut(&token.User) {
		return nil, apierr.Unauthorized("This API token is not valid.")
	}
	if token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) >= noteEvery {
		s.note(ctx, &models.APIToken{ID: token.ID}, "last_used_at", now)
		token.LastUsedAt = &now
	}
	// Whoever made it may do less now than they could then.
	return &Caller{User: token.User, Token: &token, Role: min(token.Role, token.User.Role)}, nil
}

// Tokens is what somebody's scripts come with, the newest first, and those that no longer
// work as well.
func (s *Service) Tokens(ctx context.Context, who *Caller) ([]models.APIToken, error) {
	var tokens []models.APIToken
	err := s.db.WithContext(ctx).Where("user_id = ?", who.User.ID).Order("created_at DESC, id DESC").Find(&tokens).Error
	return tokens, err
}

// NewToken is a token somebody wants.
type NewToken struct {
	Name string
	Role models.Role
	// ExpiresAt is nothing for one that works until it is revoked.
	ExpiresAt *time.Time
}

// MakeToken makes one. What a script has to send is returned here and never again.
func (s *Service) MakeToken(ctx context.Context, who *Caller, want NewToken) (string, *models.APIToken, error) {
	wrong := apierr.Fields{}
	name := checkText(wrong, "name", want.Name)
	if name == "" {
		wrong.Add("name", "Say what will use it, so that you know it again.")
	}
	checkRole(wrong, want.Role)
	if want.Role > who.Role {
		wrong.Add("role", "A token may do no more than you may, and you are %s.", withArticle(who.Role))
	}
	if want.ExpiresAt != nil && !want.ExpiresAt.After(s.now()) {
		wrong.Add("expires_at", "This has to be in the future.")
	}
	if err := wrong.Err(); err != nil {
		return "", nil, err
	}

	secret, digest := credential.New(credential.Token)
	token := models.APIToken{
		UserID: who.User.ID, Name: name, Digest: digest, Prefix: secret[:prefixShown], Role: want.Role,
	}
	if want.ExpiresAt != nil {
		at := want.ExpiresAt.UTC().Truncate(time.Millisecond)
		token.ExpiresAt = &at
	}
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if _, err := s.stillIn(tx, who); err != nil {
			return err
		}
		token.ID = 0 // From a try that was undone.
		return tx.Omit("User").Create(&token).Error
	})
	if err != nil {
		return "", nil, err
	}
	s.log.InfoContext(ctx, "an API token was made", "token", name, "role", want.Role)
	return secret, &token, nil
}

// RevokeToken ends one of somebody's tokens. It stays on their list for a while.
func (s *Service) RevokeToken(ctx context.Context, who *Caller, id uint64) error {
	result := s.db.WithContext(ctx).Model(&models.APIToken{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, who.User.ID).
		UpdateColumn("revoked_at", s.now())
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apierr.NotFound("There is no such token, or it was revoked already.")
	}
	s.log.InfoContext(ctx, "an API token was revoked", "token_id", id)
	return nil
}

func withArticle(role models.Role) string {
	if strings.HasPrefix(role.String(), "v") {
		return "a " + role.String()
	}
	return "an " + role.String()
}
