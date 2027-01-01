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

package drivers

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/images"
	"github.com/gonetboot/netboot/services/names"
)

const (
	largestINF = 4 << 20   // bytes, which is more than any has
	largest    = 100 << 20 // for one with all its files: Windows PE has them in memory
	mostFiles  = 200_000   // in an archive or an image
)

// Left is a driver that was not taken, and why.
type Left struct{ Name, Why string }

// Upload is a file that somebody has sent, by the name that it had where it was.
type Upload struct{ Name, Path string }

// Part is one while it is sent.
type Part struct {
	Name string
	io.Reader
}

// Receive writes to the disk what somebody sends, one file after another until next has no more of
// them, and takes the drivers in it.
func (s *Store) Receive(ctx context.Context, next func() (Part, error)) (ids []string, left []Left, err error) {
	folder, err := os.MkdirTemp(s.incoming, "sent-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	var uploads []Upload
	for {
		part, err := next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		at := filepath.Join(folder, strconv.Itoa(len(uploads)))
		if err := write(at, part); err != nil {
			return nil, nil, err
		}
		uploads = append(uploads, Upload{part.Name, at})
	}
	return s.Take(ctx, uploads)
}

func write(to string, from io.Reader) error {
	file, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640) //nolint:gosec // a folder of the store
	if err != nil {
		return err
	}
	_, err = io.Copy(file, from)
	return errors.Join(err, file.Close())
}

// source is a file that a driver can need, wherever it is.
type source struct {
	name string // the whole path, with slashes
	open func() (io.ReadCloser, error)
}

