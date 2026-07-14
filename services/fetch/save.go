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

package fetch

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gonetboot/netboot/apierr"
)

// worthIt is how much has to come over a connection that breaks off for the rest to be
// fetched at once. A server that ends every connection at some size is then no trouble, and
// one that is gone is not asked for ever.
const worthIt = 1 << 20

// Save fetches a file to a path, and tells how much of it is there, and of how much, as it
// comes. Whoever is told must not take long.
//
// What an earlier time left at that path counts, if the other side still has the same file.
func (c *Client) Save(ctx context.Context, address, path string, tell func(here, all int64)) error {
	for {
		before := sizeOf(path)
		err := c.save(ctx, address, path, tell)
		if !errors.Is(err, errBroke) || sizeOf(path)-before < worthIt {
			return err
		}
	}
}

func (c *Client) save(ctx context.Context, address, path string, tell func(here, all int64)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	had := read(path)
	if had.Address != address {
		had = left{}
	}
	response, err := c.ask(ctx, http.MethodGet, address, had.conditions())
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	body := bufio.NewReaderSize(patient{response.Body, c.silence, func() { cancel(silent(response)) }}, 1<<18)

	switch {
	case had.whole() && response.StatusCode == http.StatusNotModified:
		tell(had.here, had.here)
		return nil
	case had.goesOnWith(response):
	case response.StatusCode == http.StatusOK:
		if err := whyNoFile(response, body); err != nil {
			return err
		}
		// The note comes after what it is not about is gone, whenever this is cut short.
		if err := Forget(path); err != nil {
			return err
		}
		had = left{Address: address, Tag: tagOf(response.Header), Bytes: max(response.ContentLength, 0)}
		if err := had.write(path); err != nil {
			return err
		}
	case had.here > 0 && (response.StatusCode == http.StatusPartialContent || response.StatusCode == http.StatusRequestedRangeNotSatisfiable):
		// It has less than there is here already, or sends another part than it was asked for.
		if err := Forget(path); err != nil {
			return err
		}
		return c.save(ctx, address, path, tell)
	default:
		return refusal(response)
	}

	tell(had.here, had.Bytes)
	if err := had.rest(ctx, body, path, tell); err != nil {
		return err
	}
	return had.write(path)
}

// left is what is there of a file, and a note beside it of what it is a part of.
type left struct {
	Address string `json:"address"`
	// Tag is something that changes when the file does. Without one nobody can tell.
	Tag   string `json:"tag"`
	Bytes int64  `json:"bytes"` // of the whole file, or 0 as long as nobody has said

	here int64
}

func noteOf(path string) string { return path + ".from" }

// read is what an earlier time left at a path. A note that makes no sense is as good as none.
func read(path string) left {
	var l left
	text, err := os.ReadFile(noteOf(path)) //nolint:gosec // whoever calls this says where
	if err != nil || json.Unmarshal(text, &l) != nil {
		return left{}
	}
	l.here = sizeOf(path)
	return l
}

func (l left) write(path string) error {
	text, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return os.WriteFile(noteOf(path), text, 0o640) //nolint:gosec // it says nothing that is secret
}

func (l left) whole() bool { return l.here > 0 && l.here == l.Bytes }

// conditions has the other side send only what is not here, and only if it still has the file
// that this is a part of.
func (l left) conditions() map[string]string {
	switch {
	case l.here == 0 || l.Tag == "":
		return nil
	case l.whole() && isETag(l.Tag):
		return map[string]string{"If-None-Match": l.Tag}
	case l.whole():
		return map[string]string{"If-Modified-Since": l.Tag}
	default:
		return map[string]string{"If-Range": l.Tag, "Range": fmt.Sprintf("bytes=%d-", l.here)}
	}
}

// goesOnWith reports whether an answer goes on from what is here, and keeps how large it says
// that the whole file is.
func (l *left) goesOnWith(response *http.Response) bool {
	var from, to, all int64
	n, err := fmt.Sscanf(response.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &all)
	if response.StatusCode != http.StatusPartialContent || err != nil || n != 3 || from != l.here || (l.Bytes != 0 && all != l.Bytes) {
		return false
	}
	l.Bytes = all
	return true
}

// rest writes down what comes. The size of the file is known at its end at the latest. If it was
// known before and this is not all of it, there is more to ask for: an answer may have less than
// was asked for.
func (l *left) rest(ctx context.Context, body io.Reader, path string, tell func(here, all int64)) (err error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o640) //nolint:gosec // whoever calls this says where
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if err := file.Truncate(l.here); err != nil {
		return err
	}
	if _, err := file.Seek(l.here, io.SeekStart); err != nil {
		return err
	}
	buffer := make([]byte, 1<<18)
	for {
		n, readErr := body.Read(buffer)
		if _, err := file.Write(buffer[:n]); err != nil {
			return err
		}
		l.here += int64(n)
		tell(l.here, l.Bytes)
		if errors.Is(readErr, io.EOF) {
			if l.Bytes != 0 && l.here != l.Bytes {
				return broke(ctx, io.ErrUnexpectedEOF)
			}
			l.Bytes = l.here
			return file.Sync() // Whoever finds all of it here takes it as it is, also after a power cut.
		}
		if readErr != nil {
			return broke(ctx, readErr)
		}
	}
}

// Whole reports whether all of the file at an address is at a path already, where Save has put it.
func Whole(address, path string) bool {
	had := read(path)
	return had.Address == address && had.whole()
}

// Forget deletes what Save has left at a path.
func Forget(path string) error {
	for _, name := range []string{path, noteOf(path)} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func sizeOf(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// tagOf is when a file was last changed, on which all mirrors of it agree. Each has an ETag of
// its own for it, and an address may lead to another mirror the next time.
func tagOf(h http.Header) string {
	if at := h.Get("Last-Modified"); at != "" {
		return at
	}
	if tag := h.Get("ETag"); isETag(tag) {
		return tag
	}
	return ""
}

// isETag tells an ETag that stands for every byte of a file from a time, and from an ETag that
// says it does not.
func isETag(tag string) bool { return strings.HasPrefix(tag, `"`) }

// patient is a body that ends the request when nothing has come of it for too long.
type patient struct {
	io.Reader

	limit time.Duration
	end   func()
}

func (p patient) Read(buffer []byte) (int, error) {
	defer time.AfterFunc(p.limit, p.end).Stop()
	return p.Reader.Read(buffer)
}

// whyNoFile is what is wrong with an answer that says it is the file, and is not. Many a
// server has a page for everything, also for what it does not have.
func whyNoFile(response *http.Response, body *bufio.Reader) error {
	host := response.Request.URL.Hostname()
	begins, err := body.Peek(512) // which is all that says what something is
	if len(begins) == 0 {
		if !errors.Is(err, io.EOF) {
			return broke(response.Request.Context(), err)
		}
		return apierr.Unavailable("%s sent an empty file.", host)
	}
	for _, kind := range []string{response.Header.Get("Content-Type"), http.DetectContentType(begins)} {
		if strings.HasPrefix(strings.ToLower(kind), "text/html") {
			return apierr.Unavailable("%s sent a web page, and not the file.", host)
		}
	}
	return nil
}
