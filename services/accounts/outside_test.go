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
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

const issuer = "https://id.example.net"

// ben is somebody whom an OpenID Connect provider has signed in.
func ben(change ...func(*accounts.Outsider)) accounts.Outsider {
	who := accounts.Outsider{
		Source: models.SourceOIDC, Provider: issuer, Subject: "248289761001",
		Username: "ben", FullName: "Ben Okafor", Email: "ben@example.net", Role: models.RoleOperator,
	}
	for _, c := range change {
		c(&who)
	}
	return who
}

func (h *here) letIn(who accounts.Outsider) (*accounts.Signed, error) {
	return h.LetIn(h.t.Context(), who, false, home)
}

// comes signs somebody in from outside, who can.
func (h *here) comes(who accounts.Outsider) *accounts.Signed {
	h.t.Helper()
	return check.Must[*accounts.Signed](h.t)(h.letIn(who))
}

// everybody is who has an account, with what stands in it.
func (h *here) everybody() map[string]string {
	h.t.Helper()
	users, _, err := h.Users(h.t.Context(), 100, 0)
	check.OK(h.t, err)
	all := map[string]string{}
	for _, u := range users {
		all[u.Username] = fmt.Sprintf("%s, %s, %s, %s", u.Source, u.Role, u.FullName, u.Email)
	}
	return all
}

func TestSomebodyFromOutsideGetsAnAccountWhenTheyFirstComeAndKeepsIt(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	first := h.comes(ben(func(o *accounts.Outsider) { o.Username = " Ben " }))
	who := check.Must[*accounts.Caller](t)(h.Who(t.Context(), first.Credential))
	check.Equal(t, "who", []any{who.User.Username, who.Role, who.User.Source, who.InPerson()}, []any{"ben", models.RoleOperator, models.SourceOIDC, true})
	check.Equal(t, "what is kept of a password", who.User.PasswordHash, "")
	check.True(t, "nobody has to choose one", !who.User.MustChangePassword)
	check.True(t, "when they last came is known", who.User.LastSignInAt.Equal(h.now))

	// The provider has the last word on what they are called and may do, up and down.
	now := h.comes(ben(func(o *accounts.Outsider) {
		o.Username, o.FullName, o.Email, o.Role = "benjamin", "Benjamin Okafor", "benjamin@example.net", models.RoleViewer
	}))
	check.Equal(t, "it is the same account", now.User.ID, first.User.ID)
	check.Equal(t, "who has one", h.everybody(), map[string]string{
		"alice": "local, admin, , ", "benjamin": "oidc, viewer, Benjamin Okafor, benjamin@example.net",
	})
	who = check.Must[*accounts.Caller](t)(h.Who(t.Context(), first.Credential))
	check.Equal(t, "what they may do where they were signed in already", who.Role, models.RoleViewer)

	stays := check.Must[*accounts.Signed](t)(h.LetIn(t.Context(), ben(), true, home))
	check.True(t, "whoever wants to stays signed in", stays.Session.Remembered)
}

func TestNobodyFromOutsideTakesAnAccountByItsName(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.add("kim", models.RoleViewer)
	h.comes(ben())
	before := h.everybody()

	mallory := func(change func(*accounts.Outsider)) accounts.Outsider {
		return ben(func(o *accounts.Outsider) { o.Subject, o.Role = "666", models.RoleAdmin; change(o) })
	}
	attacks := map[string]accounts.Outsider{
		"another there with the name":         mallory(func(*accounts.Outsider) {}),
		"another provider’s, known the same":  ben(func(o *accounts.Outsider) { o.Provider = "https://id.example.com" }),
		"another source’s, known the same":    ben(func(o *accounts.Outsider) { o.Source = models.SourceSAML }),
		"a subject that ends in a space":      ben(func(o *accounts.Outsider) { o.Subject += " " }),
		"a provider that ends in the subject": ben(func(o *accounts.Outsider) { o.Provider, o.Subject = issuer+"2", "48289761001" }),
		"the name of an account of here":      mallory(func(o *accounts.Outsider) { o.Username = "alice" }),
		"written differently":                 mallory(func(o *accounts.Outsider) { o.Username = "\t ALICE \n" }),
		"with what cannot be seen in it":      mallory(func(o *accounts.Outsider) { o.Username = "al\x00i\u202ece\u200b" }),
		"with a letter that becomes another":  mallory(func(o *accounts.Outsider) { o.Username = "\u212aim" }), // The sign for kelvin.
		"by somebody who has an account":      ben(func(o *accounts.Outsider) { o.Username = "alice" }),
	}
	for name, who := range attacks {
		_, err := h.letIn(who)
		check.Code(t, err, apierr.CodeForbidden)
		check.Contains(t, err.Error(), "Somebody else is called ")
		check.Equal(t, "who has an account after "+name, h.everybody(), before)
	}
	h.in("alice")
	h.comes(ben())
}

