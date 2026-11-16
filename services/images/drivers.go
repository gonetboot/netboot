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

package images

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/sha1" //nolint:gosec // Microsoft signs what is in a file by this as well
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// Where the drivers of a Windows are, in its own folder.
const (
	described  = "INF"
	stored     = "System32/DriverStore/FileRepository"
	signatures = "System32/CatRoot/{F750E6C3-38EE-11D1-85E5-00C04FC295EE}"
	registry   = "System32/config/DRIVERS"
)

// registers is what is in an archive of drivers for the registry, and not for a folder.
const registers = "netboot-drivers.reg"

// NetworkDrivers is an archive of the drivers for network cards that one of the systems in an
// image of Windows has, and that the Windows PE beside it has not. That is why a machine can
// start Windows PE and then find no network: vmxnet3 of VMware is one of them.
//
// It is to be unpacked into the folder of Windows PE before that looks for any hardware, and
// what is in it for the registry has to be put there. Windows PE takes these drivers for its
// own then, because all of it is where Windows itself has it: each in the store, with what
// Microsoft has signed it by, and in the registry among those that belong to the system. One
// that is loaded any later is refused, although Microsoft made it.
//
// It is an archive in any case, of what could be had. What could not is the error.
func NetworkDrivers(tree Tree, number int) ([]byte, error) {
	var archive bytes.Buffer
	to := zip.NewWriter(&archive)
	err := errors.Join(networkDrivers(tree, number, to), to.Close())
	return archive.Bytes(), err
}

func networkDrivers(tree Tree, number int, to *zip.Writer) error {
	system, err := openWindows(tree, "sources/install.wim", number)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // Its systems are in the smaller kind of file, or it has none.
	}
	if err != nil {
		return err
	}
	defer func() { _ = system.Close() }()
	small, err := openWindows(tree, "sources/boot.wim", 0)
	if err != nil {
		return err
	}
	defer func() { _ = small.Close() }()

	itsOwn, err := small.list(described)
	if err != nil {
		return err
	}
	hive, err := system.registry()
	if err != nil {
		return err
	}
	all, err := hive.networkDrivers()
	if err != nil {
		return err
	}
	p := &packer{from: system, hive: hive, to: to, has: map[string]bool{}}
	var wrong []error
	for _, d := range all {
		if _, has := pick(itsOwn, d.name, wimFile.called); has {
			continue
		}
		if err := p.pack(d); err != nil {
			wrong = append(wrong, fmt.Errorf("the driver %s is left out: %w", d.name, err))
		}
	}
	return errors.Join(append(wrong, p.end())...)
}

// windows is one of the systems in an image.
type windows struct {
	tree *wimTree
	file File
	top  wimFile // its own folder
}

// openWindows opens one by its number in a file, or without one the one that starts by itself.
func openWindows(tree Tree, name string, number int) (*windows, error) {
	file, err := tree.Open(name)
	if err != nil {
		return nil, err
	}
	w := &windows{file: file}
	if err := w.open(number); err != nil {
		return nil, errors.Join(fmt.Errorf("read %s: %w", name, err), file.Close())
	}
	return w, nil
}

func (w *windows) open(number int) error {
	size, err := w.file.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	all, err := openWIM(disc{w.file, size})
	if err != nil {
		return err
	}
	if w.tree, err = all.image(cmp.Or(number, all.starts, 1)); err != nil {
		return err
	}
	w.top, err = w.tree.find(w.tree.top, "Windows")
	return err
}

func (w *windows) Close() error { return w.file.Close() }

// list is what one of its folders has in it.
func (w *windows) list(folder string) ([]wimFile, error) {
	found, err := w.tree.find(w.top, folder)
	if err != nil {
		return nil, err
	}
	return w.tree.list(found)
}

// registry is the part of it that is about drivers.
func (w *windows) registry() (hive, error) {
	file, err := w.tree.find(w.top, registry)
	if err != nil {
		return nil, err
	}
	return w.tree.content(file)
}

