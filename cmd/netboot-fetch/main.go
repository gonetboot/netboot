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

// Command netboot-fetch is what Windows PE does not have. It comes with diskpart, DISM and
// bcdboot, which is all that installing Windows takes, and with nothing that fetches a file
// over HTTP. Without this the files would have to be on a Windows share, which is a second
// server to set up, and one that no other system here needs. Nor does it come with anything that
// says what a machine was started from.
//
//	netboot-fetch get URL FILE
//	netboot-fetch post URL
//	netboot-fetch unpack ARCHIVE FOLDER
//	netboot-fetch network-first [ENTRY]
//
// It exits with 2 when there is nothing at that address, so that a script can try another,
// and with 1 when it has given up.
package main

import (
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	done = iota
	failed
	missing
)

var errMissing = errors.New("there is nothing at that address")

func main() { os.Exit(tool().run(os.Args[1:])) }

// fetcher goes on trying: Windows PE takes a while to have a network, and five gigabytes take
// long enough for the server to be started anew in between.
type fetcher struct {
	out      io.Writer
	client   *http.Client
	attempts int
	pause    time.Duration // before each attempt but the first
	silence  time.Duration // for which nothing may come before a connection is given up
}

func tool() *fetcher {
	dialer := net.Dialer{Timeout: 30 * time.Second}
	return &fetcher{
		out:      os.Stdout,
		client:   &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext, DisableCompression: true}},
		attempts: 40,
		pause:    5 * time.Second,
		silence:  2 * time.Minute,
	}
}

func (f *fetcher) run(args []string) int {
	var try func() error
	attempts := f.attempts
	switch {
	case len(args) == 3 && args[0] == "get":
		file := &download{fetcher: f, from: args[1], to: args[2]}
		try = file.get
	case len(args) == 2 && args[0] == "post":
		try = func() error { return f.post(args[1]) }
	case len(args) == 3 && args[0] == "unpack":
		try = func() error { return unpack(args[1], args[2]) }
		attempts = 1 // It will be no better the next time.
	case (len(args) == 1 || len(args) == 2) && args[0] == "network-first":
		try = func() error {
			uefi, err := ofThisMachine()
			if err != nil {
				return err
			}
			first, err := networkFirst(uefi, args[1:]...)
			if err == nil {
				f.say("first: %s", first)
			}
			return err
		}
		attempts = 1
	default:
		f.say("netboot-fetch get URL FILE | netboot-fetch post URL | netboot-fetch unpack ARCHIVE FOLDER | netboot-fetch network-first [ENTRY]")
		return failed
	}

	err, said := try(), ""
	for n := 1; n < attempts && mayPass(err); n++ {
		// Once, or it pushes off the screen what somebody has come to read there.
		if why := sentence(err); why != said {
			f.say("netboot-fetch: %s Trying again every %s.", why, f.pause)
			said = why
		}
		time.Sleep(f.pause)
		err = try()
	}
	if err == nil {
		return done
	}
	f.say("netboot-fetch: %s", sentence(err))
	if errors.Is(err, errMissing) {
		return missing
	}
	return failed
}

// mayPass reports whether something can be better the next time. A disk that is full is not.
func mayPass(err error) bool {
	_, ofAFile := errors.AsType[*fs.PathError](err)
	return err != nil && !ofAFile && !errors.Is(err, errMissing)
}

func (f *fetcher) say(format string, args ...any) { _, _ = fmt.Fprintf(f.out, format+"\n", args...) }

// sentence is what is wrong with one full stop after it, which some of what Windows says has.
func sentence(err error) string { return strings.TrimSuffix(err.Error(), ".") + "." }

// ask sends a request and has the answer read. It is given up when nothing has come for too
// long, so whoever reads calls alive each time that something has.
func (f *fetcher) ask(method, address string, header http.Header, read func(answer *http.Response, alive func()) error) error {
	ctx, giveUp := context.WithCancelCause(context.Background())
	defer giveUp(nil)
	watch := time.AfterFunc(f.silence, func() { giveUp(fmt.Errorf("nothing has come for %s", f.silence)) })
	defer watch.Stop()

	request, err := http.NewRequestWithContext(ctx, method, address, http.NoBody) //nolint:gosec // it is there to ask what it is told to
	if err != nil {
		return err
	}
	request.Header = header
	request.Header.Set("User-Agent", "netboot-fetch") // The log of the server goes by it.
	answer, err := f.client.Do(request)               //nolint:gosec // as above
	if err == nil {
		err = read(answer, func() { watch.Reset(f.silence) })
		_ = answer.Body.Close()
	} else if about, is := errors.AsType[*url.Error](err); is {
		err = about.Err // without the address, which has in it what this machine is let in by
	}
	return cmp.Or(context.Cause(ctx), err)
}

func unwanted(answer *http.Response) error {
	if answer.StatusCode == http.StatusNotFound {
		return errMissing
	}
	return fmt.Errorf("the server answered %s", answer.Status)
}

func (f *fetcher) post(address string) error {
	return f.ask(http.MethodPost, address, http.Header{}, func(answer *http.Response, _ func()) error {
		if answer.StatusCode/100 != 2 {
			return unwanted(answer)
		}
		return nil
	})
}

// download is a file on its way. What has come stays when it breaks off, and only the rest is
// asked for, as long as the server still has the same file.
type download struct {
	*fetcher
	from, to string

	have int64
	mark string // what the server tells this version of the file by
}

func (d *download) get() error {
	header := http.Header{}
	if d.have > 0 && d.mark != "" {
		header.Set("Range", fmt.Sprintf("bytes=%d-", d.have))
		header.Set("If-Range", d.mark)
	}
	return d.ask(http.MethodGet, d.from, header, func(answer *http.Response, alive func()) error {
		switch answer.StatusCode {
		case http.StatusOK:
			d.have = 0 // All of it comes, whatever was asked for.
		case http.StatusPartialContent:
		case http.StatusRequestedRangeNotSatisfiable:
			return nil // It is the same file, and nothing of it is missing.
		default:
			return unwanted(answer)
		}
		d.mark = cmp.Or(answer.Header.Get("ETag"), answer.Header.Get("Last-Modified"))
		return d.write(answer, alive)
	})
}

// write adds what comes to what is here, and says now and then how much that is.
func (d *download) write(answer *http.Response, alive func()) error {
	file, err := os.OpenFile(d.to, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = file.Truncate(d.have)
	total, said := d.have+answer.ContentLength, d.have
	buffer := make([]byte, 1<<20)
	for err == nil {
		n, came := answer.Body.Read(buffer)
		if n > 0 {
			alive()
			_, err = file.WriteAt(buffer[:n], d.have)
			d.have += int64(n)
		}
		if answer.ContentLength > 0 && said < total && (d.have == total || d.have-said > total/20) {
			said = d.have
			d.say("netboot-fetch: %s: %d%%", filepath.Base(d.to), d.have*100/total)
		}
		err = cmp.Or(err, came)
	}
	if err = cmp.Or(file.Close(), err); errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// unpack puts what is in an archive into a folder. What is there already stays as it is, because
// Windows PE lets nobody change its own files, and those are the same. To the archive as a tree of
// files, which this goes through, nothing belongs whose name would lead out of the folder.
func unpack(archive, folder string) error {
	from, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	return fs.WalkDir(from, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := filepath.Join(folder, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.MkdirAll(to, 0o750) //nolint:gosec // as above
		}
		data, err := fs.ReadFile(from, name)
		if err != nil {
			return err
		}
		file, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // as above
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		return errors.Join(err, file.Close())
	})
}
