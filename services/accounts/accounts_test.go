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

package accounts_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/credential"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

const password = "correct horse battery"

// home is where everybody signs in from, unless a test is about where.
var home = accounts.Client{Address: "192.0.2.10", Browser: "Firefox"}

// here is a service with a clock that a test can move, and a directory that a test fills.
type here struct {
	*accounts.Service

	t         *testing.T
	db        *gorm.DB
	log       *logbook.Book
	directory *directory
	mu        sync.Mutex
	now       time.Time
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))
	there := &directory{people: map[string]accounts.Outsider{}}
	h := &here{Service: accounts.New(gdb, log, there), t: t, db: gdb, log: book, directory: there, now: db.Now()}
	h.SetClock(func() time.Time {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.now
	})
	return h
}

func (h *here) later(by time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = h.now.Add(by)
}

// add makes an account whose password is its own.
func (h *here) add(name string, role models.Role) *models.User {
	h.t.Helper()
	user := check.Must[*models.User](h.t)(h.AddUser(h.t.Context(), accounts.NewUser{Username: name, Role: role, Password: password}))
	check.OK(h.t, h.db.Model(user).Update("must_change_password", false).Error)
	return user
}

func (h *here) signIn(name, password string) (*accounts.Signed, error) {
	return h.SignIn(h.t.Context(), accounts.Credentials{Username: name, Password: password}, home)
}

// in signs somebody in, who can.
func (h *here) in(name string) *accounts.Signed {
	h.t.Helper()
	return check.Must[*accounts.Signed](h.t)(h.signIn(name, password))
}

// meanwhile has something done right after the next password was seen to be right, and before
// anything comes of that.
func (h *here) meanwhile(do func()) {
	h.t.Helper()
	var done atomic.Bool
	check.OK(h.t, h.db.Callback().Update().After("gorm:update").Replace("test:meanwhile", func(tx *gorm.DB) {
		// It is written down by itself, and all else about an account is together with something.
		_, together := tx.Statement.ConnPool.(gorm.TxCommitter)
		if !together && (tx.Statement.Table == "users" || tx.Statement.Table == "places") && !done.Swap(true) {
			do()
		}
	}))
}

// said is what has been written in the log that has this in it.
func (h *here) said(about string) (said []string) {
	lines, _ := h.log.Lines(logbook.Look{Search: about, Limit: 100})
	for _, line := range lines {
		said = append(said, line.Message+" "+line.Details)
	}
	return said
}

// out checks that a credential no longer lets anybody in.
func (h *here) out(given string) {
	h.t.Helper()
	_, err := h.Who(h.t.Context(), given)
	check.Code(h.t, err, apierr.CodeUnauthorized)
}

func TestSomebodySignsInAndIsKnownFromThenOn(t *testing.T) {
	h := start(t)
	alice := h.add("Alice", models.RoleOperator)
	check.Equal(t, "the name, in lower case", alice.Username, "alice")

	signed := h.in(" ALICE ")
	who := check.Must[*accounts.Caller](t)(h.Who(t.Context(), signed.Credential))
	check.Equal(t, "who", who.User.ID, alice.ID)
	check.Equal(t, "their role", who.Role, models.RoleOperator)
	check.True(t, "they are there in person", who.InPerson())
	check.Equal(t, "when they last signed in", who.User.LastSignInAt.Equal(h.now), true)

	sessions := check.Must[[]models.Session](t)(h.Sessions(t.Context(), who))
	check.Equal(t, "where they are signed in", len(sessions), 1)
	check.Equal(t, "with what", sessions[0].Browser, "Firefox")
	check.Lacks(t, fmt.Sprintf("%+v", sessions[0]), signed.Credential)
}

func TestNothingTellsWhoHasAnAccount(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	outside := h.add("ben", models.RoleViewer)
	check.OK(t, h.db.Model(outside).Updates(map[string]any{"password_hash": "", "source": models.SourceOIDC}).Error)
	broken := h.add("carla", models.RoleViewer)
	check.OK(t, h.db.Model(broken).Update("password_hash", "$argon2id$v=19$nonsense").Error)

	_, nobody := h.signIn("nobody", password)
	_, wrong := h.signIn("alice", "not her password")
	_, elsewhere := h.signIn("ben", "")
	_, unreadable := h.signIn("carla", password)
	_, impossible := h.signIn("alice\x00", password)
	for _, err := range []error{nobody, wrong, elsewhere, unreadable, impossible} {
		check.Code(t, err, apierr.CodeUnauthorized)
		check.Equal(t, "what is said", err.Error(), "That name and that password don’t go together.")
	}
}

