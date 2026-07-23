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
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/testsupport/check"
)

// failed is how many wrong passwords in a row count at somebody's account, or at a place of theirs
// if one is named. It is 10 while that is locked.
func (h *here) failed(name, place string) int {
	h.t.Helper()
	var user models.User
	check.OK(h.t, h.db.Where("username = ?", name).Take(&user).Error)
	is := user.Lock
	if place != "" {
		var one models.Place
		check.OK(h.t, h.db.Where("user_id = ? AND address = ?", user.ID, place).Take(&one).Error)
		is = one.Lock
	}
	if is.Locked(h.now) {
		return 10
	}
	return is.FailedSignIns
}

// Somebody can send any number of guesses at once, and only a few are looked at in the same
// moment. The others wait, and what is found out about the first of them holds for those too.
func TestAnAccountThatIsLockedMeanwhileIsLockedForWhoeverWaits(t *testing.T) {
	h := start(t)
	alice := h.add("alice", models.RoleViewer)
	there := h.in("alice")

	known := make(chan struct{}, 1)
	check.OK(t, h.db.Callback().Query().After("gorm:query").Register("test:known", func(tx *gorm.DB) {
		if tx.Statement.Table == "users" {
			select {
			case known <- struct{}{}:
			default:
			}
		}
	}))
	goOn := accounts.Busy()
	refused := make(chan error, 1)
	go func() { refused <- h.from("192.0.2.77", "alice", password) }()
	<-known // Her account has been looked up, and is open.
	check.OK(t, h.db.Model(alice).UpdateColumn("locked_until", h.now.Add(15*time.Minute)).Error)
	goOn()
	check.Code(t, <-refused, apierr.CodeUnauthorized)

	// A browser that has moved since it was let in is told so, and by when.
	moved := accounts.Client{Address: "192.0.2.77"}
	check.Code(t, h.ChangePassword(t.Context(), &there.Caller, password, "maple harbor lantern", moved), apierr.CodeTooMany)
	h.later(15 * time.Minute)
	check.OK(t, h.ChangePassword(t.Context(), &there.Caller, password, "maple harbor lantern", moved))
}

func TestGuessesThatADirectoryHasNotAnsweredCountAlready(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	check.OK(t, h.from("192.0.2.77", "carla", theirPassword))
	h.directory.askedOf()

	h.directory.hold = make(chan struct{})
	var waiting sync.WaitGroup
	for i := range 10 {
		waiting.Go(func() {
			check.Code(t, h.from(fmt.Sprint("198.51.100.", i), "carla", "a guess"), apierr.CodeUnauthorized)
		})
	}
	for began := time.Now(); h.directory.times() < 10; time.Sleep(time.Millisecond) {
		check.True(t, "all of them are asking", time.Since(began) < 10*time.Second)
	}
	soon, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := h.SignIn(soon, accounts.Credentials{Username: "carla", Password: theirPassword}, home)
	check.Code(t, err, apierr.CodeUnauthorized)
	close(h.directory.hold)
	waiting.Wait()
	check.Equal(t, "how many it was asked about", h.directory.times(), 10)
	check.Equal(t, "how many count", h.failed("carla", ""), 10)
	h.later(15 * time.Minute)
	check.OK(t, h.from("198.51.100.20", "carla", theirPassword))
}

func TestWhatTheDirectoryCouldNotSayLeavesTheCountAsItWas(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	check.OK(t, h.from("192.0.2.77", "carla", theirPassword))
	for address, place := range map[string]string{"192.0.2.77": "192.0.2.77", "192.0.2.78": ""} {
		for wrong := range 10 {
			h.later(time.Minute) // The address has another try then, and nothing else is different.
			h.directory.says = signin.Unavailable("The directory", errors.New("refused"))
			check.Code(t, h.from(address, "carla", "a guess"), apierr.CodeUnavailable)
			check.Equal(t, "how many count", h.failed("carla", place), wrong)
			h.directory.says = nil
			check.Code(t, h.from(address, "carla", "a guess"), apierr.CodeUnauthorized)
		}
		check.Equal(t, "how many count in the end", h.failed("carla", place), 10)
	}
}

func TestWhoIsRemovedWhileTheDirectoryIsAskedCountsForNothing(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	carla := check.Must[*accounts.Signed](t)(h.signIn("carla", theirPassword)).User
	h.directory.askedOf()
	h.directory.hold, h.directory.says = make(chan struct{}), signin.Unavailable("The directory", context.DeadlineExceeded)
	told := make(chan error, 1)
	go func() { told <- h.from("192.0.2.77", "carla", theirPassword) }()
	for h.directory.times() == 0 {
		time.Sleep(time.Millisecond)
	}
	check.OK(t, h.DeleteUser(t.Context(), &h.in("alice").Caller, carla.ID))
	close(h.directory.hold)
	check.Code(t, <-told, apierr.CodeUnavailable)
}

// Whoever knows the password has made mistakes before, and guessed at nothing. That is so
// whatever comes of it then.
func TestTheRightPasswordBeginsTheCountAgain(t *testing.T) {
	h := start(t)
	ben := h.add("ben", models.RoleViewer)
	there := h.in("ben")
	wrong := func(times int) {
		t.Helper()
		for i := range times {
			check.Code(t, h.from(fmt.Sprint("198.51.100.", i), "ben", "not his password"), apierr.CodeUnauthorized)
		}
		check.Equal(t, "how many there were", h.failed("ben", ""), times)
	}
	moved := accounts.Client{Address: "192.0.2.77"}
	wrong(9)
	check.Field(t, h.ChangePassword(t.Context(), &there.Caller, password, "short", moved), "password", "It has 5 characters")
	wrong(9)
	check.OK(t, h.db.Model(ben).Update("disabled", true).Error)
	check.Code(t, h.from(moved.Address, "ben", password), apierr.CodeForbidden)
	wrong(9)
}
