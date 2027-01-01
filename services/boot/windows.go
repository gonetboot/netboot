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

package boot

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/names"
)

// StartWith is the winpeshl.ini that has Windows PE run install.cmd, and not what it would
// have run.
const StartWith = "[LaunchApps]\r\n\"install.cmd\"\r\n"

// windowsPE starts Windows PE, which is no kernel: wimboot is one, and makes a disk for it of
// the files that it is given. Each needs the name that Windows looks for, or it would be
// called what its address is.
func (s *Sent) windowsPE() []string {
	given := maps.Clone(s.Entry.Files)
	loader := cmp.Or(given["wimboot"], "/media/ipxe/wimboot")
	if given["wimboot"] == "" && s.Entry.Arch == models.ArchAArch64 {
		loader = "/media/ipxe/wimboot.arm64"
	}
	delete(given, "wimboot")

	// What a boot entry brings itself takes the place of ours.
	if s.Answers.Installs() {
		for _, name := range []string{"winpeshl.ini", "install.cmd", "netboot-fetch.exe", "netboot-drivers.zip"} {
			given[name] = cmp.Or(given[name], s.answersAt()+"/"+name)
		}
	}
	order := slices.DeleteFunc(slices.Sorted(maps.Keys(given)), func(name string) bool {
		return slices.Contains(models.WindowsFiles, name)
	})
	kernel := "kernel " + s.at(loader)
	if s.Entry.WimbootArgs != "" {
		kernel += " " + s.Entry.WimbootArgs
	}
	lines := []string{kernel}
	for _, name := range append(order, models.WindowsFiles...) {
		if given[name] != "" { // Not every processor needs all of them.
			lines = append(lines, "initrd --name "+name+" "+s.at(given[name])+" "+name)
		}
	}
	return append(lines, "boot"+s.orSays())
}

// Fetcher is the program that Windows PE fetches the image of Windows with, by its name among
// the tools of this server. There is one for each processor.
func (s *Sent) Fetcher() (tools fs.FS, name string, err error) {
	if err := s.isWindows(); err != nil {
		return nil, "", err
	}
	name = "netboot-fetch-" + string(s.Entry.Arch) + ".exe"
	if _, err := fs.Stat(s.by.tools, name); err != nil {
		return nil, "", apierr.Invalid("This server has no netboot-fetch for %s, which Windows PE needs to fetch the rest with.", s.Entry.Arch)
	}
	return s.by.tools, name, nil
}

// noDrivers is an archive with nothing in it.
var noDrivers = append([]byte("PK\x05\x06"), make([]byte, 18)...)

// Drivers is what Windows PE is given along for network cards that only the Windows it installs
// has a driver for (see images.NetworkDrivers), and all the drivers that people have added. There
// is an archive in any case, and an error may be beside it. iPXE starts nothing when something is
// missing, and most machines need no driver.
func (s *Sent) Drivers() ([]byte, error) {
	if err := s.isWindows(); err != nil {
		return nil, err
	}
	number := 1 // the first there is
	if chosen, ok := s.values["windows_image"].(string); ok && chosen != "" {
		number, _ = strconv.Atoi(chosen) // What is no number is no image, and that is said.
	}
	wim := s.Entry.Files["boot.wim"]
	archive, err := s.by.drivers(wim, number)
	if len(archive) == 0 {
		archive = noDrivers
	}
	build := 0
	if has, err := s.by.editions(wim); err == nil { // What is wrong with the image is in the other error.
		one, _ := images.FindEdition(has, strconv.Itoa(number))
		build = one.Build
	}
	archive, left := s.by.added(archive, s.Entry.Arch, build)
	return archive, errors.Join(err, left)
}

func (s *Sent) isWindows() error {
	if s.Entry.Method == models.MethodWindows {
		return nil
	}
	return apierr.NotFound("%s boots %s, which is no Windows.", s.Machine.Name, s.Entry.Name)
}

// InstallCmd is what Windows PE runs once it has started, which is the whole install. It is a
// snippet, so that it can be read and changed like all the rest that a machine is sent.
func (s *Sent) InstallCmd(ctx context.Context) (string, error) {
	if err := s.isWindows(); err != nil {
		return "", err
	}
	if s.wrong != nil {
		return "", s.wrong
	}
	text, err := s.fill(ctx, "What Windows PE runs", `{% include "`+library.WindowsInstall+`" %}`)
	// A batch file does not always find its own labels without these.
	return strings.ReplaceAll(text, "\n", "\r\n"), err
}

// windows tells templates where the rest of the image is, which is beside what Windows PE
// starts from, and which of the systems in it was chosen.
func (s *Sent) windows() error {
	wim := s.Entry.Files["boot.wim"]
	s.values["windows_sources"], _, _ = strings.CutLast(s.at(wim), "/")
	if !s.Answers.Installs() {
		return nil // Its own setup asks somebody.
	}
	chosen := strings.TrimSpace(s.Variables["windows_image"].Value)
	if chosen == "" {
		return nil // The first there is.
	}
	has, err := s.by.editions(wim)
	if err != nil {
		return err
	}
	s.values["windows_image"], s.wrong = edition(s.Entry.Name, chosen, has)
	return nil
}

// edition is the number of what was chosen, which is what the tools of Windows are told. They
// would find out as well that there is none, once the disk is wiped and the image fetched.
func edition(entry, chosen string, has []images.Edition) (string, error) {
	if one, found := images.FindEdition(has, chosen); found {
		return strconv.Itoa(one.Number), nil
	}
	if len(has) == 0 {
		if _, err := strconv.ParseUint(chosen, 10, 16); err == nil {
			return chosen, nil // of an image that is somewhere else, and whoever set it has seen it
		}
		return "", apierr.Invalid("windows_image is “%s”, and the image of %s is not on this server to look that up. It takes a number then.", chosen, entry)
	}
	titles := make([]string, len(has))
	for i, one := range has {
		titles[i] = one.Title
	}
	return "", apierr.Invalid("windows_image is “%s”, and %s has no such edition. It has %s.", chosen, entry, names.Some(titles))
}
