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

package secret_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gonetboot/netboot/services/signin/secret"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

const password = "correct horse battery"

// keyOf is a key as somebody would write it down, all of one letter.
func keyOf(letter string) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(letter, 32)))
}

func withKey(t testing.TB, key string) *secret.Box {
	t.Helper()
	return check.Must[*secret.Box](t)(secret.New(key, "", testsupport.Logger()))
}

func inFolder(t testing.TB, folder string) *secret.Box {
	t.Helper()
	return check.Must[*secret.Box](t)(secret.New("", folder, testsupport.Logger()))
}

func TestWhatIsSealedOpensOnlyWithItsKeyAndWhereItBelongs(t *testing.T) {
	t.Parallel()
	box := withKey(t, keyOf("k"))
	sealed := check.Must[string](t)(box.Seal("directory", password))
	check.Lacks(t, sealed, password)
	check.Equal(t, "what was sealed", check.Must[string](t)(box.Open("directory", sealed)), password)

	refused := map[string]error{}
	open := func(what string, with *secret.Box, label, sealed string) {
		_, refused[what] = with.Open(label, sealed)
	}
	open("another key", withKey(t, keyOf("K")), "directory", sealed)
	open("another place", box, "oidc", sealed)
	open("half of it", box, "directory", sealed[:len(sealed)/2])
	open("nothing", box, "directory", "")
	open("something else", box, "directory", password)
	raw := check.Must[[]byte](t)(base64.RawStdEncoding.DecodeString(sealed))
	for i := range raw {
		changed := bytes.Clone(raw)
		changed[i] ^= 1
		open(fmt.Sprint("byte ", i, " changed"), box, "directory", base64.RawStdEncoding.EncodeToString(changed))
	}

	for what, err := range refused {
		check.Fails(t, err, "this was not sealed with the key of AUTH_ENCRYPTION_KEY")
		check.Equal(t, "what is said about "+what, err.Error(), refused["another key"].Error())
	}
}

func TestNothingIsSealedTheSameWayTwice(t *testing.T) {
	t.Parallel()
	box := withKey(t, keyOf("k"))
	first := check.Must[string](t)(box.Seal("directory", password))
	second := check.Must[string](t)(box.Seal("directory", password))
	check.True(t, "the two look different", first != second)
}

func TestAKeyIsMadeWhenThereIsSomethingToSealAndNotBefore(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	path := filepath.Join(folder, "auth-encryption.key")
	var said bytes.Buffer
	box := check.Must[*secret.Box](t)(secret.New("", folder, slog.New(slog.NewTextHandler(&said, nil))))
	check.Equal(t, "where the key is", box.Where(), path)

	// Opening needs the key it was sealed with, so a new one would be of no use.
	_, err := box.Open("directory", "abcd")
	check.Fails(t, err, "no such file")
	check.Equal(t, "files so far", names(t, folder), []string(nil))

	sealed := check.Must[string](t)(box.Seal("directory", password))
	check.Equal(t, "files, with none left over", names(t, folder), []string{"auth-encryption.key"})
	info := check.Must[os.FileInfo](t)(os.Stat(path))
	check.Equal(t, "who can read it", info.Mode().Perm(), os.FileMode(0o600))
	check.Contains(t, said.String(), "back it up")
	check.Contains(t, said.String(), path)
	key := check.Must[[]byte](t)(os.ReadFile(path))
	check.Lacks(t, said.String(), strings.TrimSpace(string(key)))

	again := inFolder(t, folder)
	check.Equal(t, "after a restart", check.Must[string](t)(again.Open("directory", sealed)), password)
}

func names(t *testing.T, folder string) (names []string) {
	t.Helper()
	for _, entry := range check.Must[[]os.DirEntry](t)(os.ReadDir(folder)) {
		names = append(names, entry.Name())
	}
	return names
}

func TestServersThatBeginAtOnceShareOneKey(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	sealed := make([]string, 16)
	var all sync.WaitGroup
	for i := range sealed {
		all.Go(func() {
			sealed[i], _ = inFolder(t, folder).Seal("directory", password)
		})
	}
	all.Wait()

	box := inFolder(t, folder)
	for _, one := range sealed {
		check.Equal(t, "what each of them sealed", check.Must[string](t)(box.Open("directory", one)), password)
	}
	check.Equal(t, "files, with none left over", names(t, folder), []string{"auth-encryption.key"})
}