// Take takes every driver that is in some files: an archive, the image of a disc, or the files of a
// driver themselves. One that is here already for the same Windows is replaced. What was not taken
// is said, for whoever wonders where it is.
func (s *Store) Take(ctx context.Context, uploads []Upload) (ids []string, left []Left, err error) {
	from, done, err := open(uploads)
	defer done()
	if err != nil {
		return nil, nil, err
	}
	found := find(from)
	if len(found) == 0 {
		return nil, nil, apierr.Invalid("There is no driver in this. One is a file whose name ends in .inf, and has others beside it. A setup program has to be unpacked first.")
	}
	known, err := s.All()
	if err != nil {
		return nil, nil, err
	}
	folder, err := os.MkdirTemp(s.incoming, "drivers-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()

	byID := map[string][]*candidate{}
	why := map[string]Left{}
	for _, one := range found {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		at := slices.IndexFunc(known, one.is)
		if at < 0 {
			at, known = len(known), append(known, Driver{ID: one.id(), Name: one.name, hardware: one.about.hardware()})
		}
		id := known[at].ID
		if err := one.copyTo(folder); err != nil {
			if apierr.CodeOf(err) == "" {
				return nil, nil, err
			}
			why[id] = Left{one.name, apierr.Message(err)}
			continue
		}
		byID[id] = append(byID[id], one)
	}
	for id, all := range byID {
		delete(why, id)
		if err := s.put(id, usable(all)); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
	}
	for _, one := range why {
		left = append(left, one)
	}
	slices.Sort(ids)
	slices.SortFunc(left, func(a, b Left) int { return cmp.Compare(a.Name, b.Name) })
	if len(ids) == 0 {
		return nil, left, apierr.Invalid("No driver in this can be used. %s: %s", left[0].Name, left[0].Why)
	}
	return ids, left, nil
}

// open has the files of all that was sent, by their names in small letters. What it has opened for
// that is closed with done.
func open(uploads []Upload) (all map[string]source, done func(), err error) {
	all = map[string]source{}
	var closers []io.Closer
	done = func() {
		for _, one := range closers {
			_ = one.Close()
		}
	}
	add := func(name string, open func() (io.ReadCloser, error)) error {
		name = strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(name, `\`, "/")), "/")
		all[strings.ToLower(name)] = source{name, open}
		if len(all) > mostFiles {
			return apierr.Invalid("There are more than %d files in this.", mostFiles)
		}
		return nil
	}
	for n, upload := range uploads {
		in := fmt.Sprintf("%d/", n) // No file of one is meant by a driver in another.
		switch strings.ToLower(filepath.Ext(upload.Name)) {
		case ".zip":
			archive, err := zip.OpenReader(upload.Path)
			if err != nil {
				return nil, done, apierr.Invalid("%s cannot be read. It is no ZIP file, or not all of it is here.", upload.Name).Because(err)
			}
			closers = append(closers, archive)
			for _, file := range archive.File {
				if !file.FileInfo().Mode().IsRegular() {
					continue
				}
				if err := add(in+file.Name, file.Open); err != nil {
					return nil, done, err
				}
			}
		case ".iso":
			tree, err := images.Open(upload.Path)
			if err != nil {
				return nil, done, apierr.Invalid("%s cannot be read. It is not the image of a disc, or not all of it is here.", upload.Name).Because(err)
			}
			closers = append(closers, tree)
			if err := walk(tree, "", func(name string) error {
				return add(in+name, func() (io.ReadCloser, error) { return tree.Open(name) })
			}); err != nil {
				return nil, done, err
			}
		default:
			if err := add(filepath.Base(upload.Name), func() (io.ReadCloser, error) { return os.Open(upload.Path) }); err != nil {
				return nil, done, err
			}
		}
	}
	return all, done, nil
}

func walk(tree images.Tree, folder string, each func(name string) error) error {
	entries, err := tree.List(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := path.Join(folder, entry.Name)
		if entry.Folder {
			err = walk(tree, name, each)
		} else {
			err = each(name)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// candidate is a driver that was sent.
type candidate struct {
	name  string // of its file
	about *inf
	hint  int // the build of Windows that its folder is named after
	from  map[string]source
	at    string // its folder

	folder string // that it was copied to
	hash   string
	Variant
}

// find is every driver among some files.
func find(from map[string]source) []*candidate {
	var all []*candidate
	for name, file := range from {
		if path.Ext(name) != ".inf" {
			continue
		}
		raw, err := read(file, largestINF)
		if err != nil {
			continue
		}
		about := readINF(raw)
		if about.about("Signature").value(0) == "" || len(about.sections["manufacturer"]) == 0 {
			continue // It is for something else, such as what starts with a disc.
		}
		all = append(all, &candidate{name: path.Base(file.name), about: about, hint: hinted(name), from: from, at: path.Dir(name)})
	}
	slices.SortFunc(all, func(a, b *candidate) int { return cmp.Compare(a.at+"/"+a.name, b.at+"/"+b.name) })
	return all
}

var errTooLarge = errors.New("it is larger than that may be")

func read(file source, most int64) ([]byte, error) {
	from, err := file.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = from.Close() }()
	data, err := io.ReadAll(io.LimitReader(from, most+1))
	if err == nil && int64(len(data)) > most {
		return nil, errTooLarge
	}
	return data, err
}

// id is the folder that a driver has here, of its maker's name and its own. Two makers can have
// called theirs the same.
func (c *candidate) id() string {
	own := strings.TrimSuffix(strings.ToLower(c.name), ".inf")
	return names.Slug(strings.ReplaceAll(c.about.maker()+" "+own, ".", " "))
}

// is reports whether it is a driver that is known, for another Windows or a newer one. Its maker
// can have got another name since: VMware's has.
func (c *candidate) is(known Driver) bool {
	if known.ID == c.id() {
		return true
	}
	return strings.EqualFold(known.Name, c.name) && slices.ContainsFunc(slices.Collect(maps.Keys(c.about.hardware())), func(device string) bool {
		return known.hardware[device]
	})
}

// copyTo puts what belongs to it into a folder of its own, and nothing else of what was beside it.
func (c *candidate) copyTo(folder string) error {
	c.read(c.about)
	if len(c.Arches) == 0 {
		return apierr.Invalid("It is not for Windows with 64 bits.")
	}
	needs := map[string]string{} // what it calls them, by where they are
	for _, arch := range c.Arches {
		files, catalog := c.about.files(arch)
		if catalog == "" {
			return apierr.Invalid("Nobody has signed it, and Windows takes no such driver.")
		}
		for _, one := range append(files, needed{catalog, true}) {
			if !filepath.IsLocal(filepath.FromSlash(one.at)) {
				return apierr.Invalid("It needs a file that is outside of its folder.")
			}
			if _, has := c.from[strings.ToLower(path.Join(c.at, one.at))]; has {
				needs[strings.ToLower(one.at)] = one.at
			} else if one.must {
				return apierr.Invalid("It needs %s, which is not beside it.", path.Base(one.at))
			}
		}
	}
	own := strings.ToLower(c.name)
	needs[own] = own

	sum := sha256.New()
	to, err := os.MkdirTemp(folder, "one-")
	if err != nil {
		return err
	}
	room := int64(largest)
	for _, key := range slices.Sorted(maps.Keys(needs)) {
		data, err := read(c.from[path.Join(c.at, key)], room)
		if errors.Is(err, errTooLarge) {
			return apierr.Invalid("It has more than %d MB, and Windows PE has to have all of it in memory.", largest>>20)
		}
		if err != nil {
			return err
		}
		room -= int64(len(data))
		_, _ = fmt.Fprintf(sum, "%s %d\n", key, len(data))
		_, _ = sum.Write(data)
		at := filepath.Join(to, filepath.FromSlash(needs[key]))
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o750), os.WriteFile(at, data, 0o640)); err != nil { //nolint:gosec // Others read it as well: see services/media.
			return err
		}
	}
	c.folder, c.hash = to, fmt.Sprintf("%x", sum.Sum(nil)[:6])
	since, _ := c.about.targets()
	c.Since = c.hint
	for _, from := range since {
		c.Since = max(c.Since, from)
	}
	return nil
}

// usable is what there is to keep of a driver: one for each Windows, and none twice. Of those for
// Windows 10 and for what was before it, only the newest is ever given to one.
func usable(all []*candidate) []*candidate {
	slices.SortStableFunc(all, func(a, b *candidate) int { return cmp.Compare(a.Since, b.Since) })
	var keep []*candidate
	for _, one := range all {
		if !slices.ContainsFunc(keep, func(other *candidate) bool { return other.hash == one.hash }) {
			keep = append(keep, one)
		}
	}
	return slices.DeleteFunc(slices.Clone(keep), func(one *candidate) bool {
		return slices.ContainsFunc(keep, func(other *candidate) bool {
			return one.Since < other.Since && other.Since <= windows10 && slices.Equal(other.Arches, one.Arches)
		})
	})
}

// put has a driver be here, in place of what was here of it for the same Windows.
func (s *Store) put(id string, all []*candidate) error {
	here, err := s.driver(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(s.dir, id), 0o750); err != nil {
		return err
	}
	for _, one := range all {
		to := filepath.Join(s.dir, id, fmt.Sprintf("%d-%s", one.Since, one.hash))
		for _, old := range here.Variants {
			if old.folder != to && old.Since == one.Since && slices.Equal(old.Arches, one.Arches) {
				if err := os.RemoveAll(old.folder); err != nil {
					return err
				}
			}
		}
		if _, err := os.Stat(to); err == nil {
			continue // It is the very same.
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.Rename(one.folder, to); err != nil {
			return err
		}
	}
	return nil
}

// Folders are named after the Windows that what is in them is for, because a driver does not
// always say which it is too new for.
var (
	client = regexp.MustCompile(`^(?:w|win|windows)[ _-]?(xp|7|8\.1|8|10|11)(?:[ _-]?x64)?$`)
	server = regexp.MustCompile(`^(?:2k|(?:ws|win|windows|server|windows[ _-]?server)?[ _-]?(?:20|2k))(03|3|08|8|12|16|19|22|25)[ _-]?(r2)?(?:[ _-]?x64)?$`)

	clients = map[string]int{"xp": 2600, "7": 7600, "8": 9200, "8.1": 9600, "10": windows10, "11": 22000}
	servers = map[string]int{
		"3": 3790, "03": 3790, "8": 6001, "08": 6001, "8r2": 7600, "08r2": 7600, "12": 9200, "12r2": 9600,
		"16": 14393, "19": 17763, "22": 20348, "25": 26100,
	}
)

// hinted is the build that some folder in a path is named after, and 0 for none.
func hinted(name string) int {
	for part := range strings.SplitSeq(path.Dir(strings.ToLower(name)), "/") {
		if is := client.FindStringSubmatch(part); is != nil {
			return clients[is[1]]
		}
		if is := server.FindStringSubmatch(part); is != nil {
			return servers[is[1]+is[2]]
		}
	}
	return 0
}
