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
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/fetch"
)

// Body is an image while somebody uploads it. A read of it that takes too long can be ended.
type Body interface {
	io.Reader
	SetReadDeadline(at time.Time) error
	// StillMay is why whoever sends it may not do that any more, if that is so.
	StillMay(ctx context.Context) error
}

// upload is one that has begun, and where whoever sends it hears what became of it.
type upload struct {
	body Body
	size int64
	done chan error
}

// Receive takes the image of a system that was added as one that somebody uploads. It returns
// once all of that is here. What is still to do then is done without them.
func (s *Service) Receive(ctx context.Context, id uint64, size int64, body Body) error {
	j := s.allJobs()[id]
	if j == nil || j.uploads == nil || !j.taken.CompareAndSwap(false, true) {
		return apierr.Conflict("This server does not wait for this image. Say first which system it is of.")
	}
	u := upload{body, size, make(chan error, 1)}
	j.uploads <- u
	select {
	case err := <-u.done:
		return err
	case <-j.ended:
	}
	select {
	case err := <-u.done: // Both can have come at once.
		return err
	default:
		return apierr.Conflict("This image came too late, or nobody wants it any more.")
	}
}

// receive writes an image to a file while it is uploaded.
func (s *Service) receive(j *job, to string) error {
	if j.uploads == nil {
		// This goes on after a stop. If the image was all here, nobody has to send it again.
		if info, err := os.Stat(to); err == nil && info.Size() == j.media.All {
			return nil
		}
		return apierr.Unavailable("This server was stopped while the image was uploaded.")
	}
	select {
	case <-j.ctx.Done():
		return context.Cause(j.ctx)
	case <-time.After(s.silence):
		return apierr.Unavailable("Nothing of the image has come. A proxy in front of this server has to pass it on as it comes, and not only at the end.")
	case u := <-j.uploads:
		err := s.take(j, u, to)
		u.done <- err // They have done all that they can, and need not wait for the disk.
		if err != nil {
			return err
		}
		return s.Store.flush(filepath.Dir(to)) // If the power fails now, nobody has to send it again.
	}
}

func (s *Service) take(j *job, u upload, to string) error {
	if u.size != j.media.All {
		return apierr.Invalid("This is not the image that was announced: it has %s, and not %s.", amount(u.size), amount(j.media.All))
	}
	ctx, tell, stop := s.watch(j, j.tell, j.unpacks())
	defer stop(nil)
	// A read waits for whoever sends, and does not see that nobody wants it any more.
	defer context.AfterFunc(ctx, func() { _ = u.body.SetReadDeadline(time.Now()) })()

	if err := fetch.Forget(to); err != nil {
		return err
	}
	tell(0, u.size)
	from := &patient{ctx, u.body, s.silence, u.size, func() error { return s.insist(j, u.body.StillMay) }}
	return because(ctx, write(ctx, to, from, func(here int64) { tell(here, u.size) }))
}

// patient reads what somebody sends, for as long as something comes.
//
// That can be hours, in which they may have been stopped. They are asked about once more before
// the end of it is passed on, because a file that is whole is taken, after a stop as well.
type patient struct {
	ctx      context.Context
	body     Body
	silence  time.Duration
	left     int64 // to come
	stillMay func() error
}

func (p *patient) Read(buffer []byte) (int, error) {
	_ = p.body.SetReadDeadline(time.Now().Add(p.silence)) // Where nobody can say this, whoever sends has to hang up.
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.body.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		return n, apierr.Unavailable("The upload broke off.").Because(err)
	}
	if p.left -= int64(n); n > 0 && p.left <= 0 {
		if refused := p.stillMay(); refused != nil {
			return 0, refused
		}
	}
	return n, err
}

// write writes to a new file whatever a reader has, and tells how much that is so far.
func write(ctx context.Context, to string, from io.Reader, tell func(here int64)) (err error) {
	file, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640) //nolint:gosec // a folder of the store
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	buffer := make([]byte, 1<<18)
	for here := int64(0); ; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := from.Read(buffer)
		if _, err := file.Write(buffer[:n]); err != nil {
			return err
		}
		here += int64(n)
		tell(here)
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
