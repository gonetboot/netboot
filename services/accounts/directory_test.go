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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// directory is one that a test fills. There, everybody's password is the same.
type directory struct {
	mu     sync.Mutex
	people map[string]accounts.Outsider // by what they can sign in as
	asked  []string                     // which names
	says   error                        // to everybody, in place of an answer
	hold   chan struct{}                // what it waits for before it answers, if anything
}

const theirPassword = "a harbor in the fog"

func (d *directory) Attached() bool { return len(d.people) > 0 }

func (d *directory) SignIn(ctx context.Context, name, password string) (accounts.Outsider, error) {
	who, err := d.Find(ctx, name)
	if apierr.CodeOf(err) == apierr.CodeNotFound || (err == nil && password != theirPassword) {
		return accounts.Outsider{}, signin.WrongPassword(errors.New("the directory says no"))
	}
	return who, err
}

func (d *directory) Find(ctx context.Context, name string) (accounts.Outsider, error) {
	d.mu.Lock()
	d.asked = append(d.asked, name)
	who, known := d.people[name]
	says, hold := d.says, d.hold
	d.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return who, ctx.Err()
		}
	}
	if says != nil {
		return who, says
	}
	if !known {
		return who, apierr.NotFound("The directory knows nobody by that name.")
	}
	return who, nil
}

// has puts somebody in it, who has two names there.
func (d *directory) has(username string, role models.Role) accounts.Outsider {
	who := accounts.Outsider{
		Source: models.SourceDirectory, Subject: "the entry of " + username, Username: username,
		FullName: username + " of the directory", Email: username + "@example.net", Role: role,
	}
	d.people[username], d.people[username+"@example.net"] = who, who
	return who
}

// askedOf is who it was asked about since the last time.
func (d *directory) askedOf() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	asked := d.asked
	d.asked = nil
	return asked
}

// times is how often it was asked since then.
func (d *directory) times() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.asked)
}

func (h *here) from(address, name, password string) error {
	_, err := h.SignIn(h.t.Context(), accounts.Credentials{Username: name, Password: password}, accounts.Client{Address: address})
	return err
}

func TestSomebodySignsInWithTheirDirectoryPassword(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)

	signed := check.Must[*accounts.Signed](t)(h.SignIn(t.Context(), accounts.Credentials{Username: "carla", Password: theirPassword, Remember: true}, home))
	check.Equal(t, "who she is", h.everybody()["carla"], "directory, operator, carla of the directory, carla@example.net")
	check.True(t, "she stays signed in, as she asked", signed.Session.Remembered)
	again := check.Must[*accounts.Signed](t)(h.signIn("carla@example.net", theirPassword))
	check.Equal(t, "by her other name she is the same", again.User.ID, signed.User.ID)

	_, wrong := h.signIn("carla", "not her password")
	_, nobody := h.signIn("nobody", theirPassword)
	_, locally := h.signIn("alice", "not her password")
	for _, err := range []error{wrong, nobody, locally} {
		check.Code(t, err, apierr.CodeUnauthorized)
		check.Equal(t, "what is said", apierr.Message(err), "That name and that password don’t go together.")
	}

	clear(h.directory.people) // An admin has turned it off.
	_, err := h.signIn("carla", theirPassword)
	check.Code(t, err, apierr.CodeUnauthorized)
}

func TestTheDirectoryIsNeverAskedAboutWhoHasAPasswordHere(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("alice", models.RoleViewer)
	h.in("alice")
	for _, name := range []string{"alice", " ALICE ", "Alice"} {
		_, err := h.signIn(name, theirPassword)
		check.Code(t, err, apierr.CodeUnauthorized)
	}
	check.Equal(t, "whom it was asked about", h.directory.askedOf(), []string(nil))

	// By the name that it alone knows her by it is asked, and her account is still not hers.
	_, err := h.signIn("alice@example.net", theirPassword)
	check.Code(t, err, apierr.CodeForbidden)
	check.Contains(t, err.Error(), "Somebody else is called alice here")
	check.Equal(t, "who has an account", h.everybody(), map[string]string{"alice": "local, admin, , "})

	// Somebody who comes by a button has no password here, so that name may be in the directory.
	h.comes(ben())
	h.directory.has("ben", models.RoleAdmin)
	_, err = h.signIn("ben", theirPassword)
	check.Contains(t, err.Error(), "Somebody else is called ben here")
	check.Equal(t, "who ben is", h.everybody()["ben"], "oidc, operator, Ben Okafor, ben@example.net")
}

func TestItIsKnownWhoseNameTheDirectoryIsNotAskedAbout(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.comes(ben())
	for name, want := range map[string]bool{"alice": true, " ALICE ": true, "ben": false, "nobody": false, "": false} {
		check.Equal(t, name, check.Must[bool](t)(h.KeptHere(t.Context(), name)), want)
	}
	testsupport.FaultsIn(t, h.db).Each(t, func() error {
		_, err := h.KeptHere(t.Context(), "alice")
		return err
	})
}

