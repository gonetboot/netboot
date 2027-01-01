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

package drivers_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/drivers"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

// card is what the maker of a network card writes for Windows, for the processors that it is told.
func card(targets string) string {
	var devices strings.Builder
	for target := range strings.SplitSeq(targets, ", ") {
		_, _ = fmt.Fprintf(&devices, "[Cards.%s]\n%%Card%% = card.ndi, PCI\\VEN_1AF4&DEV_1000\n", target)
	}
	return strings.ReplaceAll(`; a card
[Version]
Signature   = "$Windows NT$"
Class       = Net
ClassGuid   = {4D36E972-E325-11CE-BFC1-08002BE10318} ; as Windows has it
Provider    = %Maker%
CatalogFile = card.cat
DriverVer   = 07/22/2000,1.2.3.4

[Manufacturer]
%Maker% = Cards, `+targets+`

`+devices.String()+`
[card.ndi]
CopyFiles = files, @told.dll
[files]
card.sys,,,2
renamed.dll, original.dll

[SourceDisksNames]
1 = %Disk%,,,""
[SourceDisksNames.amd64]
2 = %Disk%,,,\Parts
[SourceDisksFiles]
card.sys = 1
told.dll = 1
never.pdb = 1
[SourceDisksFiles.amd64]
original.dll = 2, x64

[Strings]
Maker = "Cards, Inc."
Card  = "A ""fast"" card; with a name"
Disk  = "Disk"
`, "\n", "\r\n")
}

// with is a driver in a folder, with all that it needs.
func with(folder, targets, version string) map[string]string {
	return map[string]string{
		folder + "Card.INF": strings.ReplaceAll(card(targets), "1.2.3.4", version), folder + "card.cat": "signed", folder + "CARD.SYS": "the program " + version,
		folder + "told.dll": "a part", folder + "Parts/x64/original.dll": "another", folder + "readme.txt": "Read me.",
	}
}

// loose is one whose files are all beside it, as somebody chooses them in a folder.
func loose(targets, version string) map[string]string {
	files := with("", targets, version)
	files["Card.INF"] = strings.NewReplacer(`\Parts`, "", "2, x64", "2").Replace(files["Card.INF"])
	files["original.dll"] = files["Parts/x64/original.dll"]
	delete(files, "Parts/x64/original.dll")
	return files
}

func zipped(files map[string]string) []byte {
	var archive bytes.Buffer
	to := zip.NewWriter(&archive)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file, _ := to.Create(name)
		_, _ = io.WriteString(file, files[name])
	}
	_ = to.Close()
	return archive.Bytes()
}

func all(files ...map[string]string) map[string]string {
	together := map[string]string{}
	for _, some := range files {
		maps.Copy(together, some)
	}
	return together
}

// store is one, and the folder that it is in.
type store struct {
	*testing.T
	*drivers.Store
	data string
}

func open(t *testing.T) store {
	t.Helper()
	data := t.TempDir()
	return store{t, check.Must[*drivers.Store](t)(drivers.Open(data)), data}
}

// takes sends it files, as somebody does.
func (s store) takes(files map[string]string) (ids []string, left []drivers.Left, err error) {
	names := slices.Sorted(maps.Keys(files))
	ids, left, err = s.Receive(s.Context(), func() (drivers.Part, error) {
		if len(names) == 0 {
			return drivers.Part{}, io.EOF
		}
		name := names[0]
		names = names[1:]
		return drivers.Part{Name: name, Reader: strings.NewReader(files[name])}, nil
	})
	rest := check.Must[[]os.DirEntry](s)(os.ReadDir(filepath.Join(s.data, "incoming")))
	check.Equal(s, "what is left of what was sent", len(rest), 0)
	return ids, left, err
}

func (s store) here() []drivers.Driver {
	s.Helper()
	return check.Must[[]drivers.Driver](s)(s.All())
}

// given is what Windows PE is given, by where it is.
func (s store) given(arch models.Arch, build int) map[string]string {
	s.Helper()
	archive := check.Must[[]byte](s)(s.With(zipped(map[string]string{"System32/drivers/own.sys": "of Windows"}), arch, build))
	from := check.Must[*zip.Reader](s)(zip.NewReader(bytes.NewReader(archive), int64(len(archive))))
	files := map[string]string{}
	for _, file := range from.File {
		files[file.Name] = string(check.Must[[]byte](s)(fs.ReadFile(from, file.Name)))
	}
	check.Equal(s, "what was there before", files["System32/drivers/own.sys"], "of Windows")
	delete(files, "System32/drivers/own.sys")
	return files
}

