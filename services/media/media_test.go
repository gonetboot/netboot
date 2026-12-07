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

package media_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/fetch"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// inTests lies over the catalogue, so that everything a test gets comes from its own mirror.
const inTests = `
families:
  - id: ipxe
    releases:
      - version: current
        label: Current build
        arches: [x86_64]
        mirror_url: MIRROR/ipxe
        sync_files:
          undionly.kpxe: undionly.kpxe
          snponly.efi: MIRROR/elsewhere/ipxeboot.tar.gz#ipxeboot/x86_64-sb/snponly.efi
          wimboot: MIRROR/elsewhere/wimboot
  - id: debian
    releases:
      - version: "13"
        label: 13 (Trixie)
        arches: [x86_64, aarch64]
        megabytes: {x86_64: 53}
        mirror_url: MIRROR/debian/{arch}
        sync_files: {boot/vmlinuz: linux, boot/initrd.gz: initrd.gz}
        variables: {suite: trixie}
  - id: ubuntu
    releases:
      - version: "24.04"
        label: 24.04 LTS (Noble Numbat)
        arches: [x86_64]
        memory: 10
        mirror_url: MIRROR/ubuntu.tar.gz
        sync_files: {boot/vmlinuz: "{arch}/linux", boot/initrd: "{arch}/initrd"}
      - version: "22.04"
        label: 22.04 LTS (Jammy Jellyfish)
        arches: [x86_64]
        eol: 2000-06-01
        mirror_url: MIRROR/whole.iso
  - id: opensuse
    releases:
      - version: "16.1"
        label: Leap 16.1
        arches: [x86_64]
        mirror_url: MIRROR/leap.iso
        sync_files: {boot/linux: "boot/{arch}/loader/linux", boot/initrd: "boot/{arch}/loader/initrd", LiveOS/squashfs.img: LiveOS/squashfs.img}
        shim: {x86_64: EFI/BOOT/bootx64.efi}
`

// What the mirror has of Debian. One is so large that what it is is known before all of it is
// there.
var (
	kernel = "the kernel of Debian"
	initrd = strings.Repeat("the initrd of Debian", 100)
)

// mirror is where everything comes from.
type mirror struct {
	*httptest.Server

	mu    sync.Mutex
	files map[string]string
	vague bool          // it does not say how large anything is
	cut   int           // it hangs up after so many bytes of a file, if that is set
	hold  chan struct{} // it goes on with the second half of a file once this is closed
	begun chan struct{} // which gets something when it stops for that
	asked []string
}

func newMirror(t *testing.T) *mirror {
	t.Helper()
	m := &mirror{files: map[string]string{
		"/ipxe/undionly.kpxe": "for a BIOS", "/elsewhere/wimboot": "for Windows",
		"/elsewhere/ipxeboot.tar.gz": archive(t, map[string]string{"ipxeboot/x86_64-sb/snponly.efi": "for UEFI", "ipxeboot/x86_64/snponly.efi": "another one"}),
		"/debian/amd64/linux":        kernel, "/debian/amd64/initrd.gz": initrd,
		"/debian/arm64/linux": "a kernel for Arm", "/debian/arm64/initrd.gz": "an initrd for Arm",
		"/ubuntu.tar.gz": archive(t, map[string]string{"./amd64/linux": "the kernel of Ubuntu", "./amd64/initrd": "the initrd of Ubuntu", "../../outside": "no"}),
		"/leap.iso": string(disc.Linux.Image(map[string]string{
			"boot/x86_64/loader/linux": "the kernel of Leap", "boot/x86_64/loader/initrd": "the initrd of Leap",
			"LiveOS/squashfs.img": "all of it", "EFI/BOOT/bootx64.efi": "the shim of Leap", "README": "nobody needs this",
		})),
	}}
	m.Server = httptest.NewServer(m)
	t.Cleanup(m.Close)
	return m
}