func TestWhoIsRefusedIsWrittenDown(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	check.OK(t, h.db.Model(h.add("ben", models.RoleViewer)).Update("disabled", true).Error)
	for name, tried := range map[string]string{"alice": "not her password", "ben": password, "a password in the wrong field": "alice"} {
		_, err := h.signIn(name, tried)
		check.True(t, name+" is refused", err != nil)
	}
	said := map[string]bool{}
	for _, line := range h.said("refused") {
		said[line] = true
	}
	check.Equal(t, "what is written", said, map[string]bool{
		"a sign-in was refused user=alice from=192.0.2.10":                              true,
		"a sign-in was refused, to an account that is stopped user=ben from=192.0.2.10": true,
		"a sign-in was refused, by a name that nobody has from=192.0.2.10":              true,
	})
}

func TestWrongPasswordsLockAnAccountForAWhile(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	guess := func(from string, password string) error {
		_, err := h.SignIn(t.Context(), accounts.Credentials{Username: "alice", Password: password}, accounts.Client{Address: from})
		return err
	}
	for i := range 9 {
		check.Code(t, guess("192.0.2.10", fmt.Sprint("guess ", i)), apierr.CodeUnauthorized)
	}
	h.in("alice") // One that is right begins the count again.
	for i := range 10 {
		check.Code(t, guess("192.0.2.20", fmt.Sprint("guess ", i)), apierr.CodeUnauthorized)
	}

	// The right one is refused as well now, in the same words, so that nobody learns it is.
	check.Code(t, guess("192.0.2.30", password), apierr.CodeUnauthorized)
	h.later(14 * time.Minute)
	check.Code(t, guess("192.0.2.30", password), apierr.CodeUnauthorized)

	h.later(time.Minute)
	check.Code(t, guess("192.0.2.30", "one more mistake"), apierr.CodeUnauthorized)
	check.OK(t, guess("192.0.2.30", password))
}

func TestGuessesSentAtOnceAreAllCounted(t *testing.T) {
	h := start(t)
	alice := h.add("alice", models.RoleViewer)
	var group sync.WaitGroup
	for i := range 10 {
		group.Go(func() {
			_, err := h.SignIn(t.Context(), accounts.Credentials{Username: "alice", Password: "a wrong one"},
				accounts.Client{Address: fmt.Sprint("192.0.2.", i)})
			check.Code(t, err, apierr.CodeUnauthorized)
		})
	}
	group.Wait()
	now := check.Must[*models.User](t)(h.User(t.Context(), alice.ID))
	check.True(t, "she is locked out", now.Locked(h.now))
}

func TestOneAddressHasOnlySoManyTries(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	try := func(from, name string) error {
		_, err := h.SignIn(t.Context(), accounts.Credentials{Username: name, Password: password}, accounts.Client{Address: from})
		return err
	}
	for i := range 10 {
		check.Code(t, try("2001:db8::1", fmt.Sprint("name-", i)), apierr.CodeUnauthorized)
	}
	err := try("2001:db8::2", "alice") // The same network, whose addresses are all theirs.
	check.Code(t, err, apierr.CodeTooMany)
	check.Contains(t, err.Error(), "Too many tries")
	check.OK(t, try("2001:db8:0:1::1", "alice"))

	h.later(30 * time.Second)
	for range 3 { // Whoever got in has that try again.
		check.OK(t, try("2001:db8::2", "alice"))
	}
	check.Code(t, try("2001:db8::1", "nobody"), apierr.CodeUnauthorized)
	check.Code(t, try("2001:db8::1", "alice"), apierr.CodeTooMany)
	h.later(time.Hour)
	check.OK(t, try("2001:db8::1", "alice"))
}

// Somebody with an account of their own could otherwise try one password on all the others, and
// sign in to that whenever they have no try left.
func TestWhoGetsInHasOnlyTheirOwnTriesBack(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	const there = "192.0.2.77"
	others := func(most int) (n int) {
		t.Helper()
		for ; apierr.CodeOf(h.from(there, "somebody else", "a guess")) == apierr.CodeUnauthorized; n++ {
			check.True(t, "there is an end to it", n < most)
		}
		return n
	}
	for range 8 {
		check.Code(t, h.from(there, "alice", "her mistake"), apierr.CodeUnauthorized)
	}
	check.OK(t, h.from(there, "alice", password))
	check.Equal(t, "how many are left for others", others(10), 10)
	h.later(time.Hour)

	// What has come back by itself is not given back once more.
	for _, name := range []string{"alice", "alice", "ben", "ben", "ben"} {
		check.Code(t, h.from(there, name, "a guess"), apierr.CodeUnauthorized)
	}
	h.later(time.Minute)
	check.OK(t, h.from(there, "alice", password))
	check.Equal(t, "how many are left beside those on ben", others(10), 7)
}

