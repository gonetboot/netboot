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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// archive is a .tar.gz with these files, given as a name and what is in it.
func archive(t testing.TB, files ...string) []byte {
	t.Helper()
	var packed bytes.Buffer
	zipped := gzip.NewWriter(&packed)
	entries := tar.NewWriter(zipped)
	for n := 0; n < len(files); n += 2 {
		check.OK(t, entries.WriteHeader(&tar.Header{Name: files[n], Mode: 0o644, Size: int64(len(files[n+1]))}))
		_, err := io.WriteString(entries, files[n+1])
		check.OK(t, err)
	}
	check.OK(t, errors.Join(entries.Close(), zipped.Close()))
	return packed.Bytes()
}

var ubuntuArm = map[string]string{"vmlinuz": "arm64/linux", "boot/initrd": "arm64/initrd"}

func TestAFewFilesAreTakenOutOfAnArchive(t *testing.T) {
	t.Parallel()
	to := filepath.Join(t.TempDir(), "made for it")
	kernel := counted(100_000)
	packed := archive(t, "./arm64/", "", "./arm64/grub.efi", "not this", "./arm64/linux", kernel, "./arm64/initrd", "initrd", "ls-lR.gz", "nor this")
	size, err := images.TakeFromArchive(t.Context(), bytes.NewReader(packed), ubuntuArm, to)
	check.OK(t, err)
	check.Equal(t, "how much it was", size, int64(100_006))
	check.Equal(t, "what is there", everything(t, openPath(t, to)), map[string]string{"vmlinuz": kernel, "boot/": "", "boot/initrd": "initrd"})
}

func TestAnArchiveIsReadNoFurtherThanItHasTo(t *testing.T) {
	t.Parallel()
	packed := archive(t, "arm64/linux", "k", "arm64/initrd", "i", "after", counted(4<<20))
	arriving := io.MultiReader(bytes.NewReader(packed[:len(packed)/2]), failing{})
	_, err := images.TakeFromArchive(t.Context(), arriving, ubuntuArm, t.TempDir())
	check.OK(t, err)
}

// failing is a download that breaks off.
type failing struct{}

var errGone = errors.New("the connection is gone")

func (failing) Read([]byte) (int, error) { return 0, errGone }

func TestAnArchiveThatWillNotDoIsRefused(t *testing.T) {
	t.Parallel()
	whole := archive(t, "arm64/linux", counted(200_000), "arm64/initrd", "i")
	for _, c := range []struct {
		packed []byte
		why    string
	}{
		{archive(t, "amd64/linux", "k"), "The archive lacks arm64/initrd and arm64/linux."},
		{archive(t, "arm64/linux", "k"), "The archive lacks arm64/initrd."},
		{archive(t, "arm64/linux", ""), "The archive has an empty arm64/linux."},
		{whole[:len(whole)/2], "The archive is not whole, or it is no .tar.gz."},
		{[]byte("<html>Not Found</html>"), "The archive is not whole, or it is no .tar.gz."},
		{gzipped(t, "this is no tar, however long one looks at it"), "The archive is not whole, or it is no .tar.gz."},
	} {
		_, err := images.TakeFromArchive(t.Context(), bytes.NewReader(c.packed), ubuntuArm, t.TempDir())
		check.Code(t, err, apierr.CodeInvalid)
		check.Equal(t, "what it says", apierr.Message(err), c.why)
	}

	_, err := images.TakeFromArchive(t.Context(), io.MultiReader(bytes.NewReader(whole[:len(whole)/2]), failing{}), ubuntuArm, t.TempDir())
	check.True(t, "why it broke off is kept", errors.Is(err, errGone))
	_, err = images.TakeFromArchive(t.Context(), bytes.NewReader(whole), map[string]string{"a": "arm64/linux", "b": "/arm64/linux"}, t.TempDir())
	check.Fails(t, err, "arm64/linux is to be both a and b")
}

// huge is a file that says that it has a terabyte.
type huge struct{ images.File }

func (huge) Seek(int64, int) (int64, error) { return 1 << 40, nil }
func (huge) Close() error                   { return nil }

// only is a tree with nothing in it but this file, under every name.
type only struct {
	images.Tree
	file images.File
}

func (o only) Open(string) (images.File, error) { return o.file, nil }

func TestWhatIsTooLargeIsRefusedBeforeItIsWritten(t *testing.T) {
	t.Parallel()
	var packed bytes.Buffer
	zipped := gzip.NewWriter(&packed)
	check.OK(t, tar.NewWriter(zipped).WriteHeader(&tar.Header{Name: "file", Size: 1 << 40}))
	check.OK(t, zipped.Close())
	files, to := map[string]string{"file": "file"}, t.TempDir()

	_, err := images.TakeFromArchive(t.Context(), &packed, files, to)
	check.Equal(t, "out of an archive", apierr.Message(err), "There is more than 64 GB in this, which no real image has.")
	_, err = images.Take(t.Context(), only{file: huge{}}, files, to)
	check.Equal(t, "out of an image", apierr.Message(err), "There is more than 64 GB in this, which no real image has.")
	check.Equal(t, "what was written", names(t, openPath(t, to), ""), "")
}

