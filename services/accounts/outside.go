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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// Outsider is somebody whom another source has seen to be who they say. What it tells of them
// is as long and as odd as anybody could make it there.
type Outsider struct {
	Source models.Source

	// Provider is what the source calls itself, where another can take its place some day: the
	// Subject of one means somebody else at the next.
	Provider string
	// Subject is what they are known by there for good.
	Subject string

	Username string
	// StandIn is that Username is only what there was in place of a name. It does for somebody
	// new, and is no reason to call anybody by another name than they have.
	StandIn  bool
	FullName string
	Email    string

	// Role is what their groups make of them here. Whoever has none may not come in.
	Role models.Role
}

// digest is what is kept of whom the source means.
func (o Outsider) digest() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q %q", o.Provider, o.Subject))
	return hex.EncodeToString(sum[:])
}

// LetIn signs in somebody whom another source has vouched for.
//
// They are known by their Subject there, and never by a name: a name goes to somebody else
// once its owner has left, and in some places everybody picks their own. So whoever comes with
// a name that somebody has here is kept out, and an admin has to say whose it is.
func (s *Service) LetIn(ctx context.Context, who Outsider, remember bool, from Client) (*Signed, error) {
	var signed *Signed
	var to *change
	err := s.orAgain(ctx, func(tx *gorm.DB) (err error) {
		if to, err = s.meet(tx, who, from); err != nil {
			return err
		}
		if err := to.write(tx); err != nil || to.refused != nil {
			return err
		}
		// A directory knows people by several names, and what was wrong before this may have been
		// tried by another one.
		if to.at.FailedSignIns > 0 {
			if err := to.at.set(tx, 0, nil); err != nil {
				return err
			}
		}
		signed, err = s.begin(ctx, tx, to.user, remember, from)
		return err
	})
	if err == nil {
		s.tell(ctx, to)
		err = to.refused
	}
	if err != nil {
		if apierr.CodeOf(err) != "" {
			s.log.InfoContext(ctx, "a sign-in was refused, of somebody who is who they say",
				"user", foldUsername(cleaned(who.Username)), "with", who.Source, "from", from.Address, "why", apierr.Message(err))
		}
		return nil, err
	}
	return signed, nil
}

// WouldBe is the account that somebody from outside would be signed in to, as it would be
// then, or why they would not be. Nothing comes of asking.
func (s *Service) WouldBe(ctx context.Context, who Outsider) (*models.User, error) {
	to, err := s.meet(s.db.WithContext(ctx), who, Client{})
	if err != nil {
		return nil, err
	}
	return to.user, to.refused
}

// orAgain changes accounts, and does it all over when a name or a subject is taken: somebody may
// have come twice at the same moment, and have that name themselves by now. Whoever does not is
// refused the second time as well.
func (s *Service) orAgain(ctx context.Context, do func(tx *gorm.DB) error) error {
	err := db.InTx(ctx, s.db, do)
	if db.IsDuplicateKey(err) || errors.Is(err, errTaken) {
		err = db.InTx(ctx, s.db, do)
	}
	return err
}

// change is an account as it is to be, and what of it is to be written.
type change struct {
	user    *models.User
	at      counter        // of wrong passwords, for where they come from
	columns map[string]any // nothing for one that is to be made

	refused error // for whoever has an account, and may not come in
	stays   bool  // an admin, though their groups say otherwise
}

func (c *change) write(tx *gorm.DB) error {
	switch {
	case c.user.ID == 0:
		return tx.Create(c.user).Error
	case len(c.columns) == 0:
		return nil
	}
	return tx.Model(&models.User{}).Where("id = ?", c.user.ID).Updates(c.columns).Error
}

func (s *Service) tell(ctx context.Context, c *change) {
	if c.stays {
		s.log.WarnContext(ctx, "an admin stays one against what their groups say, because there is no other", "user", c.user.Username, "with", c.user.Source)
	}
	switch {
	case c.columns == nil:
		s.log.InfoContext(ctx, "an account was made", "user", c.user.Username, "role", c.user.Role, "with", c.user.Source)
	case len(c.columns) > 0:
		s.log.InfoContext(ctx, "an account was changed, as its source has it", "user", c.user.Username, "role", c.user.Role,
			"with", c.user.Source, "changed", slices.Sorted(maps.Keys(c.columns)))
	}
}

// meet is what somebody from outside has to have here: the account that is theirs, brought up
// to date, or one that is made for them.
func (s *Service) meet(tx *gorm.DB, who Outsider, from Client) (*change, error) {
	user, err := known(tx, who)
	switch {
	case db.IsNotFound(err):
		return newcomer(tx, who)
	case err != nil:
		return nil, err
	case user.Disabled:
		return nil, stopped()
	}
	at, err := counterOf(tx, user, from)
	switch {
	case err != nil:
		return nil, err
	case at.Locked(s.now()):
		return nil, dontGoTogether() // As SignIn answers for anybody who is locked out.
	}
	c, err := renewed(tx, user, who)
	if err != nil {
		return nil, err
	}
	c.at = at
	return c, nil
}