func TestADatabaseThatIsAwayCostsNobodyATry(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	faults := testsupport.FaultsIn(t, h.db)
	for range 12 {
		faults.At(1)
		_, err := h.signIn("alice", password)
		check.Code(t, err, "")
	}
	h.in("alice")

	// Whoever does not wait for the answer has tried all the same.
	gone, leave := context.WithCancel(t.Context())
	leave()
	for range 10 {
		_, err := h.SignIn(gone, accounts.Credentials{Username: "alice", Password: "a guess at it"}, home)
		check.True(t, "they went", errors.Is(err, context.Canceled))
	}
	_, err := h.signIn("alice", password)
	check.Code(t, err, apierr.CodeTooMany)
}

func TestWhoMayNotSignInAnyMoreIsOutAtOnce(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	ben := h.add("ben", models.RoleOperator)
	alice, there := h.in("alice"), h.in("ben")
	token, _, err := h.MakeToken(t.Context(), &there.Caller, accounts.NewToken{Name: "script", Role: models.RoleViewer})
	check.OK(t, err)

	yes, no := true, false
	_, err = h.ChangeUser(t.Context(), &alice.Caller, ben.ID, accounts.UserChange{Disabled: &yes})
	check.OK(t, err)
	h.out(there.Credential)
	h.out(token)
	_, err = h.signIn("ben", password)
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "can’t sign in here any more")
	_, err = h.signIn("ben", "not his password")
	check.Code(t, err, apierr.CodeUnauthorized)

	_, err = h.ChangeUser(t.Context(), &alice.Caller, ben.ID, accounts.UserChange{Disabled: &no})
	check.OK(t, err)
	h.in("ben")
	h.out(token) // Whatever used it was told that it is not valid, and that stands.
}

// A session can begin in the moment in which somebody is stopped, after all of theirs were
// ended. It is of no use to them either.
func TestASessionOfWhoMayNotSignInIsNone(t *testing.T) {
	h := start(t)
	alice := h.add("alice", models.RoleViewer)
	signed := h.in("alice")
	token, _, err := h.MakeToken(t.Context(), &signed.Caller, accounts.NewToken{Name: "script", Role: models.RoleViewer})
	check.OK(t, err)
	check.OK(t, h.db.Model(alice).Update("disabled", true).Error)
	h.out(signed.Credential)
	h.out(token)
}

// A request that was let in can take a while to get this far, and what comes of it is there for
// longer than a session.
func TestWhoWasShutOutMakesNothingThatLasts(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	alice, stop := h.in("alice"), accounts.UserChange{Disabled: new(true)}
	for name, shutOut := range map[string]func(there *accounts.Signed) error{
		"signed-out": func(there *accounts.Signed) error {
			return h.EndSession(t.Context(), &there.Caller, there.Session.ID)
		},
		"stopped": func(there *accounts.Signed) error {
			_, err := h.ChangeUser(t.Context(), &alice.Caller, there.User.ID, stop)
			return err
		},
		"given-a-password": func(there *accounts.Signed) error {
			return h.ResetPassword(t.Context(), &alice.Caller, there.User.ID, "copper kettle morning")
		},
		"deleted": func(there *accounts.Signed) error { return h.DeleteUser(t.Context(), &alice.Caller, there.User.ID) },
	} {
		h.add(name, models.RoleOperator)
		there := h.in(name)
		check.OK(t, shutOut(there))
		_, _, err := h.MakeToken(t.Context(), &there.Caller, accounts.NewToken{Name: "script", Role: models.RoleViewer})
		check.Code(t, err, apierr.CodeUnauthorized)
		check.Contains(t, err.Error(), "not signed in any more")
		check.True(t, name+": they have no say in their password", h.ChangePassword(t.Context(), &there.Caller, password, "maple harbor lantern", home) != nil)
		_, err = h.signIn(name, "maple harbor lantern")
		check.Code(t, err, apierr.CodeUnauthorized)
	}

	// Of two at the same moment one is first, and no token is left of either.
	for i := range 8 {
		name := fmt.Sprint("ben-", i)
		h.add(name, models.RoleOperator)
		there := h.in(name)
		var group sync.WaitGroup
		group.Go(func() {
			_, _, _ = h.MakeToken(t.Context(), &there.Caller, accounts.NewToken{Name: "script", Role: models.RoleViewer})
		})
		group.Go(func() {
			_, err := h.ChangeUser(t.Context(), &alice.Caller, there.User.ID, stop)
			check.OK(t, err)
		})
		group.Wait()
	}
	var left int64
	check.OK(t, h.db.Model(&models.APIToken{}).Where("revoked_at IS NULL").Count(&left).Error)
	check.Equal(t, "how many tokens there are that work once somebody may come back", left, int64(0))
}

