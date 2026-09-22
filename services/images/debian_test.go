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

package images_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// netinst is a disc of Debian, on which the firmware is in two folders.
var netinst = map[string]string{
	".disk/info": `Debian GNU/Linux 13.8.0 "Trixie" - Official amd64 NETINST with firmware 20001121-09:46`, ".disk/base_installable": "",
	"dists/trixie/Release": "Codename: trixie\n", "pool/main/b/bash.deb": counted(5000),
	"pool/non-free-firmware/f/firmware-bnx2.deb": "for a network card", "firmware/firmware-bnx2.deb": "for a network card",
	"install.amd/vmlinuz": "a kernel", "install.amd/initrd.gz": "an initrd", "doc/manual/index.html": "how to install it", "md5sum.txt": "sums",
}

// besideNetinst is what the installer is told of a disc that is in no drive.
var besideNetinst = map[string]string{
	"preseed.cfg":           "d-i cdrom-detect/hybrid boolean true\nd-i auto-install/cloak_initrd_preseed boolean true\n",
	"var/lib/anna-install/": "", "var/lib/anna-install/queue": "apt-mirror-setup\napt-cdrom-setup\n", "cdrom/": "",
}

// kernel unpacks an archive the way that a kernel does. What has several names is known by its
// number, and has something in it only under the first. A file in a folder that is not there yet
// is lost.
func kernel(t testing.TB, raw []byte) map[string]string {
	t.Helper()
	const numbers = 6 + 13*8
	files, first := map[string]string{"var/lib/": ""}, map[int]string{}
	for at := 0; ; {
		if at+numbers > len(raw) || string(raw[at:at+6]) != "070701" {
			t.Fatalf("at %d of %d there is no file, and no end either", at, len(raw))
		}
		number := func(n int) int {
			return int(check.Must[uint64](t)(strconv.ParseUint(string(raw[at+6+n*8:at+14+n*8]), 16, 32)))
		}
		begins := at + numbers + number(11)
		name := strings.TrimSuffix(string(raw[at+numbers:begins]), "\x00")
		begins += -begins & 3
		body := string(raw[begins : begins+number(6)])
		if name == "TRAILER!!!" {
			check.Equal(t, "what comes after the end", len(raw)-begins, 0)
			delete(files, "var/lib/")
			return files
		}
		check.Equal(t, "the time of "+name+", which is no news", number(5), 946_684_800)
		if folder := path.Dir(name) + "/"; folder != "./" {
			_, there := files[folder]
			check.True(t, "there is a folder for "+name, there)
		}
		switch number(1) {
		case 0o040755:
			files[name+"/"] = ""
		case 0o100644:
			if one, there := first[number(0)]; there && number(4) > 1 {
				body = files[one]
			}
			first[number(0)], files[name] = name, body
		default:
			t.Fatalf("%s is neither a file nor a folder: %o", name, number(1))
		}
		at = begins + number(6)
		at += -at & 3
	}
}

func TestTheDiscOfDebianIsInMemory(t *testing.T) {
	t.Parallel()
	want := with(besideNetinst)
	for name, body := range withFolders(netinst) {
		if top, _, _ := strings.Cut(name, "/"); slices.Contains([]string{".disk", "dists", "pool", "firmware"}, top) {
			want["cdrom/"+name] = body
		}
	}
	for name, c := range map[string]struct {
		tree images.Tree
		kept int // how often the firmware is in it
	}{
		"off the disc":  {open(t, disc.ISO{RockRidge: true, Once: true}.Image(netinst)), 1},
		"of one folder": {openPath(t, unpacked(t, netinst)), 2},
	} {
		var out bytes.Buffer
		var told []images.Progress
		is := check.Must[images.Progress](t)(images.DiscInMemory(t.Context(), c.tree, &out, func(p images.Progress) { told = append(told, p) }))
		check.Equal(t, name, kernel(t, out.Bytes()), want)
		check.Equal(t, name+", the firmware", strings.Count(out.String(), "for a network card"), c.kept)
		bytes := int64(len(netinst[".disk/info"]) + len(netinst["dists/trixie/Release"]) + 5000 + 2*len("for a network card"))
		check.Equal(t, name+", how much it was", is, images.Progress{Files: 6, AllFiles: 6, Bytes: bytes, AllBytes: bytes})
		check.Equal(t, name+", what is told first", told[0], images.Progress{AllFiles: 6, AllBytes: bytes})
		check.Equal(t, name+", and last", told[len(told)-1], is)
		check.True(t, name+": it only goes on", slices.IsSortedFunc(told, func(a, b images.Progress) int { return int(a.Bytes - b.Bytes) }))
	}
}