const forPCs, forBoth = "NTamd64.10.0", "NTamd64.10.0, NTarm64.10.0...16299"

func TestADriverForEachWindows(t *testing.T) {
	t.Parallel()
	s := open(t)
	ids, left, err := s.takes(map[string]string{"cards.zip": string(zipped(all(
		with("Cards/w7/amd64/", "NTamd64.6.1", "0.7"), with("Cards/w10/amd64/", forPCs, "1.0"), with("Cards/2k19/amd64/", forPCs, "1.0"),
		with("Cards/2k25/amd64/", forPCs, "2.5"), with("Cards/2k25/x86/", "NTx86.10.0", "2.5"),
		map[string]string{
			"autorun.inf": "[autorun]\nopen=setup.exe", "Cards/2k25/other/": "",
			"Cards/unsigned/disk.inf": strings.ReplaceAll(card(forPCs), "CatalogFile = card.cat", ""),
		},
	)))})
	check.OK(t, err)
	check.Equal(t, "what was taken", ids, []string{"cards-inc-card"})
	check.Equal(t, "what was not", left, []drivers.Left{{Name: "disk.inf", Why: "Nobody has signed it, and Windows takes no such driver."}})

	here := s.here()
	check.Equal(t, "how many there are", len(here), 1)
	one := here[0]
	check.Equal(t, "what it is", []any{one.ID, one.Name, one.Title, one.Maker, one.Kind}, []any{"cards-inc-card", "card.inf", `A "fast" card; with a name`, "Cards, Inc.", drivers.Network})
	type variant struct {
		since   int
		version string
	}
	var variants []variant
	for _, v := range one.Variants {
		variants = append(variants, variant{v.Since, v.Version})
		check.Equal(t, "the day of it", v.Date, time.Date(2000, 7, 22, 0, 0, 0, 0, time.UTC))
		check.Equal(t, "its processors", v.Arches, []models.Arch{models.ArchX8664})
		check.True(t, "it has a size", v.Bytes > 500)
	}
	check.Equal(t, "the Windows that there is one for, where those for older ones are in no use", variants, []variant{{26100, "2.5"}, {10240, "1.0"}})

	const at = "netboot-drivers/first/cards-inc-card-0/"
	newest := s.given(models.ArchX8664, 26100)
	check.Equal(t, "the files that Windows PE is given", slices.Sorted(maps.Keys(newest)), []string{at + "Parts/x64/original.dll", at + "card.cat", at + "card.inf", at + "card.sys", at + "told.dll"})
	check.Equal(t, "the one for the newest Windows", newest[at+"card.sys"], "the program 2.5")
	check.Equal(t, "the one for a Windows before that", s.given(models.ArchX8664, 20348)[at+"card.sys"], "the program 1.0")
	check.Equal(t, "what there is for one that nobody knows the build of", len(s.given(models.ArchX8664, 0)), 10)
	check.Equal(t, "what there is for one that is older than all of them", len(s.given(models.ArchX8664, 7600)), 0)
	check.Equal(t, "what there is for another processor", len(s.given(models.ArchAArch64, 26100)), 0)
}

// This is how the disc of VMware Tools has the driver of its disk controller.
func TestADriverWhoseMakerGotAnotherName(t *testing.T) {
	t.Parallel()
	s := open(t)
	by := func(maker string, files map[string]string) map[string]string {
		for name, text := range files {
			files[name] = strings.ReplaceAll(text, "Cards, Inc.", maker)
		}
		return files
	}
	disc := string(zipped(all(
		with("Win10/amd64/", "NTamd64.10.0...20124", "3.0"), with("Win8/amd64/", "NTamd64.6.2", "2.0"),
		by("Cards of Old", with("Win7/amd64/", "NTamd64.6.1", "1.0")),
	)))
	for range 2 {
		ids, left, err := s.takes(map[string]string{"tools.zip": disc})
		check.OK(t, err)
		check.Equal(t, "what was taken", ids, []string{"cards-inc-card"})
		check.Equal(t, "what was not", len(left), 0)
	}
	const program = "netboot-drivers/first/cards-inc-card-0/card.sys"
	check.Equal(t, "how many there are for one Windows and another", len(s.here()[0].Variants), 2)
	check.Equal(t, "the one for the newest", s.given(models.ArchX8664, 26100)[program], "the program 3.0")
	check.Equal(t, "the one for a Windows before that", s.given(models.ArchX8664, 17763)[program], "the program 2.0")

	ids, _, err := s.takes(map[string]string{"new.zip": string(zipped(by("Cards of Late", with("Win11/", forPCs, "4.0"))))})
	check.OK(t, err)
	check.Equal(t, "what a newer one of the same card is", ids, []string{"cards-inc-card"})
	check.Equal(t, "who it is by now", s.here()[0].Maker, "Cards of Late")

	another := by("Other Cards", with("", forPCs, "5.0"))
	another["Card.INF"] = strings.ReplaceAll(another["Card.INF"], "DEV_1000", "DEV_2000")
	ids, _, err = s.takes(map[string]string{"another.zip": string(zipped(another))})
	check.OK(t, err)
	check.Equal(t, "what one is that only has the same name", ids, []string{"other-cards-card"})
}