func TestASessionEndsByItself(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	remembered := check.Must[*accounts.Signed](t)(h.SignIn(t.Context(),
		accounts.Credentials{Username: "alice", Password: password, Remember: true}, home))
	unused, used := h.in("alice"), h.in("alice")

	h.later(7 * time.Hour)
	check.Must[*accounts.Caller](t)(h.Who(t.Context(), used.Credential))
	h.later(time.Hour)
	h.out(unused.Credential) // Not used for 8 hours.
	check.Must[*accounts.Caller](t)(h.Who(t.Context(), used.Credential))
	h.later(4 * time.Hour)
	h.out(used.Credential) // 12 hours old, used or not.

	h.later(29 * 24 * time.Hour)
	who := check.Must[*accounts.Caller](t)(h.Who(t.Context(), remembered.Credential))
	check.Equal(t, "where she is still signed in", len(check.Must[[]models.Session](t)(h.Sessions(t.Context(), who))), 1)
	h.later(24 * time.Hour)
	h.out(remembered.Credential)
}

func TestSomebodyEndsTheirOwnSessionsAndNobodyElses(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.add("ben", models.RoleViewer)
	one, two, three, bens := h.in("alice"), h.in("alice"), h.in("alice"), h.in("ben")

	check.Code(t, h.EndSession(t.Context(), &one.Caller, bens.Session.ID), apierr.CodeNotFound)
	check.OK(t, h.EndSession(t.Context(), &one.Caller, two.Session.ID))
	check.Code(t, h.EndSession(t.Context(), &one.Caller, two.Session.ID), apierr.CodeNotFound)
	h.out(two.Credential)

	check.OK(t, h.EndOtherSessions(t.Context(), &one.Caller))
	h.out(three.Credential)
	for _, signed := range []*accounts.Signed{one, bens} {
		check.Must[*accounts.Caller](t)(h.Who(t.Context(), signed.Credential))
	}
}

func TestATokenMayDoNoMoreThanItsOwner(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	ben := h.add("ben", models.RoleOperator)
	there := h.in("ben")

	_, _, err := h.MakeToken(t.Context(), &there.Caller, accounts.NewToken{Name: "script", Role: models.RoleAdmin})
	check.Field(t, err, "role", "you are an operator")
	h.add("carla", models.RoleViewer)
	_, _, err = h.MakeToken(t.Context(), &h.in("carla").Caller, accounts.NewToken{Name: "script", Role: models.RoleOperator})
	check.Field(t, err, "role", "you are a viewer")
	secret, token, err := h.MakeToken(t.Context(), &there.Caller, accounts.NewToken{Name: " script ", Role: models.RoleOperator})
	check.OK(t, err)
	check.Equal(t, "its name", token.Name, "script")
	check.True(t, "it can be told by how it begins", strings.HasPrefix(secret, token.Prefix))

	who := check.Must[*accounts.Caller](t)(h.Who(t.Context(), secret))
	check.True(t, "it is not somebody in person", !who.InPerson())
	check.Equal(t, "what it may do", who.Role, models.RoleOperator)

	viewer := models.RoleViewer
	_, err = h.ChangeUser(t.Context(), &h.in("alice").Caller, ben.ID, accounts.UserChange{Role: &viewer})
	check.OK(t, err)
	who = check.Must[*accounts.Caller](t)(h.Who(t.Context(), secret))
	check.Equal(t, "what it may do now", who.Role, models.RoleViewer)
}

func TestATokenWorksUntilItIsRevokedOrRunsOut(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	h.add("ben", models.RoleViewer)
	alice, ben := h.in("alice"), h.in("ben")
	soon, past := h.now.Add(time.Hour), h.now
	viewer := models.RoleViewer

	_, _, err := h.MakeToken(t.Context(), &alice.Caller, accounts.NewToken{Name: " ", Role: 5, ExpiresAt: &past})
	check.Field(t, err, "name", "what will use it")
	check.Field(t, err, "role", "viewer, operator or admin")
	check.Field(t, err, "expires_at", "in the future")

	short, _, err := h.MakeToken(t.Context(), &alice.Caller, accounts.NewToken{Name: "for an hour", Role: viewer, ExpiresAt: &soon})
	check.OK(t, err)
	long, token, err := h.MakeToken(t.Context(), &alice.Caller, accounts.NewToken{Name: "until revoked", Role: viewer})
	check.OK(t, err)
	check.Must[*accounts.Caller](t)(h.Who(t.Context(), short))
	h.later(time.Hour)
	h.out(short)

	check.Code(t, h.RevokeToken(t.Context(), &ben.Caller, token.ID), apierr.CodeNotFound)
	check.Must[*accounts.Caller](t)(h.Who(t.Context(), long))
	check.OK(t, h.RevokeToken(t.Context(), &alice.Caller, token.ID))
	h.out(long)
	check.Code(t, h.RevokeToken(t.Context(), &alice.Caller, token.ID), apierr.CodeNotFound)

	tokens := check.Must[[]models.APIToken](t)(h.Tokens(t.Context(), &alice.Caller))
	check.Equal(t, "both are still on her list, the newest first", []string{tokens[0].Name, tokens[1].Name}, []string{"until revoked", "for an hour"})
	check.True(t, "with when it was last used", tokens[0].LastUsedAt.Equal(h.now))
	check.True(t, "and when it was revoked", tokens[0].RevokedAt.Equal(h.now))
}

