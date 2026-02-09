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
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

func TestUnpackingLeavesOrdinaryFiles(t *testing.T) {
	t.Parallel()
	var all images.Progress
	for name, body := range sample {
		if !strings.HasSuffix(name, "/") {
			all.Files++
			all.Bytes += int64(len(body))
		}
	}
	all.AllFiles, all.AllBytes = all.Files, all.Bytes
	for name, tree := range trees(t, sample) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			to := filepath.Join(t.TempDir(), "made", "for it")
			is, err := images.Unpack(t.Context(), tree, to, nil)
			check.OK(t, err)
			out := openPath(t, to)
			check.Equal(t, "what is there", everything(t, out), withFolders(sample))
			check.Equal(t, "how much it was", is, all)
		})
	}
}

func TestWhatWasUnpackedIsTheSameSystem(t *testing.T) {
	t.Parallel()
	for name, image := range map[string][]byte{
		"Linux":   disc.Linux.Image(with(install, ".disk/info", `Debian GNU/Linux 13.8.0 "Trixie" - Official amd64 NETINST`)),
		"Windows": disc.Windows.Image(windows(disc.WindowsServer)),
	} {
		tree, to := open(t, image), t.TempDir()
		check.Must[images.Progress](t)(images.Unpack(t.Context(), tree, to, nil))
		out := openPath(t, to)
		check.Equal(t, name, images.Detect(out), images.Detect(tree))
		check.Equal(t, name+" can install", editionsOf(t, out), editionsOf(t, tree))
	}
}

func editionsOf(t testing.TB, tree images.Tree) []images.Edition {
	t.Helper()
	return check.Must[[]images.Edition](t)(images.Editions(tree))
}

func TestUnpackingSaysHowFarItIs(t *testing.T) {
	t.Parallel()
	tree := open(t, disc.Linux.Image(map[string]string{"a": counted(5 << 20), "b": "hello", "c/": ""}))
	var told []images.Progress
	check.Must[images.Progress](t)(images.Unpack(t.Context(), tree, t.TempDir(), func(p images.Progress) { told = append(told, p) }))

	check.Equal(t, "at first", told[0], images.Progress{AllFiles: 2, AllBytes: 5<<20 + 5})
	check.Equal(t, "at last", told[len(told)-1], images.Progress{Files: 2, AllFiles: 2, Bytes: 5<<20 + 5, AllBytes: 5<<20 + 5})
	check.True(t, "it says something while a large file is written", slices.Contains(told, images.Progress{AllFiles: 2, Bytes: 3 << 20, AllBytes: 5<<20 + 5}))
	check.True(t, "it only goes on", slices.IsSortedFunc(told, func(a, b images.Progress) int { return int(a.Bytes - b.Bytes) }))
}

func TestUnpackingCanBeStopped(t *testing.T) {
	t.Parallel()
	tree := open(t, disc.Linux.Image(map[string]string{"a": counted(5 << 20), "b": "hello"}))
	ctx, stop := context.WithCancel(t.Context())
	to := t.TempDir()
	is, err := images.Unpack(ctx, tree, to, func(p images.Progress) {
		if p.Bytes >= 2<<20 {
			stop()
		}
	})
	check.Equal(t, "what it says, which is nothing about the image", err.Error(), "context canceled")
	check.Equal(t, "it stopped in the middle of a file", is.Bytes, int64(2<<20))
	check.Equal(t, "what is there", len(check.Must[[]os.DirEntry](t)(os.ReadDir(to))), 1)

	to = filepath.Join(t.TempDir(), "to")
	_, err = images.Unpack(ctx, tree, to, nil)
	check.True(t, "it does not begin after that", errors.Is(err, context.Canceled))
	_, err = os.Stat(to)
	check.True(t, "nothing was written", errors.Is(err, fs.ErrNotExist))
}

func TestUnpackingWritesNothingOutside(t *testing.T) {
	t.Parallel()
	files := map[string]string{"XX%canary": "written over", "good": "good"}
	links := map[string]string{"up": "..", "good folder": "../.."}
	for name, image := range map[string][]byte{
		"Rock Ridge": disc.ISO{RockRidge: true, Links: links}.Image(files), "UDF": disc.UDF{Links: links}.Image(files),
	} {
		in := unpacked(t, map[string]string{"canary": "untouched"})
		check.Must[images.Progress](t)(images.Unpack(t.Context(), open(t, changed(t, image, "XX%", "../")), filepath.Join(in, "to"), nil))
		check.Equal(t, name, everything(t, openPath(t, in)), map[string]string{"canary": "untouched", "to/": "", "to/good": "good"})
	}
}

func TestAnImageThatIsNotWholeIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	t.Parallel()
	files := map[string]string{"first": "hello", "last": counted(100_000)}
	for name, image := range map[string][]byte{"ISO 9660": disc.Linux.Image(files), "UDF": disc.Windows.Image(files)} {
		to := filepath.Join(t.TempDir(), "to")
		_, err := images.Unpack(t.Context(), open(t, image[:len(image)-4096]), to, nil)
		check.Equal(t, name, apierr.Message(err), "This image is not whole: it ends before last does.")
		_, err = os.Stat(to)
		check.True(t, name+": nothing was written", errors.Is(err, fs.ErrNotExist))
	}
}

// list is a tree that says that this is in each of its folders, down to the third.
type list []images.Entry