func TestAFileThatIsNoKeyIsSaidAndLeftAlone(t *testing.T) {
	t.Parallel()
	for what, text := range map[string]string{
		"empty":     "",
		"too short": base64.StdEncoding.EncodeToString([]byte("short")),
		"no base64": strings.Repeat("!", 44),
		"endless":   strings.Repeat("A", 1<<20),
	} {
		folder := t.TempDir()
		path := filepath.Join(folder, "auth-encryption.key")
		check.OK(t, os.WriteFile(path, []byte(text), 0o600))

		_, err := inFolder(t, folder).Seal("directory", password)
		check.Fails(t, err, path, "openssl rand -base64 32")
		check.Equal(t, what, string(check.Must[[]byte](t)(os.ReadFile(path))), text)
	}
}

func TestAKeyThatIsKeptSomewhereElseIsNotReplacedWhenItIsNotThere(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	path := filepath.Join(folder, "auth-encryption.key")
	check.OK(t, os.Symlink(filepath.Join(folder, "not-mounted"), path))
	_, err := inFolder(t, folder).Seal("directory", password)
	check.Fails(t, err, path, "no such file")
	check.Equal(t, "files", names(t, folder), []string{"auth-encryption.key"})
}

func TestAKeyThatOthersCouldReadIsTakenFromThem(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	path := filepath.Join(folder, "auth-encryption.key")
	check.OK(t, os.WriteFile(path, []byte(keyOf("k")+"\n"), 0o600))
	check.OK(t, os.Chmod(path, 0o644)) //nolint:gosec // as a restored backup leaves it

	sealed := check.Must[string](t)(inFolder(t, folder).Seal("directory", password))
	check.Equal(t, "who can read it", check.Must[os.FileInfo](t)(os.Stat(path)).Mode().Perm(), os.FileMode(0o600))
	check.Equal(t, "opened with that key", check.Must[string](t)(withKey(t, keyOf("k")).Open("directory", sealed)), password)
}

func TestAKeyFromTheEnvironmentNeedsNoFile(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	box := check.Must[*secret.Box](t)(secret.New(" "+keyOf("k")+"\n", folder, testsupport.Logger()))
	check.Equal(t, "where the key is", box.Where(), "AUTH_ENCRYPTION_KEY")
	check.Must[string](t)(box.Seal("directory", password))
	check.Equal(t, "files", names(t, folder), []string(nil))

	for _, wrong := range []string{"hunter2", keyOf("k")[:20], keyOf("kk")} {
		_, err := secret.New(wrong, folder, testsupport.Logger())
		check.Fails(t, err, "AUTH_ENCRYPTION_KEY has to be 32 bytes", "openssl rand -base64 32")
		check.Lacks(t, err.Error(), wrong)
	}
}

func TestWithoutAFolderTheKeyIsWhereTheServerRuns(t *testing.T) {
	t.Parallel()
	check.Equal(t, "where the key is", inFolder(t, "").Where(), "auth-encryption.key")
}

func TestAFolderThatTakesNoKeyIsSaidWithTheWayOut(t *testing.T) {
	t.Parallel()
	box := inFolder(t, filepath.Join(t.TempDir(), "gone"))
	_, err := box.Seal("directory", password)
	check.Fails(t, err, "AUTH_ENCRYPTION_KEY has to hold one", "no such file")
}

func FuzzOnlyWhatWasSealedOpens(f *testing.F) {
	box := withKey(f, keyOf("k"))
	sealed := check.Must[string](f)(box.Seal("directory", password))
	f.Add("directory", sealed)
	f.Add("oidc", sealed)
	f.Add("directory", sealed[:16])
	f.Add("", "")
	f.Fuzz(func(t *testing.T, label, text string) {
		if plain, err := box.Open(label, text); err == nil && (label != "directory" || plain != password) {
			t.Errorf("%q opened for %q, as %q", text, label, plain)
		}
	})
}
