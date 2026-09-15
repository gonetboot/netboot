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

//go:build conformance

package conformance

import (
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// An install takes minutes, and a lot more of them where a PC is done in software. One that goes
// the way of the last one says nothing new. So what has passed is left out for as long as its
// machine would be sent the same, and would be asked the same. To find that out takes seconds.
//
// It is no proof for ever, because the mirrors have other packages tomorrow. After a month it is
// installed again, and with CONFORMANCE_AGAIN=1 right away, as before a release.
const proofLasts = 30 * 24 * time.Hour

// proof is all that an install stood on, in words that come out the same in every run. When it
// passes they are kept in a file, in the cache of whoever runs this.
type proof struct{ file, text string }

// proofOf is that of a test, by the parts of it.
func proofOf(t *testing.T, arch string, parts ...string) proof {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	return proof{filepath.Join(cache, "netboot-conformance", arch, filepath.FromSlash(t.Name())+".txt"), strings.Join(parts, "\n")}
}

// skipIfPassed leaves a test out that has passed with the same, and says of any other what is new.
// Until it has passed again there is no proof, whatever becomes of it.
func (p proof) skipIfPassed(t *testing.T) {
	t.Helper()
	kept, err := os.ReadFile(p.file)
	if err != nil {
		return
	}
	file, err := os.Stat(p.file)
	if err != nil {
		t.Fatal(err)
	}
	switch when := file.ModTime(); {
	case string(kept) != p.text:
		t.Logf("it has passed before, and this is new: %.300s", firstNew(string(kept), p.text))
	case time.Since(when) > proofLasts:
		t.Logf("it last passed on %s, which is too long ago", when.Format(time.DateOnly))
	case os.Getenv("CONFORMANCE_AGAIN") == "":
		t.Skipf("it passed on %s, and all that it stands on is still the same", when.Format(time.DateOnly))
	}
	if err := os.Remove(p.file); err != nil {
		t.Fatal(err)
	}
}

// firstNew is the first line that is not as it was.
func firstNew(was, is string) string {
	before := strings.Split(was, "\n")
	for i, line := range strings.Split(is, "\n") {
		if i >= len(before) || line != before[i] {
			return line
		}
	}
	return "there is less than before"
}

// keep is for when it has passed.
func (p proof) keep(t *testing.T) {
	t.Helper()
	if t.Failed() {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p.file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.file, []byte(p.text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// doubles are of one machine at a time, because all of them have the same addresses.
var doubles sync.Mutex

// aDouble is the number of the machine that is asked for in place of another one. What a machine
// is sent has its addresses in it, and which it has depends on how many others there are.
const aDouble = 11

// sentTo is all that a machine is sent that is like h and is added by add. It is a double, which is
// never switched on: this asks for all that it would, and then has the server forget it.
func (s *server) sentTo(t *testing.T, h hardware, add func() uint64) string {
	t.Helper()
	doubles.Lock()
	defer doubles.Unlock()
	id := add()
	defer s.ask(t, http.MethodDelete, fmt.Sprintf("/machines/%d", id), nil, nil)

	m := newVM(t, s, h)
	made := strings.NewReplacer(m.dir, "", scratch, "", ":"+m.port, "", ":"+s.port, "", " "+s.port, "").Replace(strings.Join(m.args, " "))
	return made + "\n" + s.sends(t, h.mac)
}

// itsToken finds what a machine has in its addresses, which is another one for each.
var itsToken = regexp.MustCompile(`/autoinstall/([^/\s"']+)`)

// sends is all that a machine asks for with that MAC: its boot script, and what is behind each
// address in there.
func (s *server) sends(t *testing.T, mac string) string {
	t.Helper()
	script := s.has(t, "/boot.ipxe?mac="+mac)
	all, paths, differs := script, []string{}, []string{s.url, ""}
	for _, address := range addresses.FindAllString(script, -1) {
		if path, here := strings.CutPrefix(address, s.url); here && !strings.HasSuffix(path, "/") {
			paths = append(paths, path)
		}
	}
	if token := itsToken.FindStringSubmatch(script); token != nil {
		paths, differs = append(paths, token[0]), append(differs, token[1], "its-token")
	}
	slices.Sort(paths)
	for _, path := range slices.Compact(paths) {
		all += "\n" + path + "\n" + s.has(t, path)
	}
	return strings.NewReplacer(differs...).Replace(all)
}

// has is what iPXE gets at an address of the server, or the sum of that when it is no text.
func (s *server) has(t *testing.T, path string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, s.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "iPXE/2.0.0")
	res, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var text io.Reader
	switch {
	case res.StatusCode != http.StatusOK: // as for the folder of a system, which some are told of as a whole
		return res.Status
	case strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain"):
		text = res.Body
	case strings.HasSuffix(path, ".apkovl.tar.gz"): // the answers of Alpine, which come packed
		if text, err = gzip.NewReader(res.Body); err != nil {
			t.Fatal(err)
		}
	default:
		return sumOf(t, res.Body)
	}
	all, err := io.ReadAll(text)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(all), "\x00", "")
}

func sumOf(t *testing.T, from io.Reader) string {
	t.Helper()
	sum := sha256.New()
	if _, err := io.Copy(sum, from); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
}

// sumsOf are those of some files, each with its name.
func sumsOf(t *testing.T, names ...string) string {
	t.Helper()
	var all []string
	for _, name := range names {
		file, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, filepath.Base(name)+" "+sumOf(t, file))
		_ = file.Close()
	}
	return strings.Join(all, "\n")
}