func TestOnlyWhatLooksForADiscIsGivenOne(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"an image that fits on anything": {".disk/info": `Debian GNU/Linux 13 "Trixie"`, "linux": "k", "initrd.gz": "i"},
		"an image with no kernel":        {".disk/info": `Debian GNU/Linux 13 "Trixie"`, "live/vmlinuz": "k"},
		"another system":                 with(casper, ".disk/info", "Ubuntu-Server 24.04.5 LTS"),
	} {
		check.Equal(t, name, images.Detect(openPath(t, unpacked(t, files))).WantsDisc, false)
	}
}

// fading is a tree that is read twice, and has got worse by then.
type fading struct {
	images.Tree
	opened map[string]int
	then   func(string) (images.File, error)
}

func (f fading) Open(name string) (images.File, error) {
	if f.opened[name]++; f.opened[name] > 1 {
		return f.then(name)
	}
	return f.Tree.Open(name)
}

type unreadable struct{ images.File }

func (unreadable) Read([]byte) (int, error) { return 0, errGone }

func TestADiscThatCannotBeReadIsNotInMemory(t *testing.T) {
	t.Parallel()
	whole := disc.Linux.Image(netinst)
	tree := open(t, whole)
	stopped, stop := context.WithCancel(t.Context())
	stop()
	for _, c := range []struct {
		ctx  context.Context
		tree images.Tree
		why  string
	}{
		{t.Context(), open(t, whole[:len(whole)-6000]), "This image is not whole: it ends before pool/"},
		{t.Context(), fading{tree, map[string]int{}, func(string) (images.File, error) { return nil, errGone }}, "This image is broken: .disk/base_installable cannot be read."},
		{t.Context(), fading{tree, map[string]int{}, func(name string) (images.File, error) {
			file, err := tree.Open(name)
			return unreadable{file}, err
		}}, "This image is broken: .disk/base_installable cannot be read."},
		{t.Context(), list{{Name: "pool", Folder: true}, {Name: "large.deb", Size: 4 << 30}}, "pool/large.deb in this image has more than 4 GB, and no installer gets that into memory."},
		{stopped, tree, ""},
	} {
		is, err := images.DiscInMemory(c.ctx, c.tree, io.Discard, nil)
		if c.why == "" {
			check.True(t, "it does not begin when nobody wants it any more", errors.Is(err, context.Canceled))
			continue
		}
		check.Code(t, err, apierr.CodeInvalid)
		check.Contains(t, apierr.Message(err), c.why)
		check.Equal(t, "how much of it there is", is.Bytes, int64(0))
	}
}

// small is a disk with room for so many writes.
type small struct{ room int }

var errFull = errors.New("the disk is full")

func (s *small) Write(p []byte) (int, error) {
	if s.room--; s.room < 0 {
		return 0, errFull
	}
	return len(p), nil
}

func TestADiscThatThereIsNoRoomForIsAnError(t *testing.T) {
	t.Parallel()
	tree := open(t, disc.Linux.Image(netinst))
	fits := false
	for room := 0; !fits; room++ {
		_, err := images.DiscInMemory(t.Context(), tree, &small{room}, nil)
		if fits = err == nil; !fits {
			check.True(t, "with room for "+strconv.Itoa(room), errors.Is(err, errFull))
		}
		check.True(t, "it ends", room < 100)
	}
}