// driver is one for a network card, called what the file is that describes it.
type driver struct {
	name string // as in vmxnet3.inf
	in   string // the folder in the store that has its files
	says []said
}

// said is what the registry says about it in one place: all that is there, or only one thing.
type said struct {
	path string
	key  hiveKey
	only string
}

// networkCards is what Windows calls all of them, and ofTheirs is the same as the registry has it
// in the version of a driver.
const (
	networkCards = "{4d36e972-e325-11ce-bfc1-08002be10318}"
	ofTheirs     = "\x72\xe9\x36\x4d\x25\xe3\xce\x11\xbf\xc1\x08\x00\x2b\xe1\x03\x18"
)

// networkDrivers is the drivers for network cards on PCI, where all are that a machine can be
// started from. The registry says of each kind of card which drivers are for it.
func (h hive) networkDrivers() ([]driver, error) {
	top, err := h.top()
	if err != nil {
		return nil, err
	}
	database, err := h.find(top, "DriverDatabase")
	if err != nil {
		return nil, err
	}
	cards, err := h.keysOf(database, "DeviceIds", "PCI")
	if err != nil {
		return nil, err
	}
	names, err := h.keysOf(database, "DriverInfFiles")
	if err != nil {
		return nil, err
	}
	packages, err := h.keysOf(database, "DriverPackages")
	if err != nil {
		return nil, err
	}
	class, err := h.find(database, "DeviceIds", networkCards)
	if err != nil {
		return nil, err
	}

	of := map[string][]said{} // by the name of the driver, in small letters
	for _, card := range cards {
		values, err := h.values(card)
		if err != nil {
			return nil, err
		}
		for _, v := range values {
			name := strings.ToLower(v.name)
			of[name] = append(of[name], said{`DeviceIds\PCI\` + card.name(), card, v.name})
		}
	}
	var all []driver
	for _, key := range names {
		name := key.name()
		itsCards := of[strings.ToLower(name)]
		if len(itsCards) == 0 {
			continue
		}
		active, err := h.value(key, "Active")
		if err != nil {
			return nil, err
		}
		in := strings.TrimRight(windowsText(active), "\x00")
		files, ok := pick(packages, in, hiveKey.name)
		if !ok {
			continue // It is known, and not there.
		}
		version, err := h.value(files, "Version")
		if err != nil {
			return nil, err
		}
		if len(version) < 24 || string(version[8:24]) != ofTheirs || !plain(name) || !plain(in) {
			continue
		}
		all = append(all, driver{name, in, append(itsCards,
			said{`DeviceIds\` + networkCards, class, name},
			said{`DriverInfFiles\` + name, key, ""}, said{`DriverPackages\` + in, files, ""},
		)})
	}
	return all, nil
}

// packer puts the drivers of a Windows into an archive.
type packer struct {
	from *windows
	hive hive
	to   *zip.Writer
	has  map[string]bool // which files

	register strings.Builder
	signed   []signature // those that were read so far
	unread   []wimFile   // the others, the likeliest first
}

// signature is a file of Microsoft's that has the hashes of others in it, and is signed.
type signature struct {
	name string
	data []byte
}

// wired finds what the description of a driver says for a card with a cable. Windows PE has
// nothing that another kind could reach a network with.
var wired = regexp.MustCompile(`(?im)^\s*\*IfType\s*=\s*6\s*(;|$)`)

func (p *packer) pack(d driver) error {
	files, err := p.from.list(stored + "/" + d.in)
	if err != nil {
		return err
	}
	description, ok := pick(files, d.name, wimFile.called)
	if !ok {
		return missing(d.name)
	}
	text, err := p.from.tree.content(description)
	if err != nil {
		return err
	}
	if !wired.MatchString(infText(text)) {
		return nil
	}
	by, err := p.signatureOf(text)
	if err != nil {
		return err
	}
	for _, f := range files {
		if f.folder != 0 || !plain(f.name) {
			continue
		}
		data, err := p.from.tree.content(f)
		if err != nil {
			return err
		}
		if err := p.put(stored+"/"+d.in+"/"+f.name, data); err != nil {
			return err
		}
	}
	if err := errors.Join(p.put(described+"/"+d.name, text), p.put(signatures+"/"+by.name, by.data)); err != nil {
		return err
	}
	// Only now, so that nothing is said to be there of which something is missing.
	for _, s := range d.says {
		if err := p.say(s); err != nil {
			return err
		}
	}
	return nil
}

// infText is what describes a driver, which can be in letters of two bytes or of one.
func infText(b []byte) string {
	if bytes.HasPrefix(b, []byte("\xFF\xFE")) {
		return windowsText(b)
	}
	return string(b)
}

// likely is in what most of the signatures of drivers are called. Windows 11 has some for each
// maker of network cards, and which other names there will be nobody knows.
var likely = regexp.MustCompile(`(?i)driver|ethernet`)

// signatureOf finds what a file is signed by, which has its hash in it. A Windows has more than a
// thousand of them, so they are only read until it is found.
func (p *packer) signatureOf(file []byte) (signature, error) {
	if p.signed == nil && p.unread == nil {
		list, err := p.from.list(signatures)
		if err != nil {
			return signature{}, err
		}
		var others []wimFile
		for _, f := range list {
			switch {
			case f.folder != 0 || !plain(f.name):
			case likely.MatchString(f.name):
				p.unread = append(p.unread, f)
			default:
				others = append(others, f)
			}
		}
		p.unread = append(p.unread, others...)
	}
	older, newer := sha1.Sum(file), sha256.Sum256(file) //nolint:gosec // it only has to find the signature
	isIn := func(s signature) bool { return bytes.Contains(s.data, newer[:]) || bytes.Contains(s.data, older[:]) }
	if at := slices.IndexFunc(p.signed, isIn); at >= 0 {
		return p.signed[at], nil
	}
	for len(p.unread) > 0 {
		next := p.unread[0]
		p.unread = p.unread[1:]
		data, err := p.from.tree.content(next)
		if err != nil {
			return signature{}, err
		}
		p.signed = append(p.signed, signature{next.name, data})
		if isIn(p.signed[len(p.signed)-1]) {
			return p.signed[len(p.signed)-1], nil
		}
	}
	return signature{}, errors.New("nothing was found that it is signed by")
}

// put adds a file to the archive, unless that has it already.
func (p *packer) put(name string, data []byte) error {
	if p.has[name] {
		return nil
	}
	p.has[name] = true
	w, err := p.to.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// say adds to what is for the registry. Windows reads that from text, in which any value can be
// written as its bytes.
func (p *packer) say(s said) error {
	values, err := p.hive.values(s.key)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(&p.register, "\r\n[HKEY_LOCAL_MACHINE\\SYSTEM\\DriverDatabase\\%s]\r\n", s.path)
	for _, v := range values {
		if s.only != "" && !strings.EqualFold(v.name, s.only) {
			continue
		}
		name := "@"
		if v.name != "" {
			name = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v.name) + `"`
		}
		_, _ = fmt.Fprintf(&p.register, "%s=hex(%x):%s\r\n", name, v.kind, strings.ReplaceAll(fmt.Sprintf("% x", v.data), " ", ","))
	}
	return nil
}

// end adds what is for the registry, if there is any.
func (p *packer) end() error {
	if p.register.Len() == 0 {
		return nil
	}
	var file []byte
	for _, unit := range utf16.Encode([]rune("\uFEFFWindows Registry Editor Version 5.00\r\n" + p.register.String())) {
		file = le.AppendUint16(file, unit)
	}
	return p.put(registers, file)
}