func TestOneTakesThePlaceOfAnOlderOne(t *testing.T) {
	t.Parallel()
	s := open(t)
	for _, version := range []string{"1.0", "1.0", "1.1"} { // The same can be sent twice.
		_, _, err := s.takes(loose(forBoth, version))
		check.OK(t, err)
		here := s.here()
		check.Equal(t, "how many there are", []int{len(here), len(here[0].Variants)}, []int{1, 1})
		check.Equal(t, "which it is", here[0].Variants[0].Version, version)
	}
	v := s.here()[0].Variants[0]
	check.Equal(t, "what it is for", []any{v.Since, v.Arches}, []any{16299, []models.Arch{models.ArchX8664, models.ArchAArch64}})

	check.Code(t, s.Remove("another"), apierr.CodeNotFound)
	check.Code(t, s.Remove(".."), apierr.CodeNotFound)
	check.OK(t, s.Remove("cards-inc-card"))
	check.Equal(t, "what is left", len(s.here()), 0)
	check.Equal(t, "what Windows PE is given then", len(s.given(models.ArchX8664, 26100)), 0)
}

func TestDriversOnADisc(t *testing.T) {
	t.Parallel()
	s := open(t)
	other := strings.NewReplacer("Net\r\n", "HIDClass\r\n", "4D36E972", "745A17A0", "card.cat", "Input.cat", "%Maker%", `"Others"`, "%Card%", "%Missing%").Replace(card(forPCs))
	files := with("cards/", forPCs, "1.0")
	files["input/input.inf"] = other
	for _, name := range []string{"card.sys", "told.dll", "input.cat", "parts/x64/original.dll"} {
		files["input/"+name] = "a part"
	}
	ids, left, err := s.takes(map[string]string{"Cards.ISO": string(disc.Linux.Image(files))})
	check.OK(t, err)
	check.Equal(t, "what was taken", ids, []string{"cards-inc-card", "others-input"})
	check.Equal(t, "what was not", len(left), 0)
	here := s.here()
	check.Equal(t, "the names, where one has none but that of its file", []string{here[0].Title, here[1].Title}, []string{`A "fast" card; with a name`, "input.inf"})
	check.Equal(t, "what the other one is", here[1].Kind, drivers.Other)
	_, later := s.given(models.ArchX8664, 26100)["netboot-drivers/later/others-input-0/input.inf"]
	check.True(t, "only the Windows that is installed gets that one", later)
}

func TestWhatIsNoDriver(t *testing.T) {
	t.Parallel()
	lacking := func(name string) map[string]string {
		files := loose(forPCs, "1.0")
		delete(files, name)
		return files
	}
	outside := loose(forPCs, "1.0")
	outside["Card.INF"] = strings.ReplaceAll(outside["Card.INF"], "original.dll = 2", `original.dll = 2, ..\..`)
	for name, c := range map[string]struct {
		files map[string]string
		why   string
	}{
		"nothing":                    {nil, "There is no driver in this"},
		"something else":             {map[string]string{"setup.exe": "MZ", "autorun.inf": "[autorun]\nopen=setup.exe"}, "A setup program has to be unpacked first."},
		"no ZIP":                     {map[string]string{"cards.zip": "PK"}, "cards.zip cannot be read. It is no ZIP file"},
		"no image of a disc":         {map[string]string{"cards.iso": "CD001"}, "cards.iso cannot be read. It is not the image of a disc"},
		"one without its program":    {lacking("CARD.SYS"), "Card.INF: It needs card.sys, which is not beside it."},
		"one without its signature":  {lacking("card.cat"), "It needs card.cat, which is not beside it."},
		"one for 32 bits":            {loose("NTx86.10.0", "1.0"), "It is not for Windows with 64 bits."},
		"one that needs what is not": {outside, "It needs a file that is outside of its folder."},
	} {
		s := open(t)
		ids, _, err := s.takes(c.files)
		check.Code(t, err, apierr.CodeInvalid)
		check.Contains(t, name+": "+err.Error(), c.why)
		check.Equal(t, "what was taken of "+name, []int{len(ids), len(s.here())}, []int{0, 0})
	}
}