func TestADirectoryThatDoesNotAnswerKeepsNobodyOutWhoHasAPasswordHere(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	check.OK(t, h.from("192.0.2.77", "carla", theirPassword))
	h.directory.askedOf()

	// It takes the question and says nothing, to as many as may ask at once.
	h.directory.hold = make(chan struct{})
	h.directory.says = signin.Unavailable("The directory", context.DeadlineExceeded)
	var waiting sync.WaitGroup
	for range 10 {
		waiting.Go(func() { check.Code(t, h.from("192.0.2.10", "carla", theirPassword), apierr.CodeUnavailable) })
		waiting.Go(func() { check.Code(t, h.from("192.0.2.77", "carla", theirPassword), apierr.CodeUnavailable) })
	}
	for began := time.Now(); h.directory.times() < 20; time.Sleep(time.Millisecond) {
		check.True(t, "all of them are asking", time.Since(began) < 10*time.Second)
	}
	check.OK(t, h.from("192.0.2.20", "alice", password)) // She does not wait for any of them.
	close(h.directory.hold)
	waiting.Wait()
	check.Equal(t, "what counts of that", []int{h.failed("carla", ""), h.failed("carla", "192.0.2.77")}, []int{0, 0})

	// None of that was a guess, and it goes on to be none.
	h.in("alice")
	for range 9 {
		check.Code(t, h.from("192.0.2.30", "carla", theirPassword), apierr.CodeUnavailable)
	}
	h.directory.says = nil
	check.OK(t, h.from("192.0.2.40", "carla", theirPassword))
}

func TestADirectoryThatIsDownIsNotAskedWithoutEnd(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	h.directory.says = signin.Unavailable("The directory", errors.New("refused"))
	for range 10 {
		check.Code(t, h.from("192.0.2.10", "carla", theirPassword), apierr.CodeUnavailable)
	}
	h.directory.askedOf()
	for range 12 {
		check.Code(t, h.from("192.0.2.10", "carla", theirPassword), apierr.CodeTooMany)
	}
	check.Equal(t, "whom it was asked about then", h.directory.askedOf(), []string(nil))
	h.in("alice")

	// What does not count is no way to have the guesses before it forgotten.
	for i := range 9 {
		check.Code(t, h.from("192.0.2.50", "alice", fmt.Sprint("guess ", i)), apierr.CodeUnauthorized)
	}
	check.Code(t, h.from("192.0.2.50", "carla", theirPassword), apierr.CodeUnavailable)
	check.Code(t, h.from("192.0.2.50", "nobody", "x"), apierr.CodeUnavailable)
	check.Code(t, h.from("192.0.2.50", "alice", "guess 10"), apierr.CodeUnauthorized)
	check.Code(t, h.from("192.0.2.50", "alice", password), apierr.CodeTooMany)
}

func TestGuessesAtADirectoryPasswordAreHeldBackAsAnyOther(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	carla := check.Must[*accounts.Signed](t)(h.signIn("carla", theirPassword)).User
	guess := func(i int, name, password string) error { return h.from(fmt.Sprint("198.51.100.", i), name, password) }
	for i := range 10 {
		check.Code(t, guess(i, "carla", "a guess"), apierr.CodeUnauthorized)
	}
	now := check.Must[*models.User](t)(h.User(t.Context(), carla.ID))
	check.True(t, "her account is locked", now.Locked(h.now))
	h.directory.askedOf()
	check.Code(t, guess(20, "carla", theirPassword), apierr.CodeUnauthorized)
	check.Equal(t, "whom the directory was asked about then", h.directory.askedOf(), []string(nil))
	check.Code(t, guess(21, "carla@example.net", theirPassword), apierr.CodeUnauthorized) // Nor is another name a way round it.
	h.later(15 * time.Minute)
	check.OK(t, guess(22, "carla", theirPassword))

	// Whoever has no account yet has nothing to lock, and is guarded all the same.
	h.directory.has("dave", models.RoleViewer)
	for i := range 10 {
		check.Code(t, guess(30+i, "dave", "a guess"), apierr.CodeUnauthorized)
	}
	h.directory.askedOf()
	for i, name := range []string{"dave", " DAVE "} {
		err := guess(50+i, name, theirPassword)
		check.Code(t, err, apierr.CodeUnauthorized)
		check.Equal(t, "what is said", apierr.Message(err), "That name and that password don’t go together.")
	}
	check.Equal(t, "whom the directory was asked about then", h.directory.askedOf(), []string(nil))
	h.later(30 * time.Second)
	check.OK(t, guess(60, "dave", theirPassword))
	check.OK(t, guess(61, "dave", theirPassword))

	// To be kept out by the directory takes the right password, so it is no guess, and neither is
	// to be in no group.
	h.directory.says = signin.KeptOut("Your password has run out. Change it where you usually do.", errors.New("773"))
	for i := range 12 {
		for name, known := range map[string]string{"dave": "dave", "erin": ""} {
			err := guess(70+i, name, theirPassword)
			check.Code(t, err, apierr.CodeForbidden)
			check.Contains(t, err.Error(), "has run out")
			check.Contains(t, h.said("kept out by the directory")[0], "user="+cmp.Or(known, `""`)+" from=198.51.100.")
		}
	}
	h.directory.says = nil
	h.directory.has("erin", 0)
	for i := range 12 {
		check.Contains(t, guess(100+i, "erin", theirPassword).Error(), "not in a group")
	}
	check.OK(t, guess(120, "dave", theirPassword))
}