func TestASubjectIsOnePersonHoweverLongItIs(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	long := "cn=somebody," + strings.Repeat("ou=a long way down,", 60)
	one := func(name, end string) accounts.Outsider {
		return ben(func(o *accounts.Outsider) { o.Username, o.Subject = name, long+end })
	}
	first, second := h.comes(one("ben", "dc=net")), h.comes(one("carla", "dc=com"))
	check.True(t, "they are two", first.User.ID != second.User.ID)
	check.Equal(t, "the first is still the first", h.comes(one("ben", "dc=net")).User.ID, first.User.ID)

	for _, who := range []accounts.Outsider{
		ben(func(o *accounts.Outsider) { o.Subject = "" }),
		ben(func(o *accounts.Outsider) { o.Source = models.SourceLocal }),
		ben(func(o *accounts.Outsider) { o.Source = "" }),
	} {
		_, err := h.letIn(who)
		check.Fails(t, err, "is nobody from outside")
	}
}

func TestWhatASourceSaysIsMadeToFit(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	odd := h.comes(ben(func(o *accounts.Outsider) {
		o.Username = strings.Repeat("É", 400)
		o.FullName = "\u202eBen\x00 \n\tOka\xfffor " + strings.Repeat("x", 100_000)
		o.Email = strings.Repeat("b", 300) + "@example.net"
	})).User
	check.Equal(t, "their name is cut, and in lower case", odd.Username, strings.Repeat("é", 255))
	check.True(t, "so is the other, and what cannot be seen is gone: "+odd.FullName[:20], strings.HasPrefix(odd.FullName, "Ben   Oka\ufffdfor xxx"))
	check.Equal(t, "how long it is", len([]rune(odd.FullName)), 255)
	check.Equal(t, "half an address is none", odd.Email, "")

	// What is not sent, or is no such thing, takes nothing away.
	h.comes(ben())
	for _, less := range []func(*accounts.Outsider){
		func(o *accounts.Outsider) { o.FullName, o.Email = "", "" },
		func(o *accounts.Outsider) { o.FullName, o.Email = " \x07 ", "nobody at all" },
		func(o *accounts.Outsider) { o.Username, o.StandIn = "248289761001", true },
	} {
		h.comes(ben(less))
		check.Equal(t, "who they are", h.everybody()["ben"], "oidc, operator, Ben Okafor, ben@example.net")
	}

	named := h.comes(ben(func(o *accounts.Outsider) { o.Subject, o.Username, o.StandIn = "7", "carla@example.net", true })).User
	check.Equal(t, "somebody new is called what there is", named.Username, "carla@example.net")
	_, err := h.letIn(ben(func(o *accounts.Outsider) { o.Subject, o.Username = "8", " \x00\u200b " }))
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "no name")
}