func TestWhatIsOverIsForgotten(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	alice := h.in("alice")
	_, token, err := h.MakeToken(t.Context(), &alice.Caller, accounts.NewToken{Name: "old", Role: models.RoleViewer})
	check.OK(t, err)
	_, _, err = h.MakeToken(t.Context(), &alice.Caller, accounts.NewToken{Name: "in use", Role: models.RoleViewer})
	check.OK(t, err)
	check.OK(t, h.RevokeToken(t.Context(), &alice.Caller, token.ID))

	left := func() (n [3]int64) {
		t.Helper()
		for i, of := range []any{&models.Session{}, &models.APIToken{}, &models.Place{}} {
			check.OK(t, h.db.Model(of).Count(&n[i]).Error)
		}
		return n
	}
	check.OK(t, h.from("192.0.2.77", "alice", password))
	check.OK(t, h.Prune(t.Context()))
	check.Equal(t, "nothing is over yet", left(), [3]int64{2, 2, 2})
	h.later(89 * 24 * time.Hour)
	check.OK(t, h.from("192.0.2.77", "alice", password))
	h.later(2 * 24 * time.Hour)
	check.OK(t, h.Prune(t.Context()))
	check.Equal(t, "what is left", left(), [3]int64{0, 1, 1})

	gone, cancel := context.WithCancel(t.Context())
	cancel()
	check.Fails(t, h.Prune(gone), "forget old sessions")
}

func TestAnAccountIsMadeOfWhatItShouldBe(t *testing.T) {
	h := start(t)
	_, err := h.AddUser(t.Context(), accounts.NewUser{Username: " ", FullName: "A\nB", Email: "no address", Password: "netboot12"})
	check.Field(t, err, "username", "name to sign in with")
	check.Field(t, err, "full_name", "cannot be seen")
	check.Field(t, err, "email", "not an email address")
	check.Field(t, err, "role", "viewer, operator or admin")
	check.Field(t, err, "password", "It has 9 characters, and needs at least 12.")

	long := strings.Repeat("x", 1025)
	_, err = h.AddUser(t.Context(), accounts.NewUser{Username: long, Role: models.RoleViewer, Password: long})
	check.Field(t, err, "username", "255 characters at most")
	check.Field(t, err, "password", "may have 1024")

	_, err = h.AddUser(t.Context(), accounts.NewUser{Username: "frank", Role: models.RoleViewer})
	check.Field(t, err, "password", "needed")

	frank := check.Must[*models.User](t)(h.AddUser(t.Context(), accounts.NewUser{
		Username: "Frank", FullName: " Frank Moss ", Email: "frank@example.net", Role: models.RoleViewer, Password: password,
	}))
	check.Equal(t, "his name", frank.FullName, "Frank Moss")
	check.True(t, "he has to choose his own password", frank.MustChangePassword)
	_, err = h.AddUser(t.Context(), accounts.NewUser{Username: "FRANK", Role: models.RoleViewer, Password: password})
	check.Field(t, err, "username", "Somebody else has this name")

	// Alike to look at is not the same, on any engine.
	check.Must[*models.User](t)(h.AddUser(t.Context(), accounts.NewUser{Username: "fránk", Role: models.RoleViewer, Password: "another one entirely"}))
	h.in("frank")
}

func TestEverybodyIsListedByName(t *testing.T) {
	h := start(t)
	for _, name := range []string{"carla", "alice", "ben"} {
		h.add(name, models.RoleViewer)
	}
	some, total, err := h.Users(t.Context(), 2, 1)
	check.OK(t, err)
	check.Equal(t, "how many there are", total, int64(3))
	check.Equal(t, "the part", []string{some[0].Username, some[1].Username}, []string{"ben", "carla"})
}

