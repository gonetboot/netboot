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

package inventoryfile_test

import (
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/services/inventoryfile"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport/check"
)

type change = inventoryfile.Change

func TestAReportIsForReading(t *testing.T) {
	t.Parallel()
	r := &report{
		Changes: []change{
			{Did: inventoryfile.Added, Kind: "network", Name: "lab"},
			{Did: inventoryfile.Removed, Kind: "boot entry", Name: "Old"},
			{Did: inventoryfile.Changed, Kind: "machine", Name: "Web 01", Was: "web-01", What: []string{"name", "variables.disk"}},
			{Did: inventoryfile.Changed, Kind: "install defaults", What: []string{"timezone"}},
		},
		Same: 7,
		Left: []change{
			{Kind: "machine", Name: "db01"}, {Kind: "machine", Name: "db02"}, {Kind: "boot entry", Name: "Spare"}, {Kind: "machine", Name: "db03"},
		},
		Starters: []string{"template debian-preseed"},
		Installs: []string{"web09"},
		OwnDisk:  []string{"web07", "web08"},
		Missing: []media.Missing{
			{Slug: "debian-13-x86_64", Entries: []string{"Debian 13"}, Label: "Debian 13 (Trixie) for x86_64"},
			{Slug: "rescue", Entries: []string{"Memtest", "Rescue"}},
		},
	}
	check.Equal(t, "how it reads", r.String(), `added network lab
removed boot entry Old
changed machine Web 01, which was web-01: name, variables.disk
changed install defaults: timezone

1 added, 2 changed and 1 removed. 7 were as the file has them already.

Installing the next time they boot, which wipes their disks: web09.

New machines boot from their own disks, so that none of them installs anything: web07 and web08. With --install they boot what they are set to.

Boot entry Debian 13 boots from /media/debian-13-x86_64, which this server does not have. Get Debian 13 (Trixie) for x86_64 under Media.

Boot entries Memtest and Rescue boot from /media/rescue, which this server does not have. Get that system under Media, where its name, version and architecture make the path.

Here and not in the file, and left as they are. With --prune they are removed:
  boot entry: Spare
  machine: db01, db02 and db03

Starter files that somebody has changed here, and that are not in the file, stay as they are: template debian-preseed.
`)

	one, other := change{Did: inventoryfile.Added, Kind: "group", Name: "a"}, change{Did: inventoryfile.Removed, Kind: "group", Name: "b"}
	for want, r := range map[string]*report{
		"Nothing to change.\n": {},
		"Nothing to change. 7 are as the file has them already.\n":                                                              {DryRun: true, Same: 7},
		"Nothing to change. 1 was as the file has it already.\n":                                                                {Same: 1},
		"added group a\nremoved group b\n\n1 added and 1 removed.\n":                                                            {Changes: []change{one, other}},
		"add group a\nremove group b\n\n1 to add and 1 to remove. 1 is as the file has it already. Nothing has been changed.\n": {DryRun: true, Same: 1, Changes: []change{one, other}},
	} {
		check.Equal(t, "how it reads", r.String(), want)
	}
}

// Of a great many there are some to go by, and how many more there are.
func TestAListThatFillsAScreenIsCut(t *testing.T) {
	t.Parallel()
	r := &report{}
	for i := range 25 {
		r.OwnDisk = append(r.OwnDisk, fmt.Sprintf("web%02d", i))
	}
	check.Contains(t, r.String(), "anything: web00, web01,")
	check.Contains(t, r.String(), "web18, web19 and 5 more. With")
	check.Fails(t, inventoryfile.WouldInstall(r.OwnDisk), "web19 and 5 more would install the next time they boot, which wipes their disks")
	check.Equal(t, "what is said of one", inventoryfile.WouldInstall{"web01"}.Error(), "web01 would install the next time it boots, which wipes its disk")
}

// A variable can be a password, so what it is now is not said.
func TestAReportSaysWhatChangedAndNotToWhat(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.applied(read(t, `
install_defaults: {password: first-secret, same: a, gone: first-secret}
machines: [{name: web01, comment: first-secret, variables: {password: first-secret, same: a, lost: b}}]
`), options{})
	r := s.applied(read(t, `
install_defaults: {password: second-secret, same: a, more: second-secret}
machines:
  - name: web01
    comment: second-secret
    variables: {password: second-secret, same: a, empty: ""}
    interfaces: [{name: eth0, vlan: 5, primary: yes}, {name: eth1}]
`), options{})
	check.Equal(t, "what was done", did(r),
		"changed machine web01: comment, variables.empty, variables.lost, variables.password, interfaces.eth0.vlan, interfaces.eth0.primary, interfaces.eth1\n"+
			"changed install defaults: gone, more, password")
	check.Lacks(t, r.String(), "secret")
}
