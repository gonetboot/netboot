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

package models_test

import (
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func ip(text string) models.IP { return models.IP{Addr: netip.MustParseAddr(text)} }

// fleet is a row of every table about machines, with something in every column.
type fleet struct {
	Network  models.Network
	Lease    models.Lease
	Template models.Template
	Snippet  models.Snippet
	Entry    models.BootEntry
	Media    models.Media
	Group    models.Group
	Machine  models.Machine
	Stranger models.Stranger
	Install  models.Install
	Event    models.Event
}

func ofEverything(t *testing.T, gdb *gorm.DB) *fleet {
	t.Helper()
	at := time.Date(2000, time.December, 23, 14, 28, 2, 123e6, time.UTC)
	long := strings.Repeat("é", models.BodySize/2)
	told := map[string]string{"packages": "htop nginx", "motto": "“Grüße”"}
	f := &fleet{
		Network: models.Network{
			Name: "Servers", Comment: "Racks 1 to 4", Subnet: models.Subnet{Prefix: netip.MustParsePrefix("10.20.0.0/24")},
			Gateway: ip("10.20.0.1"), NameServers: []string{"10.20.0.53", "10.20.0.54"}, Domain: "example.net", MTU: 9000,
			RangeFrom: ip("10.20.0.150"), RangeTo: ip("10.20.0.199"),
		},
		Template: models.Template{Name: "debian-preseed", Comment: "For Debian", Format: models.FormatPreseed, Body: long, Starter: "debian-preseed"},
		Snippet:  models.Snippet{Name: "find-disk", Comment: "Which disk", Format: models.FormatAny, Body: long, Starter: "find-disk"},
		Stranger: models.Stranger{MAC: "9c:6b:00:1e:42:a7", Address: ip("10.20.0.151"), Times: 3, FirstAt: at, LastAt: at},
	}
	save := func(row any) {
		t.Helper()
		check.OK(t, gdb.Omit("Network", "Template", "BootEntry", "Group", "Machine").Create(row).Error)
	}
	save(&f.Network)
	save(&f.Stranger)
	f.Lease = models.Lease{
		NetworkID: f.Network.ID, Address: ip("10.20.0.151"), MAC: "9c:6b:00:1e:42:a7", Hostname: "localhost",
		State: models.LeaseTaken, ExpiresAt: at,
	}
	save(&f.Lease)
	save(&f.Template)
	save(&f.Snippet)
	f.Entry = models.BootEntry{
		Name: "Debian 13", Slug: "debian-13-x86_64", Description: "The stable one", Icon: "debian", Arch: models.ArchX8664,
		Method: models.MethodLinux, Kernel: "/media/debian/vmlinuz", Initrds: []string{"/media/debian/initrd.gz", "/media/firmware.gz"},
		Shim: "/media/debian/shim.efi", Cmdline: "auto=true", Files: map[string]string{"bcd": "/media/windows/bcd"}, WimbootArgs: "pause",
		Image: "/media/memtest.iso", Script: long, TemplateID: &f.Template.ID, Variables: told,
	}
	save(&f.Entry)
	f.Media = models.Media{
		Name: "Debian 13", Slug: "debian-13-x86_64", System: "debian", Version: "13", Arch: models.ArchX8664, Icon: "debian",
		Origin: models.Origin{Source: models.MediaAddress, From: "https://files.example.net/debian.iso", By: "alice"},
		Files:  812, Bytes: 5 << 30, Note: "The image does not say which version it is.",
		State: models.MediaFailed, Reason: "The other side closed the connection.",
		Again: &models.Origin{Source: models.MediaUpload, From: "debian.iso", By: "ben"},
		Came:  3 << 30, All: 6 << 30, StartedAt: at, EndedAt: &at,
	}
	save(&f.Media)
	f.Group = models.Group{
		Name: "Web servers", Description: "The front ends", BootEntryID: &f.Entry.ID, Cmdline: "console=ttyS0,115200",
		Variables: told, Paused: true,
	}
	save(&f.Group)
	f.Machine = models.Machine{
		Name: "web01", Comment: "Rack 1, unit 12", Stage: models.StageProduction, Hostname: "www.example.net",
		GroupID: &f.Group.ID, BootEntryID: &f.Entry.ID, Cmdline: "quiet", Variables: told, NextBoot: models.BootSystem,
		Token: "a token", BootloaderAt: &at, LastBootAt: &at,
		Interfaces: []models.Interface{
			{
				Name: "eno1", MAC: "52:54:00:4a:10:0b", Address: ip("10.20.0.21"), Fixed: true, Gateway: ip("10.20.0.2"), MTU: 1400,
				DNSName: "www.example.net", VLAN: 20, IPv6Address: ip("2001:db8::21"), IPv6Prefix: 64, IPv6Gateway: ip("2001:db8::1"),
				Primary: true,
			},
			{Name: "eno2"},
		},
	}
	save(&f.Machine)
	f.Install = models.Install{
		MachineID: &f.Machine.ID, BootEntryID: &f.Entry.ID, System: "Debian 13", BootloaderAt: &at, StartedAt: at, AnsweredAt: &at,
		EndedAt: &at, RestartedAt: &at, Outcome: models.OutcomeStopped, Reason: "It found no disk.",
	}
	save(&f.Install)
	f.Event = models.Event{
		At: at, Kind: models.EventStopped, MachineID: &f.Machine.ID, MAC: "52:54:00:4a:10:0b", Address: ip("10.20.0.21"),
		Person: "alice", System: "Debian 13", Detail: "It found no disk.", Seconds: 420,
	}
	save(&f.Event)
	return f
}

func TestWhatIsKeptIsWhatComesBack(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	kept := ofEverything(t, gdb)

	var read fleet
	rows := reflect.ValueOf(&read).Elem()
	for i := range rows.NumField() {
		row := rows.Field(i).Addr().Interface()
		if err := gdb.Take(row).Error; err != nil {
			t.Fatalf("%T: %v", row, err)
		}
		if machine, ok := row.(*models.Machine); ok {
			check.OK(t, gdb.Where("machine_id = ?", machine.ID).Order("id").Find(&machine.Interfaces).Error)
		}
		name := rows.Type().Field(i).Name
		want := reflect.ValueOf(kept).Elem().Field(i)
		for c := range want.NumField() {
			column := name + "." + want.Type().Field(c).Name
			check.Equal(t, column, rows.Field(i).Field(c).Interface(), want.Field(c).Interface())
			// What a row points at is not read with it.
			if v := want.Field(c); v.IsZero() && v.Kind() != reflect.Pointer && v.Kind() != reflect.Struct {
				t.Errorf("%s is not filled in, so nothing is known about it", column)
			}
		}
	}
}

func TestWhatGoesWithWhat(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	kept := ofEverything(t, gdb)
	count := func(row any) (n int64) {
		t.Helper()
		check.OK(t, gdb.Model(row).Count(&n).Error)
		return n
	}

	for name, row := range map[string]any{
		"an answer file that an entry has": &kept.Template, "an entry that a group boots": &kept.Entry, "a group with a machine": &kept.Group,
	} {
		if err := gdb.Delete(row).Error; !db.IsForeignKeyViolation(err) {
			t.Errorf("%s was deleted, or was not for another reason: %v", name, err)
		}
	}

	check.OK(t, gdb.Delete(&kept.Network).Error)
	check.Equal(t, "leases of a network that is gone", count(&models.Lease{}), int64(0))

	check.OK(t, gdb.Delete(&kept.Machine).Error)
	check.Equal(t, "interfaces of a machine that is gone", count(&models.Interface{}), int64(0))
	check.Equal(t, "and what happened to it", count(&models.Event{}), int64(0))
	check.OK(t, gdb.Delete(&kept.Group).Error)
	check.OK(t, gdb.Delete(&kept.Entry).Error)

	var left models.Install
	check.OK(t, gdb.Take(&left).Error)
	check.True(t, "that it was installed still counts", left.MachineID == nil && left.BootEntryID == nil && left.System == "Debian 13")
}

func TestInterfacesStayInTheOrderInWhichTheyWereAdded(t *testing.T) {
	t.Parallel()
	one := models.Machine{Interfaces: []models.Interface{{ID: 2, Name: "eno2"}, {ID: 3, Name: "eno3"}, {ID: 1, Name: "eno1"}}}
	check.OK(t, one.AfterFind(nil)) // which GORM calls
	check.Equal(t, "the first and the last", []string{one.Interfaces[0].Name, one.Interfaces[2].Name}, []string{"eno1", "eno3"})
}

func TestOneAddressIsOfOneMachine(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	kept := ofEverything(t, gdb)
	for name, other := range map[string]models.Interface{
		"the same name":    {MachineID: kept.Machine.ID, Name: "eno1"},
		"the same MAC":     {MachineID: kept.Machine.ID, Name: "eno3", MAC: "52:54:00:4a:10:0b"},
		"the same address": {MachineID: kept.Machine.ID, Name: "eno3", Address: ip("10.20.0.21")},
	} {
		if err := gdb.Create(&other).Error; !db.IsDuplicateKey(err) {
			t.Errorf("%s was taken twice, or was refused for another reason: %v", name, err)
		}
	}
	check.OK(t, gdb.Create(&models.Interface{MachineID: kept.Machine.ID, Name: "eno3"}).Error) // Nor is a second one without either.

	twice := models.Lease{NetworkID: kept.Network.ID, Address: ip("10.20.0.152"), MAC: kept.Lease.MAC, State: models.LeaseOffered, ExpiresAt: db.Now()}
	if err := gdb.Omit("Network").Create(&twice).Error; !db.IsDuplicateKey(err) {
		t.Errorf("one machine has two addresses on a network, or not for another reason: %v", err)
	}
}

func TestWhatANetworkGivesOut(t *testing.T) {
	t.Parallel()
	none := models.Network{}
	check.True(t, "none of them", !none.GivesOut() && !none.InRange(netip.MustParseAddr("10.20.0.150")))
	some := models.Network{RangeFrom: ip("10.20.0.150"), RangeTo: ip("10.20.0.199")}
	for address, want := range map[string]bool{
		"10.20.0.149": false, "10.20.0.150": true, "10.20.0.160": true, "10.20.0.199": true, "10.20.0.200": false,
	} {
		check.Equal(t, address, some.InRange(netip.MustParseAddr(address)), want)
	}
}

func TestALeaseHasAnEnd(t *testing.T) {
	t.Parallel()
	now := time.Now()
	check.True(t, "it is over", !models.Lease{ExpiresAt: now}.Active(now))
	check.True(t, "it is not", models.Lease{ExpiresAt: now.Add(time.Second)}.Active(now))
}

func TestWhatABootEntryLacks(t *testing.T) {
	t.Parallel()
	windows := map[string]string{"bootmgr": "/m/bootmgr", "bcd": "/m/bcd", "boot.sdi": "/m/boot.sdi"}
	for name, c := range map[string]struct {
		entry models.BootEntry
		want  []string
	}{
		"no kernel":            {models.BootEntry{Method: models.MethodLinux, Initrds: []string{"/m/initrd"}}, []string{"kernel"}},
		"a kernel by itself":   {models.BootEntry{Method: models.MethodLinux, Kernel: "/m/vmlinuz"}, nil},
		"one file of four":     {models.BootEntry{Method: models.MethodWindows, Files: windows}, []string{"boot.wim"}},
		"none of the four":     {models.BootEntry{Method: models.MethodWindows}, models.WindowsFiles},
		"none of three on Arm": {models.BootEntry{Method: models.MethodWindows, Arch: models.ArchAArch64}, []string{"bcd", "boot.sdi", "boot.wim"}},
		"no image":             {models.BootEntry{Method: models.MethodImage}, []string{"image"}},
		"an image":             {models.BootEntry{Method: models.MethodImage, Image: "/m/a.iso"}, nil},
		"no script":            {models.BootEntry{Method: models.MethodScript}, []string{"script"}},
		"a script of its own":  {models.BootEntry{Method: models.MethodScript, Script: "#!ipxe"}, nil},
		"the kernel of others": {models.BootEntry{Method: models.MethodImage, Kernel: "/m/vmlinuz"}, []string{"image"}},
	} {
		check.Equal(t, name, c.entry.Lacks(), c.want)
	}
}

func TestWhereASystemComesFrom(t *testing.T) {
	t.Parallel()
	mirror, upload := models.Origin{Source: models.MediaMirror}, models.Origin{Source: models.MediaUpload, By: "ben"}
	check.Equal(t, "the first time", models.Media{Origin: mirror}.Coming(), mirror)
	check.Equal(t, "from somewhere else, once it is here", models.Media{Origin: mirror, Again: &upload}.Coming(), upload)
	check.True(t, "there is nothing of it yet", !models.Media{Came: 5}.Here())
	check.True(t, "there is", models.Media{Files: 2}.Here())
}

func TestHowLongAnInstallTook(t *testing.T) {
	t.Parallel()
	began := time.Now()
	ended := began.Add(7 * time.Minute)
	check.Equal(t, "one that ended", models.Install{StartedAt: began, EndedAt: &ended}.Took(), 7*time.Minute)
	check.Equal(t, "one that did not", models.Install{StartedAt: began}.Took(), time.Duration(0))
}

// Two accounts of one person would each let them do something else.
func TestASourceKnowsNobodyTwice(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	one, other := strings.Repeat("0", 63)+"1", strings.Repeat("0", 63)+"2"
	for _, u := range []struct {
		name    string
		source  models.Source
		subject *string
		twice   bool
	}{
		{"alice", models.SourceLocal, nil, false},
		{"dmitri", models.SourceLocal, nil, false},
		{"ben", models.SourceOIDC, &one, false},
		{"carla", models.SourceOIDC, &other, false},
		{"ben.o", models.SourceSAML, &one, false}, // Another source may call somebody else the same.
		{"benjamin", models.SourceOIDC, &one, true},
	} {
		err := gdb.Create(&models.User{Username: u.name, Role: models.RoleViewer, Source: u.source, Subject: u.subject}).Error
		check.Equal(t, u.name+" is there already", db.IsDuplicateKey(err), u.twice)
		check.True(t, u.name+" was looked at", u.twice || err == nil)
	}
}