func TestSomebodyIsChanged(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	ben := h.add("ben", models.RoleViewer)
	alice := h.in("alice")

	name, mail, bad, operator := "Ben Okafor", "ben@example.net", "no address", models.RoleOperator
	changed := check.Must[*models.User](t)(h.ChangeUser(t.Context(), &alice.Caller, ben.ID,
		accounts.UserChange{FullName: &name, Email: &mail, Role: &operator}))
	check.Equal(t, "who he is now", []any{changed.FullName, changed.Email, changed.Role}, []any{name, mail, operator})

	same := check.Must[*models.User](t)(h.ChangeUser(t.Context(), &alice.Caller, ben.ID, accounts.UserChange{}))
	check.Equal(t, "what was not said stays", same.FullName, name)

	nothing := models.Role(0)
	_, err := h.ChangeUser(t.Context(), &alice.Caller, ben.ID, accounts.UserChange{Email: &bad, Role: &nothing})
	check.Field(t, err, "email", "not an email address")
	check.Field(t, err, "role", "viewer, operator or admin")
	_, err = h.ChangeUser(t.Context(), &alice.Caller, 404, accounts.UserChange{FullName: &name})
	check.Code(t, err, apierr.CodeNotFound)
}

func TestThereIsAlwaysAnAdmin(t *testing.T) {
	h := start(t)
	alice := h.add("alice", models.RoleAdmin)
	ben := h.add("ben", models.RoleAdmin)
	as, bs := h.in("alice"), h.in("ben")
	yes, viewer := true, models.RoleViewer

	_, err := h.ChangeUser(t.Context(), &as.Caller, alice.ID, accounts.UserChange{Disabled: &yes})
	check.Fails(t, err, "can’t stop yourself")
	check.Fails(t, h.DeleteUser(t.Context(), &as.Caller, alice.ID), "can’t delete yourself")

	// Each of the two makes the other a viewer, at the same moment.
	var group sync.WaitGroup
	errs := make([]error, 2)
	group.Go(func() {
		_, errs[0] = h.ChangeUser(t.Context(), &as.Caller, ben.ID, accounts.UserChange{Role: &viewer})
	})
	group.Go(func() {
		_, errs[1] = h.ChangeUser(t.Context(), &bs.Caller, alice.ID, accounts.UserChange{Role: &viewer})
	})
	group.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("one of them should have worked, and only one: %v, %v", errs[0], errs[1])
	}

	left, by := alice, bs
	if errs[1] == nil {
		left, by = ben, as
	}
	check.Fails(t, h.DeleteUser(t.Context(), &by.Caller, left.ID), left.Username+" is the only admin")
	_, err = h.ChangeUser(t.Context(), &by.Caller, left.ID, accounts.UserChange{Disabled: &yes})
	check.Code(t, err, apierr.CodeConflict)
}

func TestWhoIsDeletedTakesTheirCredentialsAlong(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	ben := h.add("ben", models.RoleAdmin)
	alice, there := h.in("alice"), h.in("ben")
	token, _, err := h.MakeToken(t.Context(), &there.Caller, accounts.NewToken{Name: "script", Role: models.RoleViewer})
	check.OK(t, err)

	check.OK(t, h.DeleteUser(t.Context(), &alice.Caller, ben.ID))
	h.out(there.Credential)
	h.out(token)
	check.Code(t, h.DeleteUser(t.Context(), &alice.Caller, ben.ID), apierr.CodeNotFound)
}

func TestAPasswordIsChangedByWhoKnowsIt(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	one, two := h.in("alice"), h.in("alice")
	token, _, err := h.MakeToken(t.Context(), &one.Caller, accounts.NewToken{Name: "script", Role: models.RoleViewer})
	check.OK(t, err)

	err = h.ChangePassword(t.Context(), &one.Caller, "not her password", "short", home)
	check.Field(t, err, "current", "not your password")
	check.Field(t, err, "password", "It has 5 characters")
	check.Field(t, h.ChangePassword(t.Context(), &one.Caller, password, password, home), "password", "the password you have now")

	const next = "maple harbor lantern"
	check.OK(t, h.ChangePassword(t.Context(), &one.Caller, password, next, home))
	check.Must[*accounts.Caller](t)(h.Who(t.Context(), one.Credential))
	h.out(two.Credential)
	h.out(token)
	_, err = h.signIn("alice", password)
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Must[*accounts.Signed](t)(h.signIn("alice", next))
}