func TestWhoIsStoppedHereStaysOutWhateverTheProviderSays(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	signed := h.comes(ben())
	yes, no := true, false
	alice := h.in("alice")
	_, err := h.ChangeUser(t.Context(), &alice.Caller, signed.User.ID, accounts.UserChange{Disabled: &yes})
	check.OK(t, err)
	h.out(signed.Credential)

	before := h.everybody()
	_, err = h.letIn(ben(func(o *accounts.Outsider) { o.Role, o.FullName = models.RoleAdmin, "Ben the Great" }))
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "can’t sign in here any more")
	check.Equal(t, "nothing about them has changed", h.everybody(), before)

	_, err = h.ChangeUser(t.Context(), &alice.Caller, signed.User.ID, accounts.UserChange{Disabled: &no})
	check.OK(t, err)
	h.comes(ben())
}

func TestWhoIsStoppedWhileTheyComeIsNotLetIn(t *testing.T) {
	h := start(t)
	if h.db.Name() == db.SQLite {
		t.Skip("there, nobody else writes meanwhile")
	}
	h.add("alice", models.RoleAdmin)
	h.comes(ben())
	var stopped atomic.Bool
	check.OK(t, h.db.Callback().Query().After("gorm:query").Register("test:stopped", func(tx *gorm.DB) {
		if tx.Statement.Table == "users" && !stopped.Swap(true) {
			check.OK(t, h.db.Exec("UPDATE users SET disabled = ? WHERE username = ?", true, "ben").Error)
		}
	}))
	_, err := h.letIn(ben())
	check.Code(t, err, apierr.CodeForbidden)
}

func TestWhoIsInNoGroupGetsNoAccountAndIsToldSo(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	none := func(o *accounts.Outsider) { o.Role = 0 }
	_, err := h.letIn(ben(none))
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "not in a group that can use Netboot")
	check.Equal(t, "how many accounts there are", len(h.everybody()), 1)

	said := h.said("refused")
	check.Equal(t, "it is written down", len(said), 1)
	check.Contains(t, said[0], "user=ben with=oidc from=192.0.2.10")
}

// Where somebody was signed in already, and their scripts, would go on with what they could do
// before.
func TestWhoHasLeftTheirGroupsCanDoNothingUntilTheyAreInOneAgain(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	before := h.comes(ben())
	token, _, err := h.MakeToken(t.Context(), &before.Caller, accounts.NewToken{Name: "nightly", Role: models.RoleViewer})
	check.OK(t, err)

	gone := ben(func(o *accounts.Outsider) { o.Role, o.FullName = 0, "Ben the Former" })
	check.Contains(t, func() string { _, err := h.WouldBe(t.Context(), gone); return err.Error() }(), "not in a group that can use Netboot")
	check.Must[*accounts.Caller](t)(h.Who(t.Context(), token)) // Trying it out has done nothing.

	_, err = h.letIn(gone)
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "not in a group that can use Netboot")
	check.Equal(t, "nothing was begun for them", len(check.Must[[]models.Session](t)(h.Sessions(t.Context(), &before.Caller))), 1)
	h.out(before.Credential)
	h.out(token)
	check.Equal(t, "what is left of them", h.everybody()["ben"], "oidc, , Ben Okafor, ben@example.net")
	_, err = h.letIn(gone)
	check.Code(t, err, apierr.CodeForbidden)

	h.comes(ben())
	check.Equal(t, "what the script may do again", check.Must[*accounts.Caller](t)(h.Who(t.Context(), token)).Role, models.RoleViewer)
}

