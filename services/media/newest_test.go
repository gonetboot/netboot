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
	"strings"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestWhatIsNewInTheNewestListCanBeHadAtOnce(t *testing.T) {
	h := start(t)
	_, err := h.Newest(h.as("alice"))
	check.Fails(t, err, "127.0.0.1 does not have this file: /newest.yaml")

	list := strings.ReplaceAll(`
updated: 2099-02-03
families:
  - {id: ipxe, name: iPXE, kind: bootloader, directory: ipxe, releases: [{version: current, arches: [x86_64]}]}
  - {id: oracle, name: Oracle Linux, releases: [{version: "10", arches: [x86_64]}]}
  - id: debian
    name: Debian
    releases:
      - version: "99"
        label: 99 (Far)
        arches: [x86_64]
        mirror_url: MIRROR/debian/{arch}
        sync_files: {boot/vmlinuz: linux, boot/initrd.gz: initrd.gz}
  - {id: ubuntu, name: Ubuntu, label: Ubuntu Server}
  - {id: opensuse, name: openSUSE}
`, "MIRROR", h.mirror.URL)
	h.mirror.change(func() { h.mirror.files["/newest.yaml"] = list })
	check.Equal(t, "what is new", check.Must[[]string](t)(h.Newest(h.as("alice"))), []string{"Oracle Linux 10", "Debian 99"})
	check.Equal(t, "what is new in the same list", check.Must[[]string](t)(h.Newest(h.as("alice"))), []string{})

	got := h.got(media.Want{System: "debian", Version: "99", Arch: models.ArchX8664, From: debian.From})
	h.is(got, models.MediaReady, "")
	check.Equal(t, "what it is called", got.Name, "Debian 99")

	h.mirror.change(func() { h.mirror.files["/newest.yaml"] = "updated: 2099-02-04" })
	_, err = h.Newest(h.as("alice"))
	check.Fails(t, err, "This Netboot can’t read the newest list, and keeps the one that it has: it is no list of systems.")
}