func TestADriverThatWindowsPEHasNoRoomFor(t *testing.T) {
	t.Parallel()
	s := open(t)
	var uploads []drivers.Upload
	folder := t.TempDir()
	for name, text := range loose(forPCs, "1.0") {
		at := filepath.Join(folder, filepath.Base(name))
		check.OK(t, os.WriteFile(at, []byte(text), 0o600))
		uploads = append(uploads, drivers.Upload{Name: name, Path: at})
	}
	check.OK(t, os.Truncate(filepath.Join(folder, "CARD.SYS"), 100<<20))
	_, _, err := s.Take(t.Context(), uploads)
	check.Fails(t, err, "It has more than 100 MB")

	stopped, stop := context.WithCancel(t.Context())
	stop()
	_, _, err = s.Take(stopped, uploads)
	check.True(t, "it stops when nobody waits any more", errors.Is(err, context.Canceled))
}

func TestAnUploadThatBreaksOff(t *testing.T) {
	t.Parallel()
	s := open(t)
	broken := errors.New("the line is dead")
	_, _, err := s.Receive(t.Context(), func() (drivers.Part, error) { return drivers.Part{}, broken })
	check.True(t, "between two files", errors.Is(err, broken))
	_, _, err = s.Receive(t.Context(), func() (drivers.Part, error) {
		return drivers.Part{Name: "cards.zip", Reader: io.MultiReader(strings.NewReader("PK"), failing{broken})}, nil
	})
	check.True(t, "in one", errors.Is(err, broken))
	check.Equal(t, "what is left of it", len(check.Must[[]os.DirEntry](t)(os.ReadDir(filepath.Join(s.data, "incoming")))), 0)
}

type failing struct{ why error }

func (f failing) Read([]byte) (int, error) { return 0, f.why }

// Whatever somebody has put into the folder by hand, the rest of it can be used.
func TestAFolderWithOtherThingsInIt(t *testing.T) {
	t.Parallel()
	s := open(t)
	_, _, err := s.takes(loose(forPCs, "1.0"))
	check.OK(t, err)
	for _, name := range []string{"drivers/[odd/1-a/x.inf", "drivers/by-hand/card/card.inf", "drivers/.DS_Store"} {
		at := filepath.Join(s.data, filepath.FromSlash(name))
		check.OK(t, os.MkdirAll(filepath.Dir(at), 0o750))
		check.OK(t, os.WriteFile(at, []byte("x"), 0o600))
	}
	check.Equal(t, "how many there are", len(s.here()), 1)
	check.Equal(t, "how many files Windows PE is given", len(s.given(models.ArchX8664, 26100)), 5)
}

func TestAStoreThatCannotBeRead(t *testing.T) {
	t.Parallel()
	s := open(t)
	_, _, err := s.takes(loose(forPCs, "1.0"))
	check.OK(t, err)
	archive := []byte("no archive")
	got, err := s.With(archive, models.ArchX8664, 26100)
	check.Fails(t, err)
	check.Equal(t, "what there is all the same", string(got), "no archive")

	check.OK(t, os.RemoveAll(filepath.Join(s.data, "drivers")))
	_, err = s.All()
	check.True(t, "that there is no folder", errors.Is(err, fs.ErrNotExist))
	check.True(t, "that there is none to remove one from", errors.Is(s.Remove("x"), fs.ErrNotExist))
	check.OK(t, os.RemoveAll(filepath.Join(s.data, "incoming")))
	_, _, err = s.Receive(t.Context(), nil)
	check.True(t, "that there is none for what is sent", errors.Is(err, fs.ErrNotExist))
	_, _, err = s.Take(t.Context(), nil)
	check.Code(t, err, apierr.CodeInvalid)

	check.OK(t, os.WriteFile(filepath.Join(s.data, "drivers"), nil, 0o600))
	_, err = drivers.Open(s.data)
	check.Fails(t, err)
}