// Whoever looks after the server gets in when no provider can be asked, which takes an admin
// whose password is kept here.
func TestThereIsAlwaysAnAdminWhosePasswordIsKeptHere(t *testing.T) {
	h := start(t)
	alice := h.add("alice", models.RoleAdmin)
	admin := func(o *accounts.Outsider) { o.Role = models.RoleAdmin }
	theirs := h.comes(ben(admin))

	yes, viewer := true, models.RoleViewer
	for _, change := range []accounts.UserChange{{Disabled: &yes}, {Role: &viewer}} {
		_, err := h.ChangeUser(t.Context(), &theirs.Caller, alice.ID, change)
		check.Code(t, err, apierr.CodeConflict)
		check.Contains(t, err.Error(), "alice is the only admin whose password is kept here")
	}
	check.Code(t, h.DeleteUser(t.Context(), &theirs.Caller, alice.ID), apierr.CodeConflict)

	// Those from outside come and go, for she is still there.
	check.Equal(t, "what their groups make of them", h.comes(ben()).Role, models.RoleOperator)
	h.comes(ben(admin))
	_, err := h.ChangeUser(t.Context(), &h.in("alice").Caller, theirs.User.ID, accounts.UserChange{Role: &viewer})
	check.OK(t, err)

	// Without her, which nothing here lets happen, the last one is not lost to a group.
	h.comes(ben(admin))
	check.OK(t, h.db.Model(alice).Update("disabled", true).Error)
	still := h.comes(ben(func(o *accounts.Outsider) { o.FullName = "Benjamin Okafor" }))
	check.Equal(t, "the last admin", []any{still.Role, still.User.FullName}, []any{models.RoleAdmin, "Benjamin Okafor"})
	check.Equal(t, "in no group at all", h.comes(ben(func(o *accounts.Outsider) { o.Role = 0 })).Role, models.RoleAdmin)
	check.Equal(t, "that is written down", len(h.said("against what their groups say")), 2)
	check.Equal(t, "what they would be", check.Must[*models.User](t)(h.WouldBe(t.Context(), ben())).Role, models.RoleAdmin)
	check.Equal(t, "and trying it out is not", len(h.said("against what their groups say")), 2)
	h.comes(ben(func(o *accounts.Outsider) { o.Subject, o.Username, o.Role = "9", "carla", models.RoleAdmin }))
	check.Equal(t, "once there are two", h.comes(ben()).Role, models.RoleOperator)
}

func TestNobodyFromOutsideIsTheFirst(t *testing.T) {
	h := start(t)
	_, err := h.letIn(ben(func(o *accounts.Outsider) { o.Role = models.RoleAdmin }))
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "has to be set up first")
	setup := check.Must[accounts.Setup](t)(h.Setup(t.Context()))
	check.True(t, "it can still be set up", setup.Needed && setup.Open)
}

func TestWhoComesTwiceAtOnceGetsOneAccount(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	// Not every engine lets two of them get as far as this at the same time, so here is one that
	// comes just before the other is written down.
	first := true
	check.OK(t, h.db.Callback().Create().Before("gorm:create").Register("test:first", func(tx *gorm.DB) {
		if user, ok := tx.Statement.Dest.(*models.User); ok && first {
			first = false
			twin := *user
			_ = tx.AddError(tx.Session(&gorm.Session{NewDB: true}).Create(&twin).Error)
		}
	}))
	h.comes(ben(func(o *accounts.Outsider) { o.Subject, o.Username = "7", "carla" }))
	check.True(t, "there was another", !first)
	check.OK(t, h.db.Callback().Create().Remove("test:first"))

	// Some engines show what others write while one is still looking, so here is one that comes
	// between looking for the person and looking for their name.
	between := false
	check.OK(t, h.db.Callback().Query().After("gorm:query").Register("test:between", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.User); ok && !between && errors.Is(tx.Error, gorm.ErrRecordNotFound) {
			between = true
			subject, _ := tx.Statement.Vars[1].(string)
			twin := models.User{Username: "dana", Source: models.SourceOIDC, Subject: &subject, Role: models.RoleOperator}
			another := tx.Session(&gorm.Session{NewDB: true})
			another.Error = nil // It has the one of what was looked for.
			check.OK(t, another.Create(&twin).Error)
		}
	}))
	h.comes(ben(func(o *accounts.Outsider) { o.Subject, o.Username = "8", "dana" }))
	check.True(t, "there was another then too", between)
	check.OK(t, h.db.Callback().Query().Remove("test:between"))

	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			_, err := h.letIn(ben())
			check.Equal(t, "why they could not come in", err, nil)
		})
	}
	group.Wait()
	check.Equal(t, "how many accounts there are", len(h.everybody()), 4)
}

