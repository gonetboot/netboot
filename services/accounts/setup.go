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
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// setupFor is how long after a start the first account can be made. Whoever opens the page
// first makes it, because there is nobody to ask yet, and a server that was started and then
// forgotten must not wait for whoever that may be. Starting it again opens it again, which
// only whoever runs it can do.
const setupFor = 30 * time.Minute

// Setup is whether the first account is still to be made.
type Setup struct {
	Needed bool
	// Open is whether it can be made now.
	Open bool
}

// Setup says whether the first account is still to be made.
func (s *Service) Setup(ctx context.Context) (Setup, error) {
	anybody, err := hasUsers(s.db.WithContext(ctx))
	if err != nil {
		return Setup{}, err
	}
	return Setup{Needed: !anybody, Open: !anybody && s.now().Before(s.setupUntil)}, nil
}

func hasUsers(tx *gorm.DB) (bool, error) {
	var ids []uint64
	err := tx.Model(&models.User{}).Limit(1).Pluck("id", &ids).Error
	return len(ids) > 0, err
}

// MakeFirst makes the first account, which is an admin's, and signs them in.
func (s *Service) MakeFirst(ctx context.Context, username, password string, from Client) (*Signed, error) {
	setup, err := s.Setup(ctx)
	if err != nil {
		return nil, err
	}
	switch { // before anything is worked out for whoever asks, who can be anybody
	case !setup.Needed:
		return nil, setUpAlready()
	case !setup.Open:
		return nil, apierr.Forbidden("Setup has closed. Start the server again to open it.")
	}
	user, err := newUser(ctx, NewUser{Username: username, Password: password, Role: models.RoleAdmin})
	if err != nil {
		return nil, err
	}
	user.MustChangePassword = false // They chose it themselves.

	var signed *Signed
	err = db.InTx(ctx, s.db, func(tx *gorm.DB) (err error) {
		if err := s.makeFirst(tx, user); err != nil {
			return err
		}
		signed, err = s.begin(ctx, tx, user, false, from)
		return err
	})
	return signed, err
}

func setUpAlready() error {
	return apierr.NotFound("Netboot is set up already. Sign in instead.")
}

// setupClaim is the name of a setting that is there only while the first account is made.
const setupClaim = "setup"

// makeFirst keeps the first account, and only one of several at once. Each writes the same
// setting first, so that the second waits for the first to be done and then finds its account.
func (s *Service) makeFirst(tx *gorm.DB, user *models.User) error {
	claim := models.Setting{Name: setupClaim}
	if err := tx.Create(&claim).Error; err != nil {
		if db.IsDuplicateKey(err) {
			return setUpAlready()
		}
		return err
	}
	anybody, err := hasUsers(tx)
	if err != nil {
		return err
	}
	if anybody {
		return setUpAlready()
	}
	user.ID = 0 // From a try that was undone.
	if err := tx.Create(user).Error; err != nil {
		return err
	}
	if err := tx.Delete(&claim).Error; err != nil {
		return err
	}
	s.log.Info("the first account is made", "user", user.Username)
	return nil
}

// FirstFromEnvironment makes the first account of a server that nobody is going to open a
// page of. A password from there has been written down somewhere, so it is good for one time.
func (s *Service) FirstFromEnvironment(ctx context.Context, username, password, email string) error {
	if username == "" {
		return nil
	}
	setup, err := s.Setup(ctx)
	if err != nil || !setup.Needed {
		return err
	}
	user, err := newUser(ctx, NewUser{Username: username, Password: password, Email: email, Role: models.RoleAdmin})
	if err == nil {
		err = db.InTx(ctx, s.db, func(tx *gorm.DB) error { return s.makeFirst(tx, user) })
	}
	if err != nil {
		return fmt.Errorf("make the first account, from BOOTSTRAP_ADMIN_USERNAME and BOOTSTRAP_ADMIN_PASSWORD: %w", err)
	}
	return nil
}
