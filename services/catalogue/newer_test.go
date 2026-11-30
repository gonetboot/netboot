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

package catalogue_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/testsupport/check"
)

// published is the list that this Netboot comes with as it is on another day: with one more system,
// and one more release of Debian.
func published(t testing.TB, updated string) string {
	t.Helper()
	text := string(check.Must[[]byte](t)(os.ReadFile("catalogue.yaml")))
	for at, now := range map[string]string{
		`(?m)^updated: .*$`:                      "updated: " + updated,
		`(?m)^families:\n`:                       "${0}  - id: oracle\n    name: Oracle Linux\n    releases:\n      - {version: \"10\", arches: [x86_64]}\n",
		`(?s)  - id: debian\n.*?    releases:\n`: "${0}      - {version: \"99\", label: 99 (Far), arches: [x86_64]}\n",
	} {
		text = replace(t, text, at, now)
	}
	return text
}

func replace(t testing.TB, text, at, now string) string {
	t.Helper()
	found := regexp.MustCompile(at)
	check.Equal(t, "how often it has "+at, len(found.FindAllString(text, -1)), 1)
	return found.ReplaceAllString(text, now)
}

func TestANewerListCountsAtOnceAndAfterTheNextStart(t *testing.T) {
	t.Parallel()
	folder := file(t, "families: [{id: arch, hidden: true}, {id: debian, label: Our Debian}]")
	c := loaded(t, folder)
	want := versions(c)
	check.OK(t, c.Renew([]byte(published(t, "2099-02-03"))))
	want["debian"], want["oracle"] = "99 "+want["debian"], "10"
	for name, c := range map[string]*catalogue.Catalogue{"at once": c, "after the next start": loaded(t, folder)} {
		check.Equal(t, "what there is "+name, versions(c), want)
		check.Equal(t, "of which day "+name, c.Updated().Format(time.DateOnly), "2099-02-03")
		system, release, err := c.Find("debian", "99", x64)
		check.OK(t, err)
		check.Equal(t, "what whoever runs the server calls it, "+name, system.Label+" "+release.Codename, "Our Debian Far")
	}
}

// Netboot was renewed since, and came with a list that is newer than the one that somebody got.
func TestAnOlderListChangesNothing(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	c := loaded(t, folder)
	want := versions(c)
	check.OK(t, c.Renew([]byte(published(t, "2000-02-03"))))
	check.Equal(t, "what there is", versions(c), want)
	_, err := os.Stat(filepath.Join(folder, "manifest.yaml"))
	check.True(t, "it is not kept", os.IsNotExist(err))

	check.OK(t, os.WriteFile(filepath.Join(folder, "manifest.yaml"), []byte(published(t, "2000-02-03")), 0o600))
	check.Equal(t, "what there is after a start with an old one", versions(loaded(t, folder)), want)
	check.OK(t, c.Renew([]byte(published(t, c.Updated().Format(time.DateOnly)))))
	check.Equal(t, "what there is after another one of the same day", versions(c)["oracle"], "10")
}

func TestAListThatMakesNoSenseIsRefused(t *testing.T) {
	t.Parallel()
	for text, why := range map[string]string{
		"":                       "it is no list of systems",
		`{"message": "no such"}`: "it is no list of systems",
		"updated: 2099-02-03":    "it is no list of systems",
		"updated: 2099-02-03\nfamilies: [{id: debian, name: Debian}]":                                "it is no list of systems",
		"updated: 2099-02-03\nfamilies: [{id: ipxe, name: iPXE, kind: bootloader, directory: ipxe}]": "it is no list of systems",
		"updated: soon": "cannot parse",
		"<html>":        "yaml",
		replace(t, published(t, "2099-02-03"), "    name: Oracle Linux\n", ""): "oracle has no name",
	} {
		folder := t.TempDir()
		c := loaded(t, folder)
		want := versions(c)
		err := c.Renew([]byte(text))
		check.Fails(t, err, "This Netboot can’t read the newest list, and keeps the one that it has: ", why)
		check.Code(t, err, apierr.CodeUnavailable)
		check.Equal(t, "what there is", versions(c), want)

		// One that is there already, such as from a later Netboot, does not keep a server from starting.
		check.OK(t, os.WriteFile(filepath.Join(folder, "manifest.yaml"), []byte(text), 0o600))
		var said bytes.Buffer
		c = check.Must[*catalogue.Catalogue](t)(catalogue.Load(folder, slog.New(slog.NewTextHandler(&said, nil))))
		check.Equal(t, "what there is after a start with it", versions(c), want)
		check.Contains(t, said.String(), "the newer list of systems makes no sense, so the one that this Netboot came with counts")
		check.Contains(t, said.String(), "manifest.yaml")
	}
}

