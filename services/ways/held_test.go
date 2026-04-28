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

package ways_test

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestWhatIsHeldIsThereOnceAndForAWhile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		held := ways.Hold(time.Minute)
		check.True(t, "it is kept", held.Put("a", "here", "one"))
		check.True(t, "and nothing else by its name", !held.Put("a", "there", "another"))
		time.Sleep(time.Minute - 1)
		is, ok := held.Take("a")
		check.Equal(t, "what it is", []any{is, ok}, []any{"one", true})
		is, ok = held.Take("a")
		check.Equal(t, "what it is the second time", []any{is, ok}, []any{"", false})

		held.Put("b", "here", "two")
		time.Sleep(time.Minute)
		_, ok = held.Take("b")
		check.True(t, "it is there for too long", !ok)
		check.True(t, "its name is free again", held.Put("b", "here", "three"))
	})
}

func TestNobodyCanFillTheMemoryWithWhatTheyNeverComeBackFor(t *testing.T) {
	t.Parallel()
	held := ways.Hold(time.Hour)
	there := func(name string) bool {
		_, ok := held.Take(name)
		return ok
	}
	held.Put("alice", "her office", "")
	for i := range ways.MostOfOne + 1 {
		held.Put(fmt.Sprint("mallory ", i), "one address", "")
	}
	check.True(t, "somebody else’s is not touched", there("alice"))
	check.True(t, "the oldest of whoever has too many is gone", !there("mallory 0"))
	check.True(t, "and no more than that", there("mallory 1") && there(fmt.Sprint("mallory ", ways.MostOfOne)))
	check.True(t, "one that was taken makes room", held.Put("mallory", "one address", "") && there("mallory 2"))

	held = ways.Hold(time.Hour)
	for i := range ways.MostOfAll + 1 {
		held.Put(fmt.Sprint(i), fmt.Sprint("address ", i), "")
	}
	check.True(t, "with a great many addresses, the oldest of all is gone", !there("0") && there("1"))
}
