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

package ways

import (
	"container/list"
	"sync"
	"time"
)

// held keeps things for whoever comes back for them, each by a name that cannot be guessed, for
// a while and for one time. There is room for only so many, so that nobody can fill the memory
// with what they never come back for: the oldest makes room for a new one, first of all the
// oldest of whoever has too many already.
type held[T any] struct {
	lasts time.Duration

	mu    sync.Mutex
	items map[string]*list.Element
	order *list.List // of *item, the oldest first
	count map[string]int
}

type item[T any] struct {
	name, owner string
	is          T
	until       time.Time
}

// How many there can be of one owner, who is an address, and altogether. There can be a whole
// company behind an address.
const (
	mostOfOne = 200
	mostOfAll = 20_000
)

func hold[T any](lasts time.Duration) *held[T] {
	return &held[T]{lasts: lasts, items: map[string]*list.Element{}, order: list.New(), count: map[string]int{}}
}

// put keeps something under a name, and reports false for a name that is there already.
func (h *held[T]) put(name, owner string, is T) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tidy()
	if _, there := h.items[name]; there {
		return false
	}
	if h.count[owner] >= mostOfOne {
		for one := h.order.Front(); one != nil; one = one.Next() {
			if h.of(one).owner == owner {
				h.drop(one)
				break
			}
		}
	}
	if h.order.Len() >= mostOfAll {
		h.drop(h.order.Front())
	}
	h.items[name] = h.order.PushBack(&item[T]{name: name, owner: owner, is: is, until: time.Now().Add(h.lasts)})
	h.count[owner]++
	return true
}

// take is what was kept under a name, which is gone from then on.
func (h *held[T]) take(name string) (is T, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tidy()
	one, ok := h.items[name]
	if !ok {
		return is, false
	}
	is = h.of(one).is
	h.drop(one)
	return is, true
}

// tidy forgets what nobody has come for in time.
func (h *held[T]) tidy() {
	for now := time.Now(); h.order.Len() > 0 && !now.Before(h.of(h.order.Front()).until); {
		h.drop(h.order.Front())
	}
}

func (h *held[T]) drop(one *list.Element) {
	is := h.of(one)
	h.order.Remove(one)
	delete(h.items, is.name)
	if h.count[is.owner]--; h.count[is.owner] == 0 {
		delete(h.count, is.owner)
	}
}

func (h *held[T]) of(one *list.Element) *item[T] {
	is, _ := one.Value.(*item[T]) // Nothing else is ever put there.
	return is
}
