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

//go:build conformance

package conformance

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// published are the images that anybody may have, by how their names begin: the pages of their
// makers, one of which lists it, and its name there. {arch} is an architecture as the kernel calls
// it, and {their} as Debian does. Red Hat and Microsoft publish theirs to nobody in particular.
var published = map[string][]string{
	"debian-11":              {`https://cdimage.debian.org/cdimage/archive/latest-oldoldstable/{their}/iso-cd/debian-11\.\d+\.\d+-{their}-netinst`},
	"debian-12":              {`https://cdimage.debian.org/cdimage/archive/latest-oldstable/{their}/iso-cd/debian-12\.\d+\.\d+-{their}-netinst`},
	"debian-13":              {`https://cdimage.debian.org/debian-cd/current/{their}/iso-cd/debian-13\.\d+\.\d+-{their}-netinst`},
	"kali-linux":             {`https://cdimage.kali.org/current/kali-linux-[\d.]+-installer-netinst-{their}`},
	"Rocky-9":                {`https://download.rockylinux.org/pub/rocky/9/isos/{arch}/Rocky-9\.\d+-{arch}-minimal`},
	"Rocky-10*-dvd":          {`https://download.rockylinux.org/pub/rocky/10/isos/{arch}/Rocky-10\.\d+-{arch}-dvd1?`},
	"Fedora-Server-dvd":      {`https://download.fedoraproject.org/pub/fedora/linux/releases/45/Server/{arch}/iso/Fedora-Server-dvd-{arch}-45-[\d.]+`},
	"agama-installer":        {`https://download.opensuse.org/distribution/leap/16.1/installer/iso/agama-installer\.{arch}-Leap_16\.1`},
	"openSUSE-Leap-15.6-DVD": {`https://download.opensuse.org/distribution/leap/15.6/iso/openSUSE-Leap-15\.6-DVD-{arch}-Media`},
	"openSUSE-Leap-15.6-NET": {`https://download.opensuse.org/distribution/leap/15.6/iso/openSUSE-Leap-15\.6-NET-{arch}-Media`},
	"alpine-standard-3.24":   {`https://dl-cdn.alpinelinux.org/alpine/v3.24/releases/{arch}/alpine-standard-3\.24\.\d+-{arch}`},
	"alpine-virt-3.24":       {`https://dl-cdn.alpinelinux.org/alpine/v3.24/releases/{arch}/alpine-virt-3\.24\.\d+-{arch}`},
	"archlinux":              {`https://geo.mirror.pkgbuild.com/iso/latest/archlinux-{arch}`},
	"ubuntu-24.04": { // which are on one page for PCs, and on another for all the rest
		`https://releases.ubuntu.com/24.04/ubuntu-24\.04\.\d+-live-server-{their}`,
		`https://cdimage.ubuntu.com/releases/24.04/release/ubuntu-24\.04\.\d+-live-server-{their}`,
	},
}

// asTheySay is what the makers of some systems call an architecture, which the others call as the
// kernel does.
var asTheySay = map[string]string{"x86_64": "amd64", "aarch64": "arm64", "i386": "i386"}

// imagesIn is the folder that images are in.
func imagesIn() string { return os.Getenv("CONFORMANCE_IMAGES") }

// imageOf is the image whose name begins in a way, and is for an architecture. With
// CONFORMANCE_FETCH=1 it comes from its maker, when it is one that anybody may have and is not
// there yet.
func imageOf(t *testing.T, begins, arch string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(imagesIn(), begins+"*.iso"))
	for _, file := range files {
		if name := filepath.Base(file); strings.Contains(name, arch) || strings.Contains(name, asTheySay[arch]) {
			return name
		}
	}
	if published[begins] == nil || os.Getenv("CONFORMANCE_FETCH") == "" || imagesIn() == "" {
		t.Skipf("there is no %s*.iso for %s in the folder CONFORMANCE_IMAGES", begins, arch)
	}
	once, _ := fetchedImages.LoadOrStore(begins+" "+arch, sync.OnceValues(func() (string, error) {
		found, err := findImage(begins, arch)
		if err != nil {
			return "", err
		}
		return found.name, found.fetch()
	}))
	name, err := once.(func() (string, error))()
	if err != nil {
		t.Fatalf("%s for %s: %v", begins, arch, err)
	}
	return name
}

var fetchedImages sync.Map // by what they are, each with a way to get it once

// anImage is one on the page of its maker, with the sum that is published beside it.
type anImage struct{ page, name, sum string }

var (
	links = regexp.MustCompile(`href="(?:\./)?([^"/?]+)"`)
	sums  = regexp.MustCompile(`(?i)(?:SHA256SUMS|CHECKSUM|sha256sums\.txt)$`)
	aSum  = regexp.MustCompile(`\b[0-9a-f]{64}\b`)
)

// findImage looks for the newest there is. Nothing is fetched of it yet.
func findImage(begins, arch string) (*anImage, error) {
	for _, one := range published[begins] {
		one = strings.NewReplacer("{arch}", arch, "{their}", asTheySay[arch]).Replace(one)
		page, name := one[:strings.LastIndex(one, "/")+1], one[strings.LastIndex(one, "/")+1:]
		listed, err := read(page)
		if err != nil {
			return nil, err
		}
		var images, lists []string
		for _, link := range links.FindAllStringSubmatch(listed, -1) {
			if is := regexp.MustCompile(`^` + name + `\.iso$`); is.MatchString(link[1]) {
				images = append(images, link[1])
			} else if sums.MatchString(link[1]) {
				lists = append(lists, link[1])
			}
		}
		if len(images) == 0 {
			continue
		}
		// Of names that differ in one number, the longer one has the larger number.
		found := &anImage{page: page, name: slices.MaxFunc(images, func(a, b string) int {
			return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
		})}
		if strings.Contains(listed, `"`+found.name+`.sha256"`) || strings.Contains(listed, `"./`+found.name+`.sha256"`) {
			lists = []string{found.name + ".sha256"}
		}
		for _, list := range lists {
			text, err := read(page + list)
			if err != nil {
				return nil, err
			}
			for line := range strings.Lines(text) {
				if strings.Contains(line, found.name) {
					found.sum = cmp.Or(found.sum, aSum.FindString(line))
				}
			}
		}
		if found.sum == "" {
			return nil, fmt.Errorf("nowhere on %s is a sum of %s", page, found.name)
		}
		return found, nil
	}
	return nil, fmt.Errorf("no page of %q lists one", published[begins])
}

// fetch puts it into the folder. Until all of it is there and has the right sum, it is called so
// that nobody takes it for an image.
func (i *anImage) fetch() error {
	ctx, stop := context.WithTimeout(context.Background(), time.Hour)
	defer stop()
	body, err := open(ctx, i.page+i.name)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if err := os.MkdirAll(imagesIn(), 0o750); err != nil {
		return err
	}
	part := filepath.Join(imagesIn(), "."+i.name+".part")
	file, err := os.Create(part)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(part) }()
	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, sum), body)
	if err = cmp.Or(err, file.Close()); err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", sum.Sum(nil)); got != i.sum {
		return fmt.Errorf("the sum of %s is %s, and its maker says %s", i.name, got, i.sum)
	}
	return os.Rename(part, filepath.Join(imagesIn(), i.name))
}

// read is the text at an address.
func read(address string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	body, err := open(ctx, address)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	text, err := io.ReadAll(io.LimitReader(body, 16<<20))
	return string(text), err
}

func open(ctx context.Context, address string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("%s: %s", address, res.Status)
	}
	return res.Body, nil
}