// Whoever changes their password because somebody else has it signs everybody else out. That is
// to hold for who was about to come in with the old one.
func TestAPasswordIsOfNoUseOnceItWasChanged(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.add("ben", models.RoleViewer)
	alice, ben := h.in("alice"), h.in("ben")

	const next = "maple harbor lantern"
	h.meanwhile(func() { check.OK(t, h.ChangePassword(t.Context(), &ben.Caller, password, next, home)) })
	_, err := h.signIn("ben", password)
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Equal(t, "what is said", err.Error(), "That name and that password don’t go together.")
	check.Equal(t, "where he is signed in", len(check.Must[[]models.Session](t)(h.Sessions(t.Context(), &ben.Caller))), 1)

	// He may have two pages open, and send both.
	const other = "copper kettle morning"
	h.meanwhile(func() { check.OK(t, h.ChangePassword(t.Context(), &ben.Caller, next, other, home)) })
	check.Field(t, h.ChangePassword(t.Context(), &ben.Caller, next, password, home), "current", "not your password")
	check.Must[*accounts.Signed](t)(h.signIn("ben", other))

	h.meanwhile(func() {
		_, err := h.ChangeUser(t.Context(), &alice.Caller, ben.User.ID, accounts.UserChange{Disabled: new(true)})
		check.OK(t, err)
	})
	_, err = h.signIn("ben", other)
	check.Code(t, err, apierr.CodeForbidden)
	carla := h.add("carla", models.RoleViewer)
	h.meanwhile(func() { check.OK(t, h.DeleteUser(t.Context(), &alice.Caller, carla.ID)) })
	_, err = h.signIn("carla", password)
	check.Code(t, err, apierr.CodeUnauthorized)
	h.meanwhile(func() { t.Error("nobody is there whose password this could be") })
	_, err = h.signIn("carla", password)
	check.Code(t, err, apierr.CodeUnauthorized)
}

func TestAnOpenBrowserIsNoPlaceToGuessIn(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleViewer)
	open := h.in("alice")
	guess := func(password string) error {
		who := check.Must[*accounts.Caller](t)(h.Who(t.Context(), open.Credential))
		return h.ChangePassword(t.Context(), who, password, "maple harbor lantern", home)
	}
	for range 10 {
		check.Field(t, guess("a guess at it"), "current", "not your password")
	}
	err := guess(password)
	check.Code(t, err, apierr.CodeTooMany)
	check.Contains(t, err.Error(), "Try again in 15 minutes")
	h.later(14*time.Minute + time.Second)
	check.Fails(t, guess(password), "in 1 minute.")
	h.later(time.Minute)
	check.OK(t, guess(password))
}

func TestALostPasswordIsReset(t *testing.T) {
	h := start(t)
	alice, ben := h.add("alice", models.RoleAdmin), h.add("ben", models.RoleViewer)
	by, there := h.in("alice"), h.in("ben")
	for range 10 {
		_, _ = h.SignIn(t.Context(), accounts.Credentials{Username: "ben", Password: "forgot it"}, accounts.Client{Address: "192.0.2.77"})
	}

	const given = "maple harbor lantern"
	check.Field(t, h.ResetPassword(t.Context(), &by.Caller, ben.ID, "short"), "password", "It has 5 characters")
	check.Fails(t, h.ResetPassword(t.Context(), &by.Caller, alice.ID, given), "on your profile")
	check.Code(t, h.ResetPassword(t.Context(), &by.Caller, 404, given), apierr.CodeNotFound)
	check.OK(t, h.ResetPassword(t.Context(), &by.Caller, ben.ID, given))
	h.out(there.Credential)

	signed := check.Must[*accounts.Signed](t)(h.signIn("ben", given)) // It is not locked any more.
	check.True(t, "he has to choose his own", signed.User.MustChangePassword)
	check.OK(t, h.ChangePassword(t.Context(), &signed.Caller, given, password, home))
	who := check.Must[*accounts.Caller](t)(h.Who(t.Context(), signed.Credential))
	check.True(t, "it is his own now", !who.User.MustChangePassword)
}

func TestAPasswordKeptElsewhereIsNotChangedHere(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	ben := h.add("ben", models.RoleViewer)
	alice, there := h.in("alice"), h.in("ben")
	there.User.Source = models.SourceOIDC
	check.OK(t, h.db.Model(ben).Update("source", models.SourceOIDC).Error)

	check.Fails(t, h.ChangePassword(t.Context(), &there.Caller, password, "maple harbor lantern", home), "Your organisation")
	check.Fails(t, h.ResetPassword(t.Context(), &alice.Caller, ben.ID, "maple harbor lantern"), "not kept here")
}