func TestAPlaceThatCannotBeWrittenToIsAnError(t *testing.T) {
	t.Parallel()
	in := unpacked(t, map[string]string{"file": "mine"})
	files := map[string]string{"file": "file"}
	tree := open(t, disc.Linux.Image(map[string]string{"file": "hello"}))
	for _, to := range []string{in, filepath.Join(in, "file")} {
		_, err := images.TakeFromArchive(t.Context(), bytes.NewReader(archive(t, "file", "hello")), files, to)
		check.True(t, "from an archive to "+to, err != nil)
		_, err = images.Take(t.Context(), tree, files, to)
		check.True(t, "from an image to "+to, err != nil)
	}
	check.Equal(t, "what was there", read(t, openPath(t, in), "file"), "mine")
}

func gzipped(t testing.TB, what string) []byte {
	t.Helper()
	var packed bytes.Buffer
	zipped := gzip.NewWriter(&packed)
	_, err := io.WriteString(zipped, what)
	check.OK(t, errors.Join(err, zipped.Close()))
	return packed.Bytes()
}

func TestALinkInAnArchiveIsNoFile(t *testing.T) {
	t.Parallel()
	var packed bytes.Buffer
	zipped := gzip.NewWriter(&packed)
	entries := tar.NewWriter(zipped)
	for _, kind := range []byte{tar.TypeSymlink, tar.TypeLink, tar.TypeDir} {
		check.OK(t, entries.WriteHeader(&tar.Header{Name: "arm64/linux", Linkname: "/etc/passwd", Typeflag: kind}))
	}
	check.OK(t, errors.Join(entries.Close(), zipped.Close()))
	_, err := images.TakeFromArchive(t.Context(), &packed, map[string]string{"vmlinuz": "arm64/linux"}, t.TempDir())
	check.Equal(t, "what it says", apierr.Message(err), "The archive lacks arm64/linux.")
}

func TestTakingFromAnArchiveCanBeStopped(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	packed := archive(t, "arm64/linux", counted(200_000), "arm64/initrd", "i")
	arriving := io.MultiReader(bytes.NewReader(packed[:len(packed)/2]), stopping(stop), bytes.NewReader(packed[len(packed)/2:]))
	_, err := images.TakeFromArchive(ctx, arriving, ubuntuArm, t.TempDir())
	check.Equal(t, "what it says, which is nothing about the archive", err.Error(), "context canceled")
}

// stopping is a place in a download at which somebody stops it.
type stopping func()

func (s stopping) Read([]byte) (int, error) { s(); return 0, io.EOF }

func TestAFewFilesAreTakenOutOfAnImage(t *testing.T) {
	t.Parallel()
	files := map[string]string{"linux": "/boot/x86_64/loader/linux", "initrd": "boot/x86_64/loader/initrd"}
	image := disc.Linux.Image(with(loader, "boot/x86_64/loader/linux", counted(3000), "large", counted(100_000), "empty", ""))
	tree, to := open(t, image), t.TempDir()
	size, err := images.Take(t.Context(), tree, files, to)
	check.OK(t, err)
	check.Equal(t, "how much it was", size, int64(3001))
	check.Equal(t, "what is there", everything(t, openPath(t, to)), map[string]string{"linux": counted(3000), "initrd": "i"})

	_, err = images.Take(t.Context(), tree, files, to)
	check.True(t, "what is there is not written over", errors.Is(err, fs.ErrExist))
	_, err = images.Take(t.Context(), tree, map[string]string{"../out": "large"}, to)
	check.True(t, "nothing is written outside", err != nil)

	for why, files := range map[string]map[string]string{
		"The image lacks a/gone and gone.": {"1": "a/gone", "2": "/gone", "3": "large"},
		"The image has an empty empty.":    {"1": "empty"},
	} {
		_, err = images.Take(t.Context(), tree, files, t.TempDir())
		check.Code(t, err, apierr.CodeInvalid)
		check.Equal(t, "what it says", apierr.Message(err), why)
	}
	_, err = images.Take(t.Context(), open(t, disc.Linux.Image(map[string]string{"large": counted(100_000)})[:60<<10*2]), map[string]string{"1": "large"}, t.TempDir())
	check.Equal(t, "what it says", apierr.Message(err), "This image is not whole: it ends before large does.")

	late, stop := context.WithTimeout(t.Context(), 0)
	defer stop()
	_, err = images.Take(late, tree, files, t.TempDir())
	check.Equal(t, "what it says when it may take no longer", err.Error(), "context deadline exceeded")
}
