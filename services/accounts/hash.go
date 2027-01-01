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
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// cost is what it takes to try a password. It is written with each hash, so that raising it
// leaves the passwords there are as they are, until each is next used.
type cost struct {
	memory  uint32 // KiB
	passes  uint32
	threads uint8
}

// The cost of a new hash: about 50 ms, which nobody notices and which is long to somebody
// with a stolen database and a dictionary.
var usualCost = cost{memory: 64 * 1024, passes: 1, threads: 4}

const (
	saltBytes = 16
	hashBytes = 32
)

// hashing is how many passwords are worked on at once. Each takes 64 MB while it lasts, and
// anybody who can reach the server can send one.
var hashing = make(chan struct{}, 4)

// inTurn does something with a password once there is room for one more.
func inTurn(ctx context.Context, do func() error) error {
	select {
	case hashing <- struct{}{}:
		defer func() { <-hashing }()
		return do()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c cost) hash(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, c.passes, c.memory, c.threads, hashBytes)
}

// hashPassword is what is kept of a password: argon2id, with its cost and its salt, in the
// form other programs write it too.
func hashPassword(ctx context.Context, password string) (written string, err error) {
	salt := make([]byte, saltBytes)
	_, _ = rand.Read(salt) // It never fails.
	err = inTurn(ctx, func() error {
		written = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
			usualCost.memory, usualCost.passes, usualCost.threads,
			base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(usualCost.hash(password, salt)))
		return nil
	})
	return written, err
}

// passwordIs reports whether a password is the one a hash was made of. No password is the
// one of a hash that cannot be read. It is for inTurn.
func passwordIs(password, written string) bool {
	c, salt, want, ok := readHash(written)
	return ok && subtle.ConstantTimeCompare(c.hash(password, salt), want) == 1
}

// cheaper reports whether a hash took less than one made today would.
func cheaper(written string) bool {
	c, _, _, ok := readHash(written)
	return ok && c != usualCost
}

func readHash(written string) (c cost, salt, hash []byte, ok bool) {
	parts := strings.Split(written, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return cost{}, nil, nil, false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &c.memory, &c.passes, &c.threads); err != nil {
		return cost{}, nil, nil, false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return cost{}, nil, nil, false
	}
	hash, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) != hashBytes || c.passes == 0 || c.threads == 0 {
		return cost{}, nil, nil, false
	}
	return c, salt, hash, true
}

// likeNobodys takes as long as it does to check a password here, for one that is not checked.
// Otherwise how long it takes to be told no would tell who has an account.
func likeNobodys(ctx context.Context, password string) error {
	nobodys := nobodysHash()
	return inTurn(ctx, func() error {
		passwordIs(password, nobodys)
		return nil
	})
}

// nobodysHash is what is compared with then.
var nobodysHash = sync.OnceValue(func() string {
	hash, _ := hashPassword(context.Background(), rand.Text()) // It only fails for a context that is done.
	return hash
})
