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

package images_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
)

const (
	store     = "Windows/System32/DriverStore/FileRepository/"
	signed    = "Windows/System32/CatRoot/{F750E6C3-38EE-11D1-85E5-00C04FC295EE}/"
	database  = `DriverDatabase\`
	allCards  = database + `DeviceIds\{4d36e972-e325-11ce-bfc1-08002be10318}`
	aNetwork  = "\x72\xe9\x36\x4d\x25\xe3\xce\x11\xbf\xc1\x08\x00\x2b\xe1\x03\x18"
	aDisk     = "\x67\xe9\x36\x4d\x25\xe3\xce\x11\xbf\xc1\x08\x00\x2b\xe1\x03\x18"
	withCable = "[card.ndi]\r\n*IfType = 6 ; Ethernet\r\n"
)

// aWindows is one of the systems in an image, with the drivers that a test gives it.
type aWindows struct {
	files map[string]string
	keys  map[string]map[string]disc.Value
}

func newWindows() *aWindows {
	return &aWindows{
		files: map[string]string{"Windows/INF/": "", signed + "Nothing.cat": "of no drivers"},
		keys: map[string]map[string]disc.Value{
			allCards: {}, database + `DriverInfFiles`: nil, database + `DriverPackages`: nil, database + `DeviceIds\PCI`: nil,
		},
	}
}

// has gives it a driver, as Windows has one of its own.
func (w *aWindows) has(name, class, text string, cards ...string) *aWindows {
	in := name + "_amd64_0123456789abcdef"
	older, newer := sha1.Sum([]byte(text)), sha256.Sum256([]byte(text))
	maps.Copy(w.files, map[string]string{
		"Windows/INF/" + name: text, store + in + "/" + name: text,
		store + in + "/" + strings.TrimSuffix(name, ".inf") + ".sys": "the program of " + name,
		signed + "Some-Drivers-Package~1.cat":                        w.files[signed+"Some-Drivers-Package~1.cat"] + "|" + string(newer[:]),
		signed + "Older-Drivers-Package~1.cat":                       w.files[signed+"Older-Drivers-Package~1.cat"] + "|" + string(older[:]),
	})
	w.keys[database+`DriverInfFiles\`+name] = map[string]disc.Value{"Active": disc.Text(in)}
	w.keys[database+`DriverPackages\`+in] = map[string]disc.Value{
		"": disc.Text(name), "Version": {Kind: 3, Data: "\xff\xff\x09\x00\x00\x00\x00\x00" + class + "1.2.3.4."}, "SignerScore": {Kind: 4, Data: "\x03\x00\x00\x0d"},
	}
	for _, card := range append(cards, "") {
		key := allCards
		if card != "" {
			key = database + `DeviceIds\` + card
		}
		if w.keys[key] == nil {
			w.keys[key] = map[string]disc.Value{"other.inf": {Kind: 3, Data: "\x01\xff\x00\x00"}}
		}
		w.keys[key][name] = disc.Value{}
	}
	return w
}

func (w *aWindows) all() map[string]string {
	all := maps.Clone(w.files)
	all["Windows/System32/config/DRIVERS"] = disc.Hive(w.keys)
	return all
}

// drivers is what is in the archive for the system with this number, and what could not be.
func drivers(t testing.TB, tree images.Tree, number int) (map[string]string, error) {
	t.Helper()
	archive, err := images.NetworkDrivers(tree, number)
	in := check.Must[*zip.Reader](t)(zip.NewReader(bytes.NewReader(archive), int64(len(archive))))
	files := map[string]string{}
	for _, f := range in.File {
		body := check.Must[io.ReadCloser](t)(f.Open())
		files[f.Name] = string(check.Must[[]byte](t)(io.ReadAll(body)))
	}
	return files, err
}

func imageOf(t testing.TB, small map[string]string, systems ...map[string]string) images.Tree {
	t.Helper()
	return openPath(t, unpacked(t, map[string]string{
		"sources/boot.wim": disc.WIMOf(2, map[string]string{"Windows/INF/card.inf": ""}, small), "sources/install.wim": disc.WIMOf(0, systems...),
	}))
}

// narrow is text of Windows in letters of ours.
func narrow(t testing.TB, text string) string {
	t.Helper()
	units := make([]uint16, len(text)/2)
	for n := range units {
		units[n] = binary.LittleEndian.Uint16([]byte(text[2*n:]))
	}
	return string(utf16.Decode(units))
}

func TestWindowsPEIsGivenTheDriversThatOnlyWindowsHas(t *testing.T) {
	t.Parallel()
	small := map[string]string{"windows/inf/KNOWN.INF": "its own"}
	system := newWindows().
		has("card.inf", aNetwork, withCable, `PCI\VEN_15AD&DEV_07B0`, `PCI\VEN_15AD&DEV_07B1`).
		has("wide.inf", aNetwork, "\xff\xfe"+disc.Wide("[wide]\r\n  *iftype=6\r\n"), `PCI\VEN_8086&DEV_1889`).
		has("known.inf", aNetwork, withCable, `PCI\VEN_8086&DEV_100E`).
		has("radio.inf", aNetwork, "[radio]\r\n*IfType = 71\r\n", `PCI\VEN_8086&DEV_2723`).
		has("stick.inf", aNetwork, withCable, `USB\VID_0BDA&PID_8153`).
		has("disk.inf", aDisk, withCable, `PCI\VEN_15AD&DEV_07C0`).
		has("gone.inf", aNetwork, withCable, `PCI\VEN_1137&DEV_0043`)
	delete(system.keys, database+`DriverPackages\gone.inf_amd64_0123456789abcdef`)
	system.files[store+"card.inf_amd64_0123456789abcdef/more/of it.txt"] = "Windows has nothing in folders there"
	delete(system.files, signed+"Older-Drivers-Package~1.cat")

	tree := imageOf(t, small, newWindows().all(), system.all())
	got, err := drivers(t, tree, 2)
	check.OK(t, err)
	registers := got["netboot-drivers.reg"]
	delete(got, "netboot-drivers.reg")
	const card, wide = "System32/DriverStore/FileRepository/card.inf_amd64_0123456789abcdef/", "System32/DriverStore/FileRepository/wide.inf_amd64_0123456789abcdef/"
	by := strings.TrimPrefix(signed, "Windows/") + "Some-Drivers-Package~1.cat"
	check.Equal(t, "what is in the archive", got, map[string]string{
		"INF/card.inf": withCable, card + "card.inf": withCable, card + "card.sys": "the program of card.inf",
		"INF/wide.inf": system.files["Windows/INF/wide.inf"], wide + "wide.inf": system.files["Windows/INF/wide.inf"], wide + "wide.sys": "the program of wide.inf",
		by: system.files["Windows/"+by],
	})

	const start = "\r\n[HKEY_LOCAL_MACHINE\\SYSTEM\\DriverDatabase\\"
	said := narrow(t, registers)
	check.True(t, "it begins as such a file does", strings.HasPrefix(said, "\uFEFFWindows Registry Editor Version 5.00\r\n"+start))
	check.Equal(t, "what the registry is told of", len(strings.Split(said, start)), 1+5+4)
	for _, part := range []string{
		`DeviceIds\PCI\VEN_15AD&DEV_07B0]` + "\r\n" + `"card.inf"=hex(0):` + "\r\n",
		`DeviceIds\PCI\VEN_15AD&DEV_07B1]` + "\r\n" + `"card.inf"=hex(0):` + "\r\n",
		`DeviceIds\{4d36e972-e325-11ce-bfc1-08002be10318}]` + "\r\n" + `"card.inf"=hex(0):` + "\r\n",
		`DriverInfFiles\card.inf]` + "\r\n" + `"Active"=hex(1):63,00,61,00,72,00,64,00,`,
		`DriverPackages\card.inf_amd64_0123456789abcdef]` + "\r\n" + `@=hex(1):63,00,61,00,72,00,64,00,2e,00,69,00,6e,00,66,00,00,00` + "\r\n" +
			`"SignerScore"=hex(4):03,00,00,0d` + "\r\n" + `"Version"=hex(3):ff,ff,09,00,00,00,00,00,72,e9,36,4d,`,
	} {
		check.Contains(t, said, start+part)
	}

	// The first one has none, and what Windows PE has is in its second image, which starts.
	got, err = drivers(t, tree, 1)
	check.OK(t, err)
	check.Equal(t, "what there is for a Windows without any", len(got), 0)
	_, err = drivers(t, tree, 3)
	check.Fails(t, err, "read sources/install.wim: it has no image 3")
}

func TestADriverIsFoundByEitherKindOfHashAndWhateverElseIsInItsFile(t *testing.T) {
	t.Parallel()
	system := newWindows().has("card.inf", aNetwork, withCable, `PCI\VEN_15AD&DEV_07B0`)
	delete(system.files, signed+"Some-Drivers-Package~1.cat")
	system.files[store+"card.inf_amd64_0123456789abcdef/card.sys:Zone.Identifier"] = "from somewhere"
	got, err := drivers(t, imageOf(t, map[string]string{"Windows/INF/": ""}, system.all()), 1)
	check.OK(t, err)
	check.Equal(t, "its program", got["System32/DriverStore/FileRepository/card.inf_amd64_0123456789abcdef/card.sys"], "the program of card.inf")
	was := "Older-Drivers-Package~1.cat"
	check.True(t, "what it is signed by is there", got[strings.TrimPrefix(signed, "Windows/")+was] != "")
	for _, name := range []string{"Client-Ethernet-FOD-Package~1.cat", "Something-Else.cat"} {
		system.files[signed+name] = system.files[signed+was]
		delete(system.files, signed+was)
		was = name
		got, err = drivers(t, imageOf(t, map[string]string{"Windows/INF/": ""}, system.all()), 1)
		check.OK(t, err)
		check.True(t, "it is there where that is called "+name, got[strings.TrimPrefix(signed, "Windows/")+name] != "")
	}
}

func TestADriverThatCannotBeHadIsLeftOut(t *testing.T) {
	t.Parallel()
	small := map[string]string{"Windows/INF/": ""}
	in := func(name string) string { return store + name + "_amd64_0123456789abcdef/" + name }
	for why, broken := range map[string]func(*aWindows){
		"the driver bad.inf is left out: nothing was found that it is signed by": func(w *aWindows) { w.files[in("bad.inf")] = withCable + "; changed" },
		"the driver bad.inf is left out: open bad.inf: file does not exist":      func(w *aWindows) { delete(w.files, in("bad.inf")) },
	} {
		system := newWindows().has("card.inf", aNetwork, withCable, `PCI\VEN_15AD&DEV_07B0`).has("bad.inf", aNetwork, withCable+"; bad", `PCI\VEN_1AF4&DEV_1041`)
		broken(system)
		got, err := drivers(t, imageOf(t, small, system.all()), 1)
		check.Fails(t, err, why)
		check.True(t, "the other is there", got["INF/card.inf"] == withCable)
		check.Lacks(t, narrow(t, got["netboot-drivers.reg"]), "bad.inf")
	}
}

func TestThereIsAnArchiveOfDriversInAnyCase(t *testing.T) {
	t.Parallel()
	good := newWindows().has("card.inf", aNetwork, withCable, `PCI\VEN_15AD&DEV_07B0`).all()
	small, system := disc.WIMOf(1, map[string]string{"Windows/INF/": ""}), disc.WIMOf(0, good)
	with := func(change func(files map[string]string)) string {
		files := maps.Clone(good)
		change(files)
		return disc.WIMOf(0, files)
	}
	put := func(wim string, at int, value uint32) string {
		b := []byte(wim)
		binary.LittleEndian.PutUint32(b[at:], value)
		return string(b)
	}
	for _, one := range []struct {
		files map[string]string
		why   string // and none for what is as it should be
	}{
		{nil, ""},
		{map[string]string{"sources/install.esd": "in the smaller kind of file"}, ""},
		{map[string]string{"sources/install.wim": system}, "open sources/boot.wim: file does not exist"},
		{map[string]string{"sources/install.wim": "x", "sources/boot.wim": small}, "read sources/install.wim: it is too short"},
		{map[string]string{"sources/install.wim": system, "sources/boot.wim": strings.Repeat("x", 300)}, "read sources/boot.wim: it is not a file of Windows images"},
		{map[string]string{"sources/install.wim": put(system, 16, 0x80002), "sources/boot.wim": small}, "it is packed in a way that this server cannot unpack"},
		{map[string]string{"sources/install.wim": put(put(system, 16, 0x40002), 20, 1<<20), "sources/boot.wim": small}, "it is packed in a way that this server cannot unpack"},
		{map[string]string{"sources/install.wim": system, "sources/boot.wim": disc.WIMOf(3, map[string]string{"Windows/INF/": ""})}, "it has no image 3"},
		{map[string]string{"sources/install.wim": system, "sources/boot.wim": disc.WIMOf(0, map[string]string{"Windows/": ""})}, "open INF: file does not exist"},
		{map[string]string{"sources/install.wim": disc.WIMOf(0, map[string]string{"Users/": ""}), "sources/boot.wim": small}, ""},
		{map[string]string{"sources/install.wim": disc.WIMOf(0, map[string]string{"Windows/System32/": ""}), "sources/boot.wim": small}, "file does not exist"},
		{map[string]string{"sources/install.wim": with(func(f map[string]string) { f["Windows/System32/config/DRIVERS"] = "x" }), "sources/boot.wim": small}, "a part of the registry in it is broken"},
		{map[string]string{"sources/install.wim": with(func(f map[string]string) {
			f["Windows/System32/config/DRIVERS"] = disc.Hive(map[string]map[string]disc.Value{"Something": nil})
		}), "sources/boot.wim": small}, `find DriverDatabase: file does not exist`},
	} {
		got, err := drivers(t, openPath(t, unpacked(t, one.files)), 1)
		check.Equal(t, "what is in it", len(got), 0)
		if one.why == "" {
			check.OK(t, err)
			continue
		}
		check.Fails(t, err, one.why)
	}
}

// machine is a driver large enough, and enough like a real one, that whoever packs it makes use
// of all that can be done for that.
func machine() *aWindows {
	text := withCable
	for n := range 900 {
		text += "HKR, Ndi\\Params\\Setting" + string(rune('A'+n%26)) + ", ParamDesc, 0, \"%Setting" + strings.Repeat("x", n%7) + "%\"\r\n"
	}
	w := newWindows().has("card.inf", aNetwork, text, `PCI\VEN_15AD&DEV_07B0`)
	w.files[store+"card.inf_amd64_0123456789abcdef/card.sys"] = program(150_000)
	return w
}

// What is packed is the files of machine. When those change, this writes them into the folder that
// WRITE_MACHINE names, for wimlib to pack anew:
//
//	wimlib-imagex capture <folder> packed.wim --compress=LZX --no-acls
func TestWhatIsPackedInAnImageOfWindows(t *testing.T) {
	t.Parallel()
	if to := os.Getenv("WRITE_MACHINE"); to != "" {
		check.OK(t, os.CopyFS(to, os.DirFS(unpacked(t, machine().all()))))
	}
	want, err := drivers(t, imageOf(t, map[string]string{"Windows/INF/": ""}, machine().all()), 1)
	check.OK(t, err)
	check.Equal(t, "the files of the driver", len(want), 5)

	wim := check.Must[[]byte](t)(os.ReadFile(packed))
	got, err := drivers(t, openPath(t, unpacked(t, map[string]string{
		"sources/install.wim": string(wim), "sources/boot.wim": disc.WIMOf(1, map[string]string{"Windows/INF/": ""}),
	})), 1)
	check.OK(t, err)
	check.Equal(t, "the names of what was packed", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	for name, body := range want {
		check.True(t, name+" is what was packed", got[name] == body)
	}
}

// inMemory is a tree of files that a test can change where they are.
type inMemory map[string][]byte

func (m inMemory) Open(name string) (images.File, error) {
	if body, there := m[name]; there {
		return struct {
			*bytes.Reader
			io.Closer
		}{bytes.NewReader(body), io.NopCloser(nil)}, nil
	}
	return nil, fs.ErrNotExist
}

func (m inMemory) List(string) ([]images.Entry, error) { return nil, fs.ErrNotExist }
func (m inMemory) Close() error                        { return nil }

// smallest is an image with one driver, in which every number counts.
func smallest() inMemory {
	system := newWindows().has("card.inf", aNetwork, withCable, `PCI\VEN_15AD&DEV_07B0`)
	system.files[store+"card.inf_amd64_0123456789abcdef/card.sys:Zone.Identifier"] = "from somewhere"
	return inMemory{
		"sources/install.wim": []byte(disc.WIMOf(0, system.all())), "sources/boot.wim": []byte(disc.WIMOf(1, map[string]string{"Windows/INF/x.inf": ""})),
	}
}

func TestAnImageOfWindowsThatIsBrokenAnywhere(t *testing.T) {
	t.Parallel()
	whole := smallest()
	_, err := drivers(t, whole, 1)
	check.OK(t, err)
	for _, number := range []uint32{0, 0xFFFFFFFF, 0x7FFFFFF8, 0x40} {
		t.Run(fmt.Sprintf("%x", number), func(t *testing.T) {
			t.Parallel()
			for name, good := range whole {
				broken := maps.Clone(whole)
				broken[name] = bytes.Clone(good)
				for at := 0; at+4 <= len(good); at += 2 {
					if binary.LittleEndian.Uint32(good[at:]) == 0 {
						continue // Most of the registry is empty, and nothing looks there.
					}
					binary.LittleEndian.PutUint32(broken[name][at:], number)
					got, err := drivers(t, broken, 1)
					copy(broken[name][at:], good[at:at+4])
					if _, said := got["netboot-drivers.reg"]; !said && err == nil && len(got) > 0 {
						t.Fatalf("%s with that at %d has %d files, and the registry is not told", name, at, len(got))
					}
				}
			}
		})
	}
}

func FuzzDrivers(f *testing.F) {
	whole := smallest()
	f.Add(false, uint32(48), []byte{0xFF})
	f.Add(true, uint32(120), []byte{2})
	f.Fuzz(func(t *testing.T, small bool, at uint32, with []byte) {
		name := "sources/install.wim"
		if small {
			name = "sources/boot.wim"
		}
		broken := maps.Clone(whole)
		broken[name] = bytes.Clone(whole[name])
		copy(broken[name][int(at)%len(broken[name]):], with)
		_, _ = drivers(t, broken, 1)
	})
}