func (m *mirror) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	body, found := m.files[r.URL.Path]
	vague, cut, hold, begun := m.vague, m.cut, m.hold, m.begun
	m.asked = append(m.asked, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+r.Header.Get("Range")))
	m.mu.Unlock()
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if vague {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = http.NewResponseController(w).Flush() // so that no length can be said any more
		_, _ = io.WriteString(w, body)
		return
	}
	if r.Method == http.MethodGet {
		switch {
		case hold != nil:
			w = &pausing{ResponseWriter: w, left: len(body) / 2, then: func() {
				select {
				case begun <- struct{}{}:
				default:
				}
				select {
				case <-hold:
				case <-r.Context().Done():
				}
			}}
		case cut > 0:
			w = &pausing{ResponseWriter: w, left: cut, then: func() { panic(http.ErrAbortHandler) }}
		}
	}
	http.ServeContent(w, r, "", time.Date(2000, 11, 11, 8, 0, 0, 0, time.UTC), strings.NewReader(body))
}

// pausing does something once so many bytes of an answer are on their way.
type pausing struct {
	http.ResponseWriter
	left int
	then func()
}

func (p *pausing) Write(b []byte) (int, error) {
	if p.left < 0 || len(b) <= p.left {
		p.left -= len(b)
		return p.ResponseWriter.Write(b)
	}
	n, err := p.ResponseWriter.Write(b[:p.left])
	_ = http.NewResponseController(p.ResponseWriter).Flush()
	p.left = -1
	p.then()
	if err != nil {
		return n, err
	}
	more, err := p.ResponseWriter.Write(b[n:])
	return n + more, err
}

// change has the mirror be otherwise from now on, and forget what it was asked.
func (m *mirror) change(how func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = nil
	how()
}

func (m *mirror) requests() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.asked)
}

// holds has it stop in the middle of each file. halfway returns once it has, and goOn has it
// go on, and stop no more.
func (m *mirror) holds() (halfway, goOn func()) {
	hold, begun := make(chan struct{}), make(chan struct{}, 1)
	m.change(func() { m.hold, m.begun = hold, begun })
	return func() { <-begun }, func() {
		m.change(func() { m.hold = nil })
		close(hold)
	}
}

func archive(t *testing.T, files map[string]string) string {
	t.Helper()
	var all bytes.Buffer
	zipped := gzip.NewWriter(&all)
	out := tar.NewWriter(zipped)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		check.OK(t, out.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(files[name]))}))
		_, err := io.WriteString(out, files[name])
		check.OK(t, err)
	}
	check.OK(t, out.Close())
	check.OK(t, zipped.Close())
	return all.String()
}

// here is a server that has nothing yet.
type here struct {
	*media.Service

	t      *testing.T
	db     *gorm.DB
	data   string // its folder
	log    *logbook.Book
	mirror *mirror
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	h := &here{t: t, db: testsupport.OpenDB(t), data: t.TempDir(), log: &logbook.Book{}, mirror: newMirror(t)}
	check.OK(t, os.WriteFile(filepath.Join(h.data, "catalogue.yaml"), []byte(strings.ReplaceAll(inTests, "MIRROR", h.mirror.URL)), 0o600))
	h.reload()
	t.Cleanup(func() { h.stop() })
	return h
}

// reload starts the server once more, on the same database and the same folder.
func (h *here) reload() {
	h.t.Helper()
	log := slog.New(actor.Named(h.log.Keep(slog.NewTextHandler(io.Discard, nil))))
	machines := states.New(h.db)
	h.Service = media.New(media.Deps{
		DB: h.db, Log: log, Machines: machines, Fetch: fetch.New(true),
		Store:     check.Must[*media.Store](h.t)(media.OpenStore(h.data)),
		Catalogue: check.Must[*catalogue.Catalogue](h.t)(catalogue.Load(h.data, log)), NewestList: h.mirror.URL + "/newest.yaml",
		Entries:   entries.New(h.db, log, machines),
		Templates: templates.New(h.db, log, &library.Library{}),
	})
	h.Patience(10*time.Second, time.Millisecond)
	h.Store.Flush(func(string) error { return nil }) // A disk that others write to as well can take its time.
}