func TestWhatSomebodyWouldBeIsSaidWithoutAnythingComingOfIt(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	would := func(who accounts.Outsider) string {
		user, err := h.WouldBe(t.Context(), who)
		if err != nil {
			return apierr.Message(err)
		}
		return user.Username + ", " + user.Role.String()
	}
	check.Equal(t, "somebody new", would(ben()), "ben, operator")
	check.Equal(t, "who has an account", len(h.everybody()), 1)
	h.comes(ben())
	before := h.everybody()
	check.Equal(t, "with other groups", would(ben(func(o *accounts.Outsider) { o.Username, o.Role = "benjamin", models.RoleAdmin })), "benjamin, admin")
	check.Contains(t, would(ben(func(o *accounts.Outsider) { o.Subject = "666" })), "Somebody else is called ben here")
	check.Contains(t, would(ben(func(o *accounts.Outsider) { o.Role = 0 })), "not in a group")
	check.Equal(t, "and nothing has changed", h.everybody(), before)
}

func TestItIsSaidWhoComesFromWhere(t *testing.T) {
	h := start(t)
	for _, name := range []string{"dmitri", "alice", "erin", "frank", "grace"} {
		h.add(name, models.RoleAdmin)
	}
	h.comes(ben())
	h.comes(ben(func(o *accounts.Outsider) { o.Source = models.SourceSAML; o.Username = "carla" }))

	// Neither of these can sign in.
	stopped := h.add("dana", models.RoleAdmin)
	check.OK(t, h.db.Model(stopped).Update("disabled", true).Error)
	left := func(role models.Role) accounts.Outsider {
		return ben(func(o *accounts.Outsider) { o.Subject, o.Username, o.Role = "7", "abel", role })
	}
	h.comes(left(models.RoleViewer))
	_, err := h.letIn(left(0))
	check.Fails(t, err, "not in a group")

	faults := testsupport.FaultsIn(t, h.db)
	var from map[models.Source]accounts.People
	faults.Each(t, func() (err error) { from, err = h.BySource(t.Context()); return err })
	check.Equal(t, "who", from, map[models.Source]accounts.People{
		models.SourceLocal: {Names: []string{"alice", "dmitri", "erin", "frank"}, Total: 5}, models.SourceDirectory: {},
		models.SourceOIDC: {Names: []string{"ben"}, Total: 1}, models.SourceSAML: {Names: []string{"carla"}, Total: 1},
	})
}

func TestADatabaseThatFailsLeavesNobodyFromOutsideHalfway(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	faults := testsupport.FaultsIn(t, h.db)
	in := func(who accounts.Outsider) func() error {
		return func() error { _, err := h.letIn(who); return onlyInternal(err) }
	}
	admin := ben(func(o *accounts.Outsider) { o.Role = models.RoleAdmin })
	faults.Each(t, in(admin))
	faults.Each(t, in(ben(func(o *accounts.Outsider) { o.FullName = "Benjamin Okafor" }))) // It takes a look at the other admins.
	faults.Each(t, func() error { _, err := h.WouldBe(t.Context(), admin); return onlyInternal(err) })
	faults.Each(t, func() error { // Whoever is refused has to be told that, and not that it did not work.
		_, err := h.letIn(ben(func(o *accounts.Outsider) { o.FullName, o.Role = "", 0 }))
		if apierr.CodeOf(err) == apierr.CodeForbidden {
			return nil
		}
		return errors.Join(err, onlyInternal(err))
	})
	h.comes(ben(func(o *accounts.Outsider) { o.FullName = "Benjamin Okafor" }))
	check.Equal(t, "who they are", h.everybody()["ben"], "oidc, operator, Benjamin Okafor, ben@example.net")

	for n := 1; n < 8; n++ { // As when another transaction was in the way.
		faults.Again(n)
		check.OK(t, in(ben(func(o *accounts.Outsider) {
			o.Subject, o.Username = fmt.Sprint("again ", n), fmt.Sprint("somebody-", n)
		}))())
		faults.Off()
	}
	check.Equal(t, "how many accounts there are", len(h.everybody()), 9)
}