func (l list) List(folder string) ([]images.Entry, error) {
	if strings.Count(folder, "/") > 1 {
		return nil, nil
	}
	return l, nil
}
func (l list) Open(name string) (images.File, error) {
	if name == "broken" {
		return nil, errors.New("this cannot be read")
	}
	return huge{}, nil
}
func (l list) Close() error { return nil }

func TestAnImageWithoutAnEndIsRefused(t *testing.T) {
	t.Parallel()
	many := make(list, 1000)
	for n := range many {
		many[n] = images.Entry{Name: strconv.Itoa(n), Folder: true}
	}
	loop := map[string]string{"file": "hello"}
	for _, c := range []struct {
		tree images.Tree
		why  string
	}{
		{open(t, disc.ISO{RockRidge: true, Loop: "again"}.Image(loop)), "This image has folders in folders without an end"},
		{open(t, disc.UDF{Loop: "again"}.Image(loop)), "This image has folders in folders without an end"},
		{many, "There are more files in this than in any real image."},
		{list{{Name: "large", Size: 1<<63 - 1}}, "There is more than 64 GB in this"},
		{list{{Name: "a", Size: 1}, {Name: "more than can be counted", Size: 1<<63 - 1}}, "There is more than 64 GB in this"},
		{list{{Name: "broken"}}, "This image is broken: broken cannot be read."},
	} {
		to := filepath.Join(t.TempDir(), "to")
		_, err := images.Unpack(t.Context(), c.tree, to, nil)
		check.Code(t, err, apierr.CodeInvalid)
		check.Contains(t, apierr.Message(err), c.why)
		_, err = os.Stat(to)
		check.True(t, c.why+": nothing was written", errors.Is(err, fs.ErrNotExist))
	}
}

func TestFoldersMayBeInFoldersUpToAPoint(t *testing.T) {
	t.Parallel()
	for deep, fine := range map[int]bool{32: true, 33: false} {
		tree := openPath(t, unpacked(t, map[string]string{strings.Repeat("a/", deep) + "file": "hello"}))
		_, err := images.Unpack(t.Context(), tree, t.TempDir(), nil)
		check.Equal(t, strconv.Itoa(deep)+" of them", err == nil, fine)
	}
}

func TestABrokenFolderIsNotLeftOut(t *testing.T) {
	t.Parallel()
	image := disc.Windows.Image(map[string]string{"a/file": "hello", "z": "z"})
	image[aboutFile(0)] = 9
	_, err := images.Unpack(t.Context(), open(t, image), t.TempDir(), nil)
	check.Equal(t, "what it says", apierr.Message(err), "This image is broken: a cannot be read.")
	image[aboutFile(-1)] = 9
	_, err = images.Unpack(t.Context(), open(t, image), t.TempDir(), nil)
	check.Equal(t, "what it says of the top", apierr.Message(err), "This image is broken: the list of its files cannot be read.")
}

func TestOfTwoNamesThatAreOneOnTheDiskTheFirstIsWritten(t *testing.T) {
	t.Parallel()
	to := t.TempDir()
	tree := open(t, disc.Linux.Image(map[string]string{"FOLDER/a": "a", "README": "the first", "folder/b": "b", "readme": "the second one"}))
	is, err := images.Unpack(t.Context(), tree, to, nil)
	check.OK(t, err)
	check.Equal(t, "how much it was", is, images.Progress{Files: 4, AllFiles: 4, Bytes: 25, AllBytes: 25})
	out := openPath(t, to)
	check.Equal(t, "the first", read(t, out, "README"), "the first")
	check.Equal(t, "what is in the folders", read(t, out, "FOLDER/a")+read(t, out, "folder/b"), "ab")
	if runtime.GOOS == "linux" {
		check.Equal(t, "the second", read(t, out, "readme"), "the second one")
	}
}

func TestAFolderToUnpackToHasToBeEmpty(t *testing.T) {
	t.Parallel()
	tree := open(t, disc.Linux.Image(map[string]string{"file": "hello"}))
	there := unpacked(t, map[string]string{"file": "mine"})
	_, err := images.Unpack(t.Context(), tree, there, nil)
	check.Fails(t, err, "is not empty")
	check.Equal(t, "what was there", everything(t, openPath(t, there)), map[string]string{"file": "mine"})
	_, err = images.Unpack(t.Context(), tree, filepath.Join(there, "file"), nil)
	check.True(t, "a file is no folder", err != nil)
}

func TestAFolderThatCannotBeWrittenToIsAnError(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root may write everywhere")
	}
	to := t.TempDir()
	check.OK(t, os.Chmod(to, 0o500))
	t.Cleanup(func() { _ = os.Chmod(to, 0o700) })
	for _, files := range []map[string]string{{"file": "hello"}, {"folder/": ""}} {
		_, err := images.Unpack(t.Context(), open(t, disc.Linux.Image(files)), to, nil)
		check.True(t, "it says why", errors.Is(err, fs.ErrPermission))
	}
	image := open(t, disc.Linux.Image(sample))
	_, err := images.Unpack(t.Context(), image, filepath.Join(to, "below"), nil)
	check.True(t, "it says why", errors.Is(err, fs.ErrPermission))
	check.OK(t, os.Chmod(to, 0))
	_, err = images.Unpack(t.Context(), image, to, nil)
	check.True(t, "it says why", errors.Is(err, fs.ErrPermission))
}
