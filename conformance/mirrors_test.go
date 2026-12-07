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
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport"
)

// addresses are those in what a machine is told, but for the ones of the server itself.
var addresses = regexp.MustCompile(`https?://[^\s;"']+`)

// levels are the lists in a shim of what it starts no longer. It goes by the first that has anything
// in it, and by the one after that only where somebody asks for it.
var levels = regexp.MustCompile(`sbat,1,\d{10}\n((?:[\w.-]+,\d+\n)+)`)

// TestMirrors asks for everything that the catalogue names, and fetches none of it but what Secure
// Boot goes by. Whoever makes a system moves its files when the next release is out, or takes them
// away when nobody is to use them any more, and nothing here would tell before a machine does.
func TestMirrors(t *testing.T) {
	all := testsupport.Systems(t)
	t.Run("what iPXE's shim has retired", func(t *testing.T) {
		t.Parallel()
		_, loaders, err := all.Find("ipxe", "current", models.ArchX8664)
		if err != nil {
			t.Fatal(err)
		}
		from, _ := loaders.Download(models.ArchX8664)
		shim, err := read(from.Files["snponly-shim.efi"].URL)
		if err != nil {
			t.Fatal(err)
		}
		var says strings.Builder
		for _, name := range slices.Sorted(maps.Keys(images.Oldest)) {
			_, _ = fmt.Fprintf(&says, "%s,%d\n", name, images.Oldest[name])
		}
		is := levels.FindStringSubmatch(shim)
		if is == nil {
			t.Fatal("it has no list of that any more")
		}
		lines := slices.Sorted(strings.Lines(is[1]))
		if got := strings.Join(lines, ""); got != says.String() {
			t.Errorf("it starts these from which generation on:\n%sand images.Oldest says:\n%s", got, says.String())
		}
	})
	for _, system := range all.Systems() {
		for _, release := range system.Releases {
			for _, arch := range release.Arches {
				from, published := release.Download(arch)
				if !published {
					continue // which takes an image that somebody has
				}
				t.Run(catalogue.Slug(system.Name, release.Version, arch), func(t *testing.T) {
					t.Parallel()
					fetched := map[string]bool{} // each once, whatever is inside of it
					for _, file := range from.Files {
						fetched[file.URL] = true
					}
					if from.Whole() {
						fetched[from.URL] = true
					}
					var all int64
					for address := range fetched {
						all += sizeOf(t, address)
					}
					// Those inside of something else are as large as that, and an install has to tell.
					if shim, kernel := from.Files[from.Shim], from.Files[from.Kernel]; from.Shim != "" && shim.Inside == "" {
						if !images.SignedByMicrosoft(remote{t, shim.URL}) {
							t.Errorf("Microsoft has not signed %s, and no firmware with Secure Boot on starts that", shim.URL)
						}
						if images.Retired(remote{t, shim.URL}) {
							t.Errorf("Secure Boot has retired %s, and iPXE's shim does not start it", shim.URL)
						}
						if images.Refused(remote{t, kernel.URL}) {
							t.Errorf("no shim starts %s: nobody has signed it, or its header does not know of its relocations", kernel.URL)
						}
					}
					// What the page says that it takes is only roughly right, but it has to be that.
					if says := from.Bytes; says < all*3/4 || says > all*5/4 {
						t.Errorf("the catalogue says that it is %d MB, and it is %d", says/1e6, all/1e6)
					}

					told := release.Boot(arch)
					for _, text := range append(slices.Collect(maps.Values(told.Variables)), told.Cmdline) {
						for _, address := range addresses.FindAllString(text, -1) {
							if !strings.Contains(address, "{{") {
								sizeOf(t, address)
							}
						}
					}
				})
			}
		}
	}
}

// TestImages is the same for the images that anybody may have. It looks for each on the page of its
// maker, and for the sum of it.
func TestImages(t *testing.T) {
	for begins := range published {
		t.Run(begins, func(t *testing.T) {
			t.Parallel()
			found, err := findImage(begins, "x86_64")
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s%s, %s", found.page, found.name, found.sum)
			sizeOf(t, found.page+found.name)
		})
	}
}

// patient is who asks for them.
var patient = http.Client{Timeout: time.Minute}

// remote is a file at an address, of which nothing is fetched but what is read.
type remote struct {
	t       *testing.T
	address string
}

func (r remote) ReadAt(p []byte, from int64) (n int, err error) {
	if len(p) == 0 {
		return 0, nil // Nothing of it is no part that could be asked for.
	}
	defer func() {
		if err != nil {
			r.t.Errorf("%s: %v", r.address, err)
		}
	}()
	req, err := http.NewRequest(http.MethodGet, r.address, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, from+int64(len(p))-1))
	res, err := patient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusPartialContent {
		return 0, fmt.Errorf("a part of it was asked for: %s", res.Status)
	}
	return io.ReadFull(res.Body, p)
}

// sizeOf fails the test unless something is at an address, and says how large it is.
func sizeOf(t *testing.T, address string) int64 {
	t.Helper()
	res, err := patient.Head(address)
	if err != nil {
		t.Error(err)
		return 0
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("%s: %s", address, res.Status)
	}
	return max(0, res.ContentLength)
}