// Behind some addresses is a whole company, on a Monday morning.
func TestManyPeopleComeFromOneAddress(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	for i := range 25 {
		name := fmt.Sprint("somebody-", i)
		h.directory.has(name, models.RoleViewer)
		check.OK(t, h.from("192.0.2.10", name, theirPassword))
	}
	for i := range 25 {
		check.OK(t, h.from("192.0.2.10", fmt.Sprint("somebody-", i), theirPassword))
	}
}

func TestADatabaseThatFailsLetsNobodyInFromTheDirectory(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	faults := testsupport.FaultsIn(t, h.db)
	tried := 0
	faults.Each(t, func() error {
		tried++
		return onlyInternal(h.from(fmt.Sprint("192.0.2.", tried), "carla", theirPassword))
	})
	faults.Each(t, func() error { // A wrong password that could not be counted is not said to be one.
		tried++
		err := h.from(fmt.Sprint("192.0.2.", tried), "carla", "a guess")
		if apierr.CodeOf(err) == apierr.CodeUnauthorized {
			return nil
		}
		return errors.Join(err, onlyInternal(err))
	})
	check.OK(t, h.from("192.0.2.200", "carla@example.net", theirPassword))
	check.Equal(t, "what was wrong with her other name", h.failed("carla", ""), 0)

	h.directory.says = signin.Unavailable("The directory", errors.New("refused"))
	faults.Each(t, func() error {
		tried++
		return onlyInternal(h.from(fmt.Sprint("192.0.2.", tried), "carla", theirPassword))
	})
}

// An admin could otherwise go through a dictionary where the settings are tried out.
func TestAPasswordThatIsTriedOutCountsAsAnyOther(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	for range 9 {
		check.OK(t, h.TakeTry(home))
		h.EndTry(home, signin.Failed)
	}
	// Nobody has more of them by asking in between where nobody answers, or where everything is
	// right.
	for range 9 {
		for _, went := range []signin.State{signin.NotReached, signin.Passed} {
			check.OK(t, h.TakeTry(home))
			h.EndTry(home, went)
		}
	}
	check.OK(t, h.TakeTry(home))
	check.Code(t, h.TakeTry(home), apierr.CodeTooMany)
	_, err := h.signIn("alice", password)
	check.Code(t, err, apierr.CodeTooMany)
}

func TestWhoTriedADirectoryPasswordIsWrittenDownAndTheNameTypedIsNot(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	check.OK(t, h.from("192.0.2.10", "carla", theirPassword))
	check.Code(t, h.from("192.0.2.10", "carla", "a guess"), apierr.CodeUnauthorized)
	check.Code(t, h.from("192.0.2.10", "a password in the wrong field", "carla"), apierr.CodeUnauthorized)
	said := h.said("refused")
	slices.Sort(said)
	check.Equal(t, "what is written", said, []string{
		"a sign-in was refused user=carla from=192.0.2.10",
		"a sign-in was refused, by a name that nobody has from=192.0.2.10",
	})
}

func TestSomebodyIsAddedFromTheDirectoryBeforeTheyCome(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	add := func(name string) (*models.User, error) {
		return h.AddUser(t.Context(), accounts.NewUser{Username: name, Source: models.SourceDirectory})
	}
	faults := testsupport.FaultsIn(t, h.db)
	var carla *models.User
	faults.Each(t, func() (err error) { carla, err = add(" carla@example.net "); return err })
	check.Equal(t, "who she is", h.everybody()["carla"], "directory, operator, carla of the directory, carla@example.net")
	check.True(t, "she has not been here", carla.LastSignInAt == nil && !carla.MustChangePassword)
	check.Equal(t, "and is the same when she comes", check.Must[*accounts.Signed](t)(h.signIn("carla", theirPassword)).User.ID, carla.ID)

	h.directory.has("alice", models.RoleAdmin)
	h.directory.has("dave", 0)
	for name, why := range map[string]string{
		"":                  "is needed",
		"nobody":            "The directory knows nobody by that name.",
		"carla":             "carla is here already.",
		"alice@example.net": "Somebody else is called alice here.",
		"dave":              "They are in no group that can use Netboot.",
	} {
		_, err := add(name)
		check.Field(t, err, "username", why)
	}
	h.directory.says = signin.Unavailable("The directory", errors.New("refused"))
	_, err := add("erin")
	check.Code(t, err, apierr.CodeUnavailable)
	h.directory.says = nil
	clear(h.directory.people)
	_, err = add("erin")
	check.Field(t, err, "source", "no directory")
	_, err = h.AddUser(t.Context(), accounts.NewUser{Username: "erin", Source: models.SourceOIDC})
	check.Field(t, err, "source", "when they first sign in")
	check.Equal(t, "how many accounts there are", len(h.everybody()), 2)
}
