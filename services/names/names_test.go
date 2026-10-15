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

package names_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestANameIsWhatSomebodyChose(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{
		"web01": "web01", "  VLAN 110 ": "VLAN 110", "10.20.0.0/24": "10.20.0.0/24", "Rack 4 (top) & B": "Rack 4 (top) & B",
		"日本語": "日本語", strings.Repeat("ü", 255): strings.Repeat("ü", 255),
	} {
		wrong := apierr.Fields{}
		check.Equal(t, typed, names.Clean(wrong, "name", typed), want)
		check.OK(t, wrong.Err())
	}
	for typed, why := range map[string]string{
		"": "needs a name", " \n": "needs a name", strings.Repeat("ü", 256): "255 characters",
		"a\nb": "cannot be seen", "a\x00b": "cannot be seen", "a\xffb": "cannot be seen",
	} {
		wrong := apierr.Fields{}
		names.Clean(wrong, "name", typed)
		check.Field(t, wrong.Err(), "name", why)
	}
}

func TestACommentCanHaveLines(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{
		"": "", "  Rack 4 \n": "Rack 4", "One\r\nTwo\n\n\tThree": "One\nTwo\n\n\tThree", strings.Repeat("ü", 4000): strings.Repeat("ü", 4000),
	} {
		wrong := apierr.Fields{}
		check.Equal(t, typed, names.Comment(wrong, "comment", typed), want)
		check.OK(t, wrong.Err())
	}
	for typed, why := range map[string]string{strings.Repeat("ü", 4001): "4000 characters", "a\x00b": "cannot be seen", "a\xffb": "cannot be seen"} {
		wrong := apierr.Fields{}
		names.Comment(wrong, "comment", typed)
		check.Field(t, wrong.Err(), "comment", why)
	}
}

func TestASentenceNamesAFew(t *testing.T) {
	t.Parallel()
	all := []string{"web01", "web02", "web03", "web04", "web05", "web06"}
	for n, want := range []string{
		"", "web01", "web01 and web02", "web01, web02 and web03", "web01, web02, web03 and web04", "web01, web02, web03 and 2 more",
		"web01, web02, web03 and 3 more",
	} {
		check.Equal(t, "some of them", names.Some(all[:n]), want)
	}
}

func TestASentenceSaysWhatItNames(t *testing.T) {
	t.Parallel()
	check.Equal(t, "one", names.The("group", []string{"Web servers"}), "the group Web servers")
	check.Equal(t, "two", names.The("group", []string{"Web servers", "Databases"}), "the groups Web servers and Databases")
	check.Equal(t, "one entry", names.The("boot entry", []string{"Debian 13"}), "the boot entry Debian 13")
	check.Equal(t, "two entries", names.The("boot entry", []string{"Debian 12", "Debian 13"}), "the boot entries Debian 12 and Debian 13")
}

// The interface works out the same as somebody types: its test has the same table.
func TestASlugIsWhatANameComesTo(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Debian 13": "debian-13", "debian-13-x86_64": "debian-13-x86_64", "VLAN 110": "vlan-110", "  Web  Server_01 ": "web-server_01",
		"web01.example.net": "web01.example.net", "10.20.0.0/24": "10.20.0.0-24", "../../etc/passwd": "etc-passwd", "..hidden": "hidden",
		"Café Bar": "caf-bar", "a--b": "a-b", "-x-": "x", "Windows Server 2025!": "windows-server-2025", "日本語": "", "!!!": "", "": "",
	} {
		check.Equal(t, name, names.Slug(name), want)
	}
}

// frontend/src/utils/__tests__/slug.spec.ts has the same table.
func TestTheAddressOfAPageHasItsNameInSmallLetters(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"web01": "web01", "WEB01.Example.NET": "web01.example.net", "Debian 13, my way": "debian-13-my-way",
		"Debian 13 (Trixie)": "debian-13-trixie", "10.20.0.0/24": "10.20.0.0-24", "rack_4 - top": "rack_4-top", "../../etc/passwd": "etc-passwd",
		"Büro": "büro", "Κεντρικός": "κεντρικός", "サーバー 2": "サーバー-2", "हिन्दी": "हिन्दी", "Rack №2": "rack-2", "!!!": "",
	} {
		check.Equal(t, name, names.Path(name), want)
	}
}

func TestTwoOfAKindCannotHaveOneNameNorOneAddress(t *testing.T) {
	t.Parallel()
	for name, why := range map[string]string{
		"Web servers": "There is a group called Web servers already.",
		"WEB SERVERS": "There is a group called Web servers already.",
		"web-servers": "There is a group called Web servers already, and their pages would have the same address.",
		"Web-server":  "",
		"Wéb servers": "",
	} {
		check.Equal(t, name, names.Taken("group", "Web servers", name), why)
	}
	check.Contains(t, names.Taken("group", "!!!", "???"), "same address")
}

func TestAHostnameIsMadeOfAName(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 70)
	for name, want := range map[string]string{
		"web01":               "web01",
		"Web Server 01":       "web-server-01",
		"db_primary":          "db-primary",
		"web01.example.net":   "web01.example.net",
		"Rack 3 / unit 12 ..": "rack-3-unit-12",
		"v1._2-.x":            "v1.2.x",
		long + ".example.net": long[:63] + ".example.net",
		long[:62] + " b c":    long[:62],
		"服务器":                 "machine-7",
	} {
		check.Equal(t, name, names.Hostname(&models.Machine{ID: 7, Name: name}), want)
	}
	check.Equal(t, "one that it was given", names.Hostname(&models.Machine{Name: "Web Server 01", Hostname: "web01.example.net"}), "web01.example.net")
}

func TestNamesAreInTheOrderThatPeoplePutThem(t *testing.T) {
	t.Parallel()
	want := []string{"", "9", "10", "ceph04", "k8s-node2", "k8s-node10", "web", "Web 1", "web01", "web1", "Web2", "web2", "web10", "web10a"}
	got := slices.Clone(want)
	slices.Reverse(got)
	slices.SortFunc(got, names.Compare)
	check.Equal(t, "in order", got, want)
}
