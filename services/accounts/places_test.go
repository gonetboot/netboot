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
	"fmt"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/testsupport/check"
)

// Anybody who knows a name can send wrong passwords for it, from as many addresses as they have
// and for as long as they like. That must not be a way to keep somebody out.
func TestNobodyIsLockedOutOfWhereTheyAreFromSomewhereElse(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.directory.has("carla", models.RoleOperator)
	for name, right := range map[string]string{"alice": password, "carla": theirPassword} {
		there := check.Must[*accounts.Signed](t)(h.signIn(name, right))
		for range 4 {
			for i := range 40 {
				check.Code(t, h.from(fmt.Sprint("198.51.100.", i), name, "a guess"), apierr.CodeUnauthorized)
			}
			check.Equal(t, "what counts at the account of "+name, h.failed(name, ""), 10)
			check.Code(t, h.from("198.51.100.50", name, right), apierr.CodeUnauthorized)
			check.Must[*accounts.Signed](t)(h.signIn(name, right))
			h.later(15 * time.Minute)
		}
		check.Must[*accounts.Caller](t)(h.Who(t.Context(), there.Credential))
		check.OK(t, h.from("198.51.100.50", name, right)) // It has opened, and this is a place of theirs now.
	}
	check.Equal(t, "how often it is written down", len(h.said("an account is locked after too many wrong passwords")), 8)
}

// Somebody can sit in the same office, and guess from there. That locks the office, and nothing
// else.
func TestGuessesFromAPlaceOfSomebodysLockOnlyThatPlace(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.add("ben", models.RoleViewer)
	h.directory.has("carla", models.RoleOperator)
	const office = "2001:db8:0:7::/64"
	check.OK(t, h.from("2001:db8:0:7::20", "ben", password))
	for name, right := range map[string]string{"alice": password, "carla": theirPassword} {
		there := check.Must[*accounts.Signed](t)(h.signIn(name, right))
		check.OK(t, h.from("2001:db8:0:7::1", name, right))
		for i := range 10 { // The office is one place, whichever address it has there.
			h.later(30 * time.Second)
			check.Equal(t, "what counts in the office", h.failed(name, office), i)
			check.Code(t, h.from(fmt.Sprint("2001:db8:0:7::", i), name, "a guess"), apierr.CodeUnauthorized)
		}
		check.Equal(t, "what counts anywhere else", []int{h.failed(name, home.Address), h.failed(name, "")}, []int{0, 0})
		h.later(30 * time.Second)
		check.Code(t, h.from("2001:db8:0:7::1", name, right), apierr.CodeUnauthorized)
		check.OK(t, h.from("192.0.2.10", name, right))
		check.OK(t, h.from("198.51.100.1", name, right))
		h.later(30 * time.Second)
		check.OK(t, h.from("2001:db8:0:7::20", "ben", password))
		check.Contains(t, h.said("is locked")[0], "user="+name+" from="+office)

		// By the name that only the directory knows, it is as locked.
		if there.User.Source == models.SourceDirectory {
			h.later(30 * time.Second)
			check.Code(t, h.from("2001:db8:0:7::1", name+"@example.net", right), apierr.CodeUnauthorized)
		}
		h.later(15 * time.Minute)
		check.OK(t, h.from("2001:db8:0:7::1", name, right))
	}
}

func TestAPasswordThatIsResetOpensEveryPlace(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	ben := h.add("ben", models.RoleViewer)
	places := []string{"192.0.2.10", "192.0.2.20", ""}
	for _, place := range places[:2] {
		check.OK(t, h.from(place, "ben", password))
	}
	for i := range 10 {
		for _, place := range places[:2] {
			check.Code(t, h.from(place, "ben", "forgot it"), apierr.CodeUnauthorized)
		}
		check.Code(t, h.from(fmt.Sprint("198.51.100.", i), "ben", "a guess"), apierr.CodeUnauthorized)
	}
	locked := check.Must[*models.User](t)(h.User(t.Context(), ben.ID))
	check.Equal(t, "what of his is locked", []any{locked.Locked(h.now), len(locked.Places)}, []any{true, 2})

	const given = "maple harbor lantern"
	h.later(5 * time.Minute) // for the tries of the two addresses, and not for the locks
	check.OK(t, h.ResetPassword(t.Context(), &h.in("alice").Caller, ben.ID, given))
	for _, place := range places {
		check.Equal(t, "what counts at "+place, h.failed("ben", place), 0)
	}
	check.Equal(t, "what is said to be locked", len(check.Must[*models.User](t)(h.User(t.Context(), ben.ID)).Places), 0)
	for _, address := range []string{"192.0.2.10", "192.0.2.20", "198.51.100.30"} {
		check.OK(t, h.from(address, "ben", given))
	}
}

// Whoever signs in somewhere else types no password here, and a server that is not told where
// somebody is would take everybody to be in the same place.
func TestAPlaceIsNotedOnlyWhereThatIsOfUse(t *testing.T) {
	h := start(t)
	h.add("alice", models.RoleAdmin)
	h.comes(ben())
	check.OK(t, h.from("", "alice", password))
	var places int64
	check.OK(t, h.db.Model(&models.Place{}).Count(&places).Error)
	check.Equal(t, "how many are noted", places, int64(0))
}
