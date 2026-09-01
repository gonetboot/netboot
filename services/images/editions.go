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
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Edition is one of the systems that an image of Windows can install.
type Edition struct {
	// Number is its place in the image, which is what the installer is told.
	Number int

	// Key is what a choice is kept as: the word that Microsoft has for the edition, where the
	// image gives one. In the next release that means the same edition, and a number may not.
	Key string

	// Title is for people.
	Title string
}

// Editions says what an image of Windows can install. One that is no such image, or has only
// what starts in it, installs nothing, and that is no error.
func Editions(tree Tree) ([]Edition, error) {
	all, err := windowsImages(tree)
	if len(all) == 0 {
		return nil, err
	}
	return editionsOf(all), nil
}

// windowsImages is what an image of Windows says about each of the systems in it.
func windowsImages(tree Tree) ([]wimImage, error) {
	for _, name := range []string{"sources/install.wim", "sources/install.esd"} {
		file, err := tree.Open(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		all, err := readWIM(file)
		if err := errors.Join(err, file.Close()); err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		return all, nil
	}
	return nil, nil
}

// FindEdition finds the one that was chosen, by its key or by its number.
func FindEdition(editions []Edition, chosen string) (Edition, bool) {
	chosen = strings.TrimSpace(chosen)
	for _, e := range editions {
		if strings.EqualFold(e.Key, chosen) {
			return e, true
		}
	}
	for _, e := range editions {
		if strconv.Itoa(e.Number) == chosen {
			return e, true
		}
	}
	return Edition{}, false
}

// wimImage is what a file of Windows images says about one of them.
type wimImage struct {
	Number int    `xml:"INDEX,attr"`
	Name   string `xml:"NAME"`
	Shown  string `xml:"DISPLAYNAME"`
	Flags  string `xml:"FLAGS"`
	Kind   string `xml:"WINDOWS>INSTALLATIONTYPE"`
}

// readWIM reads what is in a file of Windows images. It says so itself, in XML at a place that
// its beginning points at, so that nothing has to be unpacked.
func readWIM(file io.ReaderAt) ([]wimImage, error) {
	const (
		mostText   = 4 << 20 // bytes. With ten editions it is a few thousand
		mostImages = 1000
	)
	header := make([]byte, 208)
	if _, err := file.ReadAt(header, 0); err != nil {
		return nil, fmt.Errorf("it is too short: %w", err)
	}
	if string(header[:8]) != "MSWIM\x00\x00\x00" {
		return nil, errors.New("it is not a file of Windows images")
	}
	size := le.Uint64(header[72:]) & (1<<56 - 1) // the eighth byte is about something else
	at := le.Uint64(header[80:])
	if size > mostText || at > 1<<62 {
		return nil, fmt.Errorf("it says that %d bytes describe it, which cannot be", size)
	}
	raw, err := io.ReadAll(io.NewSectionReader(file, int64(at), int64(size)))
	if err != nil {
		return nil, err
	}
	if uint64(len(raw)) < size {
		return nil, errCutShort
	}

	units := make([]uint16, len(raw)/2)
	for n := range units {
		units[n] = le.Uint16(raw[2*n:])
	}
	described := strings.TrimPrefix(string(utf16.Decode(units)), "\uFEFF")
	var wim struct {
		Images []wimImage `xml:"IMAGE"`
	}
	if err := xml.Unmarshal([]byte(described), &wim); err != nil {
		return nil, fmt.Errorf("what describes it makes no sense: %w", err)
	}
	if len(wim.Images) > mostImages {
		return nil, fmt.Errorf("it says that it has %d images, which cannot be", len(wim.Images))
	}
	return wim.Images, nil
}

func editionsOf(images []wimImage) []Edition {
	times := map[string]int{}
	for _, i := range images {
		times[strings.ToLower(i.Flags)]++
	}
	editions := make([]Edition, len(images))
	for n, i := range images {
		// One that somebody made for themselves may have no word for its edition, or the same
		// as another in the file. Its name tells it apart then.
		key := i.Flags
		if times[strings.ToLower(key)] > 1 {
			key = ""
		}
		for _, other := range []string{i.Name, strconv.Itoa(i.Number)} {
			if key == "" {
				key = other
			}
		}
		editions[n] = Edition{Number: i.Number, Key: key, Title: i.title()}
	}
	return editions
}

// title is what the image calls itself. Microsoft says which edition has a desktop, and not
// which has none. That is the one that surprises people, so it is said here.
func (i wimImage) title() string {
	title := i.Shown
	if title == "" {
		title = i.Name
	}
	if title == "" {
		return fmt.Sprintf("Image %d", i.Number)
	}
	if i.Kind == "Server Core" && !strings.Contains(title, "Core") {
		title += " (Server Core)"
	}
	return title
}