// known is the account that belongs to somebody from outside.
func known(tx *gorm.DB, who Outsider) (*models.User, error) {
	if who.Subject == "" || who.Source == "" || who.Source == models.SourceLocal {
		return nil, fmt.Errorf("%q with %q is nobody from outside", who.Subject, who.Source)
	}
	var user models.User
	err := tx.Where("source = ? AND subject = ?", who.Source, who.digest()).Take(&user).Error
	return &user, err
}

// newcomer is an account for somebody who has none.
func newcomer(tx *gorm.DB, who Outsider) (*change, error) {
	if !who.Role.Valid() {
		return nil, inNoGroup()
	}
	// Whoever makes the first account looks after this server, and that is done on its own page.
	if anybody, err := hasUsers(tx); err != nil {
		return nil, err
	} else if !anybody {
		return nil, apierr.Forbidden("Netboot has to be set up first, with an account that is kept here.")
	}
	name := foldUsername(cleaned(who.Username))
	if name == "" {
		return nil, apierr.Forbidden("Whoever vouches for you has no name for you that you can have here. Ask whoever looks after Netboot.")
	}
	if err := isFree(tx, name); err != nil {
		return nil, err
	}
	subject := who.digest()
	return &change{user: &models.User{
		Username: name, FullName: cleaned(who.FullName), Email: emailOf(who),
		Role: who.Role, Source: who.Source, Subject: &subject,
	}}, nil
}

// renewed is an account with what its source has to say of whose it is. What the source leaves
// out stays as it was.
//
// Whoever is in none of the groups any more has no role from then on, and Who lets nobody
// without one do anything: not where they are signed in already, and not their tokens. All of
// that is as before when they are back in one.
func renewed(tx *gorm.DB, user *models.User, who Outsider) (*change, error) {
	c := &change{user: user, columns: map[string]any{}}
	if who.Role != user.Role {
		err := leaveAnAdmin(tx, user)
		c.stays = apierr.CodeOf(err) == apierr.CodeConflict
		if err != nil && !c.stays {
			return nil, err
		}
		if !c.stays {
			user.Role, c.columns["role"] = who.Role, who.Role
		}
	}
	if !user.Role.Valid() {
		c.refused = inNoGroup()
		return c, nil
	}

	take := func(column string, is *string, says string) {
		if says != "" && says != *is {
			*is, c.columns[column] = says, says
		}
	}
	if name := foldUsername(cleaned(who.Username)); name != "" && name != user.Username && !who.StandIn {
		if err := isFree(tx, name); err != nil {
			return nil, err
		}
		take("username", &user.Username, name)
	}
	take("full_name", &user.FullName, cleaned(who.FullName))
	take("email", &user.Email, emailOf(who))
	return c, nil
}

// isFree refuses a name that somebody has.
func isFree(tx *gorm.DB, name string) error {
	var ids []uint64
	err := tx.Model(&models.User{}).Where("username = ?", name).Limit(1).Pluck("id", &ids).Error
	if err == nil && len(ids) > 0 {
		return apierr.Forbidden("Somebody else is called %s here. Ask whoever looks after Netboot.", name).Because(errTaken)
	}
	return err
}

// errTaken is that there is an account by a name, and that it is somebody else's.
var errTaken = errors.New("the account by that name is of another source, or of another person there")

func inNoGroup() error {
	return apierr.Forbidden("Your account is not in a group that can use Netboot. Ask whoever looks after it.")
}

// cleaned is what a source says of somebody, the way a field here would have taken it: without
// what cannot be seen, and no longer than there is room for.
func cleaned(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r) && r != '\u200c' && r != '\u200d': // Some names are written with those.
			return -1
		}
		return r
	}, text)
	return strings.TrimSpace(cut(strings.TrimSpace(text), longestText))
}

// emailOf is somebody's address, if what the source says is one.
func emailOf(who Outsider) string {
	wrong := apierr.Fields{}
	email := checkEmail(wrong, who.Email)
	if wrong.Err() != nil {
		return ""
	}
	return email
}

// People is some of those who can sign in, for a sentence about them.
type People struct {
	Names []string // the first few
	Total int64
}

// BySource is who can sign in with a password that is kept where. Whoever is stopped, or is in
// none of the groups any more, cannot.
func (s *Service) BySource(ctx context.Context) (map[models.Source]People, error) {
	const few = 4
	from := map[models.Source]People{}
	for _, source := range []models.Source{models.SourceLocal, models.SourceDirectory, models.SourceOIDC, models.SourceSAML} {
		var people People
		theirs := func() *gorm.DB {
			return s.db.WithContext(ctx).Model(&models.User{}).
				Where("source = ? AND disabled = ? AND role <> ?", source, false, models.Role(0))
		}
		if err := theirs().Count(&people.Total).Error; err != nil {
			return nil, err
		}
		if people.Total > 0 {
			if err := theirs().Order("username").Limit(few).Pluck("username", &people.Names).Error; err != nil {
				return nil, err
			}
		}
		from[source] = people
	}
	return from, nil
}
