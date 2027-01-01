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

package ask_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gonetboot/netboot/services/signin/internal/ask"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

var errDown = errors.New("it is down")

// provider says how often it has been asked, and is down when a test says so.
type provider struct {
	times int
	takes time.Duration
	down  bool
}

func (p *provider) ask(ctx context.Context) (int, error) {
	p.times++
	times, down := p.times, p.down
	select {
	case <-time.After(p.takes):
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	if down {
		return 0, errDown
	}
	return times, nil
}

func TestWhatAProviderSaysIsKeptForAWhile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := &provider{}
		kept := ask.Keep(testsupport.Logger(), p.ask)
		check.Equal(t, "asked before anybody needs it", p.times, 0)
		for range 3 {
			check.Equal(t, "what it says", check.Must[int](t)(kept.Get(t.Context())), 1)
			time.Sleep(time.Hour)
		}
		time.Sleep(3 * time.Hour)
		check.Equal(t, "what it says after six hours", check.Must[int](t)(kept.Get(t.Context())), 2)

		// Whoever finds that it is not right any more does not wait for that long.
		check.Equal(t, "renewed at once", check.Must[int](t)(kept.Renewed(t.Context())), 2)
		time.Sleep(5 * time.Minute)
		check.Equal(t, "renewed after a while", check.Must[int](t)(kept.Renewed(t.Context())), 3)
	})
}

func TestAProviderThatIsDownIsAskedAgainByWhoeverNeedsIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := &provider{down: true}
		kept := ask.Keep(testsupport.Logger(), p.ask)
		for range 2 {
			_, err := kept.Get(t.Context())
			check.Equal(t, "what is said", err, errDown)
		}
		time.Sleep(time.Hour)
		check.Equal(t, "asked only by them", p.times, 2)
		p.down = false
		check.Equal(t, "what it says", check.Must[int](t)(kept.Get(t.Context())), 3)
	})
}

func TestWhatWasGoodServesUntilThereIsSomethingNewer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var said strings.Builder
		p := &provider{}
		kept := ask.Keep(slog.New(slog.NewTextHandler(&said, nil)), p.ask)
		check.Must[int](t)(kept.Get(t.Context()))

		p.down = true
		time.Sleep(6 * time.Hour)
		for range 3 {
			check.Equal(t, "what it said before", check.Must[int](t)(kept.Get(t.Context())), 1)
		}
		check.Equal(t, "asked, and not by each of them", p.times, 2)
		check.Contains(t, said.String(), "it is down")

		p.down = false
		time.Sleep(5 * time.Minute)
		check.Equal(t, "what it says now", check.Must[int](t)(kept.Get(t.Context())), 3)
	})
}

func TestThoseWhoWaitAreToldWhatCameOfIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := &provider{down: true, takes: 10 * time.Second}
		kept := ask.Keep(testsupport.Logger(), p.ask)
		begun := time.Now()
		var all sync.WaitGroup
		for i := range 20 {
			all.Go(func() {
				time.Sleep(time.Duration(i) * time.Millisecond)
				_, err := kept.Get(t.Context())
				check.Equal(t, "what each is told", err, errDown)
			})
		}
		all.Wait()
		check.Equal(t, "how often it was asked", p.times, 1)
		check.Equal(t, "how long the last of them waited", time.Since(begun), 10*time.Second)
	})
}

func TestSomebodyWhoLeavesTakesNobodyAlong(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := &provider{takes: 10 * time.Second}
		kept := ask.Keep(testsupport.Logger(), p.ask)
		ctx, leave := context.WithTimeout(t.Context(), time.Second)
		defer leave()
		var all sync.WaitGroup
		all.Go(func() {
			_, err := kept.Get(ctx)
			check.Equal(t, "whoever left", err, context.DeadlineExceeded)
		})
		synctest.Wait()
		all.Go(func() {
			_, err := kept.Get(ctx)
			check.Equal(t, "whoever left while waiting", err, context.DeadlineExceeded)
		})
		all.Go(func() {
			check.Equal(t, "whoever stayed", check.Must[int](t)(kept.Get(t.Context())), 2)
		})
		all.Wait()
	})
}