// The list goes on to be read by this Netboot when later ones know more than it does.
func TestWhatOnlyALaterNetbootKnowsIsLeftOut(t *testing.T) {
	t.Parallel()
	c := loaded(t, t.TempDir())
	want := versions(c)
	text := published(t, "2099-02-03")
	for at, now := range map[string]string{
		`(?m)^families:\n`: "thanks: to all\nfamilies:\n  - {id: bsd, name: BSD, needs: 2, kind: of its own, releases: [{version: 1, arches: [vax]}]}\n",
		`      - \{version: "10", arches: \[x86_64\]\}\n`: `
      - {version: "11", needs: 2, arches: [x86_64]}
      - {version: "10", needs: 1, homepage: https://m, arches: [x86_64, riscv64]}
      - {version: "9", arches: [riscv64]}
`,
		`      - \{version: "99", .*\n`: `
      - version: "99"
        arches: [riscv64, x86_64]
        megabytes: {riscv64: 9, x86_64: 8}
        shim: {riscv64: s}
        mirror_urls: {riscv64: https://r, x86_64: https://m}
        sync_files: {linux: l}
        arch_variables: {riscv64: {a: b}}
`,
	} {
		text = replace(t, text, at, now)
	}
	check.OK(t, c.Renew([]byte(text)))
	want["debian"], want["oracle"] = "99 "+want["debian"], "10"
	check.Equal(t, "what there is", versions(c), want)
	release := find(t, c, "debian", "99")
	check.Equal(t, "for which processors", release.Arches, []models.Arch{x64})
	check.Equal(t, "where it is from", fetched(t, release, x64).URL, "https://m")
}

// Whoever runs a server may write of what only the newer list has.
func TestTheirFileMayBeOfWhatOnlyTheNewerListHas(t *testing.T) {
	t.Parallel()
	folder := file(t, `families: [{id: oracle, releases: [{version: "9", arches: [x86_64]}]}]`)
	_, err := catalogue.Load(folder, quiet)
	check.Fails(t, err, "oracle has no name")
	check.OK(t, os.WriteFile(filepath.Join(folder, "manifest.yaml"), []byte(published(t, "2099-02-03")), 0o600))
	check.Equal(t, "what there is of it", versions(loaded(t, folder))["oracle"], "9 10")
}

func TestAListThatCannotBeKept(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	c := loaded(t, folder)
	want := versions(c)
	check.OK(t, os.MkdirAll(filepath.Join(folder, "manifest.yaml", "x"), 0o700))
	check.Fails(t, c.Renew([]byte(published(t, "2099-02-03"))), "manifest.yaml")
	check.Equal(t, "what there is where a folder is in its place", versions(c), want)
	check.Fails(t, loaded(t, filepath.Join(folder, "gone")).Renew([]byte(published(t, "2099-02-03"))), "gone")
}

func TestTheBootloadersAreAmongTheSystems(t *testing.T) {
	t.Parallel()
	check.Equal(t, "where they go", shipped(t).Loaders().Folder, "ipxe")
	check.Equal(t, "without them", with(t, "families: [{id: ipxe, hidden: true}]").Loaders().ID, "")
}
