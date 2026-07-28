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

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// NewUser is an account somebody wants made. Its password is one the person has to change.
type NewUser struct {
	Username string
	FullName string
	Email    string
	Role     models.Role
	Password string

	// Source is this server when it is nothing. Of somebody from the directory, only the name is
	// wanted: it knows the rest.
	Source models.Source
}

// nameNeeded is said of an account without one.
const nameNeeded = "A name to sign in with is needed."

// newUser checks what an account is to be made of, and makes it without keeping it.
func newUser(ctx context.Context, want NewUser) (*models.User, error) {
	wrong := apierr.Fields{}
	user := &models.User{
		Username: foldUsername(checkText(wrong, "username", want.Username)),
		FullName: checkText(wrong, "full_name", want.FullName),
		Email:    checkEmail(wrong, want.Email),
		Role:     want.Role,
		Source:   models.SourceLocal,

		MustChangePassword: true,
	}
	if user.Username == "" {
		wrong.Add("username", nameNeeded)
	}
	checkRole(wrong, want.Role)
	checkNewPassword(wrong, "password", want.Password)
	if err := wrong.Err(); err != nil {
		return nil, err
	}
	hash, err := hashPassword(ctx, want.Password)
	user.PasswordHash = hash
	return user, err
}

// AddUser makes an account.
func (s *Service) AddUser(ctx context.Context, want NewUser) (*models.User, error) {
	switch want.Source {
	case "", models.SourceLocal:
	case models.SourceDirectory:
		return s.addFromDirectory(ctx, want.Username)
	default:
		wrong := apierr.Fields{}
		wrong.Add("source", "Only people of this server and of the directory can be added. Others are when they first sign in.")
		return nil, wrong.Err()
	}
	user, err := newUser(ctx, want)
	if err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Create(user).Error; err != nil {
		if db.IsDuplicateKey(err) {
			wrong := apierr.Fields{}
			wrong.Add("username", "Somebody else has this name.")
			return nil, wrong.Err()
		}
		return nil, err
	}
	s.log.InfoContext(ctx, "an account was made", "user", user.Username, "role", user.Role)
	return user, nil
}

// Users is a part of everybody, by name, and how many there are.
func (s *Service) Users(ctx context.Context, limit, offset int) ([]models.User, int64, error) {
	var total int64
	if err := s.db.WithContext(ctx).Model(&models.User{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []models.User
	err := s.withLocked(s.db.WithContext(ctx)).Order("username").Limit(limit).Offset(offset).Find(&users).Error
	return users, total, err
}

// User is one of them.
func (s *Service) User(ctx context.Context, id uint64) (*models.User, error) {
	return findUser(s.withLocked(s.db.WithContext(ctx)), id)
}

// withLocked has people read with those of their places that are locked, for whoever is to be
// told about that.
func (s *Service) withLocked(tx *gorm.DB) *gorm.DB {
	return tx.Preload("Places", "locked_until > ?", s.now())
}

func findUser(tx *gorm.DB, id uint64) (*models.User, error) {
	var user models.User
	if err := tx.Take(&user, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("This person is not here.")
		}
		return nil, err
	}
	return &user, nil
}

// hold takes somebody's account for the rest of a transaction, and reads it as it is then. Its
// row is written to first, though nothing in it changes: whatever else is done with it at the
// same moment has to wait then. It is read for writing, because MySQL otherwise shows what was
// there when the transaction first read anything.
func hold(tx *gorm.DB, id uint64) (*models.User, error) {
	err := tx.Model(&models.User{}).Where("id = ?", id).UpdateColumn("last_sign_in_at", gorm.Expr("last_sign_in_at")).Error
	if err != nil {
		return nil, err
	}
	return findUser(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
}

// UserChange is what is to be different about somebody. What is nothing stays as it is.
type UserChange struct {
	FullName *string
	Email    *string
	Role     *models.Role
	Disabled *bool
}

// ChangeUser changes an account. Somebody who may no longer sign in is out at once.
func (s *Service) ChangeUser(ctx context.Context, by *Caller, id uint64, change UserChange) (*models.User, error) {
	wrong := apierr.Fields{}
	columns := map[string]any{}
	if change.FullName != nil {
		columns["full_name"] = checkText(wrong, "full_name", *change.FullName)
	}
	if change.Email != nil {
		columns["email"] = checkEmail(wrong, *change.Email)
	}
	if change.Role != nil {
		checkRole(wrong, *change.Role)
		columns["role"] = *change.Role
	}
	if change.Disabled != nil {
		columns["disabled"] = *change.Disabled
	}
	if err := wrong.Err(); err != nil {
		return nil, err
	}

	stops := change.Disabled != nil && *change.Disabled
	if stops && by.User.ID == id {
		return nil, apierr.Conflict("You can’t stop yourself from signing in. Another admin can.")
	}

	var user *models.User
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) (err error) {
		if user, err = findUser(tx, id); err != nil || len(columns) == 0 {
			return err
		}
		if stops || (change.Role != nil && *change.Role != models.RoleAdmin) {
			if err := leaveAnAdmin(tx, user); err != nil {
				return err
			}
		}
		if err := tx.Model(user).Updates(columns).Error; err != nil {
			return err
		}
		if stops {
			if err := s.shutOut(tx, id); err != nil {
				return err
			}
		}
		user, err = findUser(s.withLocked(tx), id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "an account was changed", "user", user.Username, "role", user.Role, "disabled", user.Disabled)
	return user, nil
}

// leaveAnAdmin refuses what would leave nobody who can look after this server: there is no
// way back from that. An admin whose password is kept here is not made up for by one from
// outside, who gets in only as long as somebody else answers for them. The rows are held until
// the change is made, so that two admins cannot remove each other at the same time.
func leaveAnAdmin(tx *gorm.DB, user *models.User) error {
	if user.Role != models.RoleAdmin || user.Disabled {
		return nil
	}
	var admins []models.User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("role = ? AND disabled = ?", models.RoleAdmin, false).Order("id").Find(&admins).Error
	if err != nil {
		return err
	}
	for _, other := range admins {
		if other.ID != user.ID && (other.Source == models.SourceLocal || user.Source != models.SourceLocal) {
			return nil
		}
	}
	if len(admins) > 1 {
		return apierr.Conflict("%s is the only admin whose password is kept here, which works when nothing else does. "+
			"Make somebody else like that an admin first.", user.Username)
	}
	return apierr.Conflict("%s is the only admin. Make somebody else one first.", user.Username)
}

// shutOut ends all of somebody's sessions and tokens but one session, if one is to stay.
func (s *Service) shutOut(tx *gorm.DB, userID uint64, but ...uint64) error {
	sessions := tx.Where("user_id = ?", userID)
	if len(but) > 0 {
		sessions = sessions.Where("id NOT IN ?", but)
	}
	if err := sessions.Delete(&models.Session{}).Error; err != nil {
		return err
	}
	return tx.Model(&models.APIToken{}).Where("user_id = ? AND revoked_at IS NULL", userID).
		UpdateColumn("revoked_at", s.now()).Error
}

// DeleteUser removes an account, with its sessions and its tokens.
func (s *Service) DeleteUser(ctx context.Context, by *Caller, id uint64) error {
	if by.User.ID == id {
		return apierr.Conflict("You can’t delete yourself. Another admin can.")
	}
	var user *models.User
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) (err error) {
		if user, err = findUser(tx, id); err != nil {
			return err
		}
		if err := leaveAnAdmin(tx, user); err != nil {
			return err
		}
		return tx.Delete(user).Error
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "an account was deleted", "user", user.Username)
	return nil
}
