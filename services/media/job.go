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

package media

import (
	"context"
	"errors"
	"maps"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
)

// What ends a job that nothing went wrong with.
var (
	errStopping = errors.New("this server stops")
	errGivenUp  = errors.New("nobody wants it any more")
)

// job is getting one system.
type job struct {
	media models.Media
	entry uint64 // the boot entry that it has made. Whoever waited for its end may read this.

	ctx    context.Context
	cancel context.CancelCauseFunc
	ended  chan struct{}

	uploads chan upload // where an image comes in that somebody uploads, and nil for all else
	taken   atomic.Bool // somebody has begun to

	mu        sync.Mutex // for the rest
	came, all int64
	unpacking *Progress
	pace      pace
	waits     []string
}

func (j *job) from() models.MediaSource { return j.media.Coming().Source }

// unpacks reports whether files are taken out of what comes. Of what is in no catalogue nobody
// knows that sooner.
func (j *job) unpacks() bool { return j.media.System != catalogue.Other }

// tell says how much has come, and of how much.
func (j *job) tell(came, all int64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.came, j.all = came, all
	j.pace.add(time.Now(), came)
}

// unpack says the same of what is taken out of an image.
func (j *job) unpack(came, all int64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.unpacking == nil {
		j.pace = pace{}
	}
	j.unpacking = &Progress{Came: came, All: all, Unpacking: true}
	j.pace.add(time.Now(), came)
}

// waitFor says which machines have to be done first, once all of it came.
func (j *job) waitFor(machines []string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.waits = machines
}

func (j *job) progress() *Progress {
	j.mu.Lock()
	defer j.mu.Unlock()
	p := Progress{Came: j.came, All: j.all}
	if j.unpacking != nil {
		p = *j.unpacking
	}
	p.Left = j.pace.left(time.Now(), p.Came, p.All)
	p.WaitingFor = j.waits
	return &p
}

// newJob is for a system that somebody asked for, and goes on when they have their answer. In
// the log it is theirs.
func newJob(ctx context.Context, row models.Media) *job {
	j := &job{media: row, all: row.All, ended: make(chan struct{})}
	j.ctx, j.cancel = context.WithCancelCause(context.WithoutCancel(ctx))
	return j
}

// start has it come.
func (s *Service) start(j *job) *job {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return j // It comes when the server is there again, because its row says that it is to.
	}
	s.jobs[j.media.ID] = j
	s.running.Go(func() {
		defer close(j.ended)
		s.work(j)
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.jobs, j.media.ID)
	})
	return j
}

func (s *Service) allJobs() map[uint64]*job {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.jobs)
}

// end stops getting one, and waits until nothing is done for it any more. It is nil when
// nothing was.
func (s *Service) end(id uint64, why error) *job {
	j := s.allJobs()[id]
	if j != nil {
		j.cancel(why)
		<-j.ended
	}
	return j
}

func (s *Service) work(j *job) {
	defer j.cancel(nil)
	err := s.get(j)
	switch {
	case err == nil:
		s.Log.InfoContext(j.ctx, "a system is here", "system", j.media.Name)
	case j.ctx.Err() != nil:
		// Whoever has given it up does the rest. After a stop it goes on with the next start,
		// because its row still says that it is on its way.
		s.Log.InfoContext(j.ctx, "a system was stopped from coming", "system", j.media.Name, "why", context.Cause(j.ctx))
	default:
		s.Log.WarnContext(j.ctx, "a system did not get here", "system", j.media.Name, "error", err)
		s.fail(j, err)
	}
}

// fail keeps why a system did not get here, and as much of it as can be of use the next time.
func (s *Service) fail(j *job, why error) {
	err := os.RemoveAll(s.Store.onItsWay(j.media.ID, made))
	if !keeps(j.from()) {
		err = s.Store.forget(j.media.ID)
	}
	if err != nil {
		s.Log.WarnContext(j.ctx, "what came of a system could not be deleted", "system", j.media.Name, "error", err)
	}
	_ = s.insist(j, func(ctx context.Context) error {
		return s.DB.WithContext(ctx).Model(&models.Media{ID: j.media.ID}).
			Select("state", "reason", "came", "all_bytes", "ended_at").
			Updates(models.Media{State: models.MediaFailed, Reason: reason(why), Came: j.came, All: j.all, EndedAt: new(db.Now())}).Error
	})
}

// reason is what somebody is told of what went wrong. What they can do nothing about is in the
// log.
func reason(err error) string {
	switch code := apierr.CodeOf(err); {
	case isFull(err):
		return full().Message
	case code == apierr.CodeUnauthorized, code == apierr.CodeForbidden, code == apierr.CodePasswordChange:
		// That was for whoever sent it, and what a system says of itself is for everybody.
		return "Whoever uploaded this image may not do that any more, so it was not taken."
	case code != "":
		return apierr.Message(err)
	default:
		return "Something went wrong on this server. Its log says what."
	}
}

// insist asks the database for something, or to keep it, again and again for as long as it cannot.
// What came in an hour is not to be lost because the database was away for a minute.
func (s *Service) insist(j *job, ask func(ctx context.Context) error) error {
	for {
		err := ask(context.WithoutCancel(j.ctx))
		if err == nil || apierr.CodeOf(err) != "" {
			return err
		}
		s.Log.WarnContext(j.ctx, "the database did not answer for a system that is on its way, and is asked again", "system", j.media.Name, "error", err)
		select {
		case <-j.ctx.Done():
			return context.Cause(j.ctx)
		case <-time.After(s.pause):
		}
	}
}

// Run goes on with what was on its way when the server stopped, and has all of it stop when
// ctx is done. It waits until nothing is written any more.
func (s *Service) Run(ctx context.Context) {
	for !s.goOn(ctx) && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-time.After(s.pause):
		}
	}
	<-ctx.Done()
	s.mu.Lock()
	s.stopping = true
	for _, j := range s.jobs {
		j.cancel(errStopping)
	}
	s.mu.Unlock()
	s.running.Wait()
}

// goOn has everything come that a row says is on its way, and deletes what came of anything
// that nobody waits for. It reports whether the database could say what that is.
func (s *Service) goOn(ctx context.Context) bool {
	s.changing.Lock()
	defer s.changing.Unlock()
	var rows []models.Media
	if err := s.DB.WithContext(ctx).Find(&rows).Error; err != nil {
		s.Log.WarnContext(ctx, "the database did not say which systems were on their way, and is asked again", "error", err)
		return false
	}
	jobs := s.allJobs()
	var wanted []uint64
	var wrong error
	for _, row := range rows {
		if row.Here() && !s.Store.has(row.Slug) {
			// Power can fail just while one folder takes the place of another.
			wrong = errors.Join(wrong, s.Store.restore(row.ID, row.Slug))
		}
		if row.State == models.MediaReady {
			continue
		}
		wanted = append(wanted, row.ID)
		if row.State == models.MediaComing && jobs[row.ID] == nil {
			s.start(newJob(ctx, row))
		}
	}
	if err := errors.Join(wrong, s.Store.sweep(wanted)); err != nil {
		s.Log.WarnContext(ctx, "the folder of what is on its way could not be tidied up", "error", err)
	}
	return true
}
