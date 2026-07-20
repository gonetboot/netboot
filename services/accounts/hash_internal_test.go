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
	"errors"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestAPasswordIsKeptAsWhatCannotBeReadBack(t *testing.T) {
	t.Parallel()
	one := check.Must[string](t)(hashPassword(t.Context(), "correct horse battery"))
	two := check.Must[string](t)(hashPassword(t.Context(), "correct horse battery"))
	check.True(t, "the same password is kept differently each time", one != two)
	check.Contains(t, one, "$argon2id$v=19$m=64,t=1,p=1$")
	check.True(t, "it is the one", check.Must[bool](t)(passwordIs(t.Context(), "correct horse battery", one)))
	check.True(t, "another is not", !check.Must[bool](t)(passwordIs(t.Context(), "correct horse batterz", one)))
}

func TestAHashThatCannotBeReadIsNobodysPassword(t *testing.T) {
	t.Parallel()
	for _, written := range []string{
		"", "plain", "$argon2i$v=19$m=64,t=1,p=1$AAAA$AAAA", "$argon2id$v=18$m=64,t=1,p=1$AAAA$AAAA",
		"$argon2id$v=19$m=x$AAAA$AAAA", "$argon2id$v=19$m=64,t=1,p=1$!$AAAA", "$argon2id$v=19$m=64,t=1,p=1$AAAA$!",
		"$argon2id$v=19$m=64,t=1,p=1$AAAA$AAAA",                                        // too short a hash
		"$argon2id$v=19$m=64,t=0,p=1$AAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", // which argon2 panics on
	} {
		right, err := passwordIs(t.Context(), "", written)
		check.OK(t, err)
		check.True(t, "nothing is right for "+written, !right)
		check.True(t, "and it is not made again", !cheaper(written))
	}
}

// What it cost when it was made is written with a hash, and signing in makes it again at
// what it costs now.
func TestAnOldHashIsRenewedWhenItsPasswordIsUsed(t *testing.T) {
	t.Parallel()
	s := New(testsupport.OpenDB(t), testsupport.Logger(), nil)
	const old = "$argon2id$v=19$m=32,t=1,p=1$" // half of what it costs now
	salt := []byte("0123456789abcdef")
	hash := check.Must[[]byte](t)(cost{memory: 32, passes: 1, threads: 1}.hash(t.Context(), "correct horse battery", salt))
	user := models.User{Username: "alice", Role: models.RoleViewer, Source: models.SourceLocal, PasswordHash: old + encoded(salt) + "$" + encoded(hash)}
	check.OK(t, s.db.Create(&user).Error)

	check.Must[*Signed](t)(s.SignIn(t.Context(), Credentials{Username: "alice", Password: "correct horse battery"}, Client{}))
	now := check.Must[*models.User](t)(s.User(t.Context(), user.ID))
	check.Contains(t, now.PasswordHash, "$m=64,t=1,p=1$")
	check.Must[*Signed](t)(s.SignIn(t.Context(), Credentials{Username: "alice", Password: "correct horse battery"}, Client{}))

	// Somebody can have been given another password while this one was made again.
	s.renewHash(t.Context(), &user, "correct horse battery")
	check.Equal(t, "what is kept then", check.Must[*models.User](t)(s.User(t.Context(), user.ID)).PasswordHash, now.PasswordHash)
}

func TestNobodyWaitsForAPasswordTheyGaveUpOn(t *testing.T) {
	t.Parallel()
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	// Either of the two that are ready may be picked, so it is tried until the other one is.
	for range 1000 {
		if _, err := hashPassword(gone, "correct horse battery"); err != nil {
			return
		}
	}
	t.Error("it went on for somebody who had gone")
}

// saysNo is a directory that does so at once, and does something else first.
type saysNo func()

func (saysNo) Attached() bool { return true }

func (do saysNo) SignIn(context.Context, string, string) (Outsider, error) {
	do()
	return Outsider{}, dontGoTogether()
}

func (saysNo) Find(context.Context, string) (Outsider, error) { return Outsider{}, nil }

// How long a no takes would otherwise tell which names have a password here.
func TestAHashIsMadeForWhoeverTheDirectoryTurnsAway(t *testing.T) {
	t.Parallel()
	ctx, leave := context.WithCancel(t.Context())
	s := New(testsupport.OpenDB(t), testsupport.Logger(), saysNo(leave))
	nobodysHash()
	for range cap(hashing) {
		hashing <- struct{}{}
	}
	_, err := s.SignIn(ctx, Credentials{Username: "nobody", Password: "a guess at it"}, Client{})
	for range cap(hashing) {
		<-hashing
	}
	check.True(t, "they went while it waited for its turn to be made", errors.Is(err, context.Canceled))
}