func TestTheFirstAccountIsMadeOnce(t *testing.T) {
	h := start(t)
	setup := check.Must[accounts.Setup](t)(h.Setup(t.Context()))
	check.Equal(t, "at first", setup, accounts.Setup{Needed: true, Open: true})
	_, err := h.MakeFirst(t.Context(), "", "short", home)
	check.Field(t, err, "username", "needed")

	// Several open the page at the same time, and one of them is first.
	var group sync.WaitGroup
	var made sync.Map
	for i := range 4 {
		group.Go(func() {
			signed, err := h.MakeFirst(t.Context(), fmt.Sprint("first-", i), password, home)
			if err == nil {
				made.Store(i, signed)
			} else {
				check.Code(t, err, apierr.CodeNotFound)
			}
		})
	}
	group.Wait()
	first := 0
	for _, signed := range made.Range {
		first++
		who := check.Must[*accounts.Caller](t)(h.Who(t.Context(), signed.(*accounts.Signed).Credential))
		check.Equal(t, "what they may do", who.Role, models.RoleAdmin)
		check.True(t, "the password is theirs already", !who.User.MustChangePassword)
	}
	check.Equal(t, "how many were first", first, 1)
	setup = check.Must[accounts.Setup](t)(h.Setup(t.Context()))
	check.Equal(t, "from then on", setup, accounts.Setup{})
}

// A hash takes much memory and a place that somebody else waits for, and anybody can ask to be
// the first.
func TestNothingIsWorkedOutForWhoComesTooLateToBeTheFirst(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	defer accounts.Busy()()
	soon, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := h.MakeFirst(soon, "mallory", password, home)
	check.Code(t, err, apierr.CodeNotFound)
	check.Contains(t, err.Error(), "set up already")
}

func TestSetupClosesByItself(t *testing.T) {
	h := start(t)
	h.later(31 * time.Minute)
	setup := check.Must[accounts.Setup](t)(h.Setup(t.Context()))
	check.Equal(t, "after half an hour", setup, accounts.Setup{Needed: true})
	_, err := h.MakeFirst(t.Context(), "alice", password, home)
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "Start the server again")

	// The environment can still say who is first: that takes starting it.
	check.OK(t, h.FirstFromEnvironment(t.Context(), "alice", password, "alice@example.net"))
	check.True(t, "alice chooses another password", h.in("alice").User.MustChangePassword)
}

func TestTheEnvironmentMakesOnlyTheFirst(t *testing.T) {
	h := start(t)
	check.OK(t, h.FirstFromEnvironment(t.Context(), "", "", ""))
	err := h.FirstFromEnvironment(t.Context(), "alice", "short", "")
	check.Fails(t, err, "BOOTSTRAP_ADMIN_PASSWORD", "It has 5 characters")
	h.add("ben", models.RoleAdmin)
	check.OK(t, h.FirstFromEnvironment(t.Context(), "alice", password, ""))
	_, total, err := h.Users(t.Context(), 1, 0)
	check.OK(t, err)
	check.Equal(t, "how many there are", total, int64(1))
}

func TestADatabaseThatFailsIsSaidToHaveFailed(t *testing.T) {
	h := start(t)
	faults := testsupport.FaultsIn(t, h.db)
	faults.Each(t, func() error { return h.FirstFromEnvironment(t.Context(), "alice", password, "") })
	faults.Each(t, func() error { return h.Prune(t.Context()) })
	alice := h.in("alice")

	// Counting a guess that was wrong is as much a part of it as anything.
	faults.Each(t, func() error {
		_, err := h.SignIn(t.Context(), accounts.Credentials{Username: "alice", Password: "a guess at it"}, accounts.Client{})
		return onlyInternal(err)
	})
	faults.Each(t, func() error {
		return onlyInternal(h.ChangePassword(t.Context(), &alice.Caller, "a guess at it", password, home))
	})

	// When a credential was last used is not worth refusing whoever used it for.
	token, _, err := h.MakeToken(t.Context(), &alice.Caller, accounts.NewToken{Name: "script", Role: models.RoleViewer})
	check.OK(t, err)
	h.later(time.Minute)
	for _, given := range []string{alice.Credential, token} {
		faults.At(3)
		check.Must[*accounts.Caller](t)(h.Who(t.Context(), given))
		check.True(t, "the third statement did fail", faults.Off())
	}
}

// onlyInternal lets a refusal pass that is as it should be.
func onlyInternal(err error) error {
	if apierr.CodeOf(err) != "" {
		return nil
	}
	return err
}

func TestWhatIsNoCredentialIsNotLookedUp(t *testing.T) {
	h := start(t)
	for _, given := range []string{"", "nbs_", "nba_short", "Basic x", strings.Repeat("n", 47)} {
		h.out(given)
	}
	unknown, _ := credential.New(credential.Session)
	h.out(unknown)
	unknown, _ = credential.New(credential.Token)
	h.out(unknown)
}
