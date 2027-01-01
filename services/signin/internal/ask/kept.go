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

package ask

import (
	"context"
	"log/slog"
	"time"
)

// How long what a provider says of itself is good for, and how long to wait before asking
// again for what could not be had.
const (
	goodFor  = 6 * time.Hour
	askAgain = 5 * time.Minute
)

// Kept is something a provider says of itself. It is asked for when somebody needs it and then
// kept for a while. What was good once serves for longer when there is nothing newer to be
// had: it is mostly still right, and without it nobody could sign in.
type Kept[T any] struct {
	ask func(context.Context) (T, error)
	log *slog.Logger

	// turn has one of those who need it ask, while the others wait for what comes of that.
	turn  chan struct{}
	value T
	have  bool
	asked time.Time
	err   error // what came of asking last
}

// Keep is for what this asks for.
func Keep[T any](log *slog.Logger, ask func(context.Context) (T, error)) *Kept[T] {
	return &Kept[T]{ask: ask, log: log, turn: make(chan struct{}, 1)}
}

// Get is what the provider says.
func (k *Kept[T]) Get(ctx context.Context) (T, error) { return k.get(ctx, goodFor) }

// Renewed is for when what Get said does not seem to be right any more. It asks again, unless
// that was only just done.
func (k *Kept[T]) Renewed(ctx context.Context) (T, error) { return k.get(ctx, askAgain) }

func (k *Kept[T]) get(ctx context.Context, goodFor time.Duration) (none T, err error) {
	came := time.Now()
	select {
	case k.turn <- struct{}{}:
		defer func() { <-k.turn }()
	case <-ctx.Done():
		return none, ctx.Err()
	}
	if k.err != nil {
		goodFor = askAgain
	}
	if k.have && time.Since(k.asked) < goodFor {
		return k.value, nil
	}
	if !k.have && k.asked.After(came) {
		return none, k.err // Somebody else has asked while this one waited.
	}

	value, err := k.ask(ctx)
	if err != nil && ctx.Err() != nil {
		return none, err // Whoever wanted it has gone, which says nothing about the provider.
	}
	k.asked, k.err = time.Now(), err
	switch {
	case err == nil:
		k.value, k.have = value, true
	case !k.have:
		return none, err
	default:
		k.log.Warn("a provider cannot be asked what is new, so what it said before is used", "error", err)
	}
	return k.value, nil
}