// runs has it run, and returns what stops it.
func (h *here) runs() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// stop ends whatever is on its way.
func (h *here) stop() { h.runs()() }

// as is somebody who does something here.
func (h *here) as(name string) context.Context {
	return actor.With(h.t.Context(), actor.Actor{User: name})
}

var debian = media.Want{System: "debian", Version: "13", Arch: models.ArchX8664, From: media.From{Source: models.MediaMirror}}

// got gets something, and returns once it is here, or has failed.
func (h *here) got(want media.Want) *media.System {
	h.t.Helper()
	return h.ended(check.Must[*media.System](h.t)(h.Add(h.as("alice"), want)).ID)
}

func (h *here) ended(id uint64) *media.System {
	h.t.Helper()
	h.Wait(id)
	return h.now(id)
}

func (h *here) now(id uint64) *media.System {
	h.t.Helper()
	return check.Must[*media.System](h.t)(h.Get(h.t.Context(), id))
}

// comes returns once so many bytes of a system have come.
func (h *here) comes(id uint64, bytes int64) *media.System {
	h.t.Helper()
	for {
		if now := h.now(id); now.Progress == nil || now.Progress.Came >= bytes {
			return now
		}
		time.Sleep(time.Millisecond)
	}
}

// waits returns once all of a system came, and it waits for these machines.
func (h *here) waits(id uint64, machines ...string) *media.System {
	h.t.Helper()
	for {
		now := h.now(id)
		if now.Progress == nil {
			h.t.Fatalf("%s waits for nobody: it is %s %s", now.Name, now.State, now.Reason)
		}
		if slices.Equal(now.Progress.WaitingFor, machines) {
			return now
		}
		time.Sleep(time.Millisecond)
	}
}

// installs has a machine be in the middle of installing what a boot entry boots, though it is set
// to another one by now. done is for when it is through with that.
func (h *here) installs(name string, entry uint64, changes ...func(*models.Install)) (done func()) {
	h.t.Helper()
	other := seed.Entry(h.t, h.db, "What "+name+" boots next")
	machine := seed.Machine(h.t, h.db, name, func(m *models.Machine) { m.BootEntryID = &other.ID })
	install := seed.Install(h.t, h.db, machine, &models.BootEntry{ID: entry, Name: "Something"}, changes...)
	return func() {
		h.t.Helper()
		check.OK(h.t, h.db.Model(install).Update("outcome", models.OutcomeFinished).Error)
	}
}

// is checks how a system is, and why.
func (h *here) is(s *media.System, state models.MediaState, reason string) {
	h.t.Helper()
	check.Equal(h.t, "how "+s.Name+" is", []string{string(s.State), s.Reason}, []string{string(state), reason})
}

// files is everything that machines can fetch, and onItsWay all that is not here yet.
func (h *here) files() map[string]string    { return below(h.t, filepath.Join(h.data, "media")) }
func (h *here) onItsWay() map[string]string { return below(h.t, filepath.Join(h.data, "incoming")) }

// incoming is where one of these is.
func (h *here) incoming(id uint64) string {
	return filepath.Join(h.data, "incoming", strconv.FormatUint(id, 10))
}

// entry is a boot entry as it was made.
func (h *here) entry(id *uint64) models.BootEntry {
	h.t.Helper()
	check.True(h.t, "there is a boot entry", id != nil)
	var e models.BootEntry
	if id != nil {
		check.OK(h.t, h.db.Preload("Template").Take(&e, *id).Error)
	}
	return e
}

func (h *here) entries() []string {
	h.t.Helper()
	names := []string{}
	check.OK(h.t, h.db.Model(&models.BootEntry{}).Order("id").Pluck("name", &names).Error)
	return names
}

// said is what the log has, the first line first.
func (h *here) said() []string {
	var said []string
	lines, _ := h.log.Lines(logbook.Look{Limit: 100})
	for _, line := range slices.Backward(lines) {
		said = append(said, strings.TrimSpace(line.Message+" "+line.Details))
	}
	return said
}
