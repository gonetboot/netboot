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

package catalogue

import (
	"cmp"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/gonetboot/netboot/models"
)

// Release is one version of a system.
type Release struct {
	Version   string
	Label     string        // such as 13 (Trixie)
	Codename  string        // such as Trixie, for those that have one
	EndOfLife time.Time     // the last day on which whoever makes it mends it, or zero when nobody has said
	Arches    []models.Arch // the most common one first
	Memory    int           // in GB, what installing it takes where that is a lot. 0 is what any machine has

	system System // without its releases
	says   fileRelease
}

// Ended reports whether nobody mends it any more.
func (r Release) Ended(now time.Time) bool {
	return !r.EndOfLife.IsZero() && !now.Before(r.EndOfLife.AddDate(0, 0, 1))
}

// Download is where the files of a release are, for one architecture.
type Download struct {
	// URL is the folder that they are in, or the one file that has all of them inside.
	URL string

	// Files is what to fetch, each by the name that it gets here.
	Files map[string]File

	// Kernel and Initrd are two of these names, for a boot entry. Bootloaders have neither. Shim
	// is one more, for a system that starts with Secure Boot on.
	Kernel string
	Initrd string
	Shim   string

	// Bytes is roughly how much is fetched, and 0 when nobody has measured it.
	Bytes int64
}

// Host is who publishes it, such as deb.debian.org.
func (d Download) Host() string { return host(d.URL) }

// Whole reports whether it is an image that is fetched as it is, because what a machine installs
// is in there as well. It is looked into like one that somebody has.
func (d Download) Whole() bool { return len(d.Files) == 0 && strings.HasSuffix(d.URL, ".iso") }

// File is where to fetch one.
type File struct {
	URL string

	// Inside is its name in what is there, when that is an archive or an image that has others
	// in it too.
	Inside string
}

// Host is who publishes it.
func (f File) Host() string { return host(f.URL) }

// InArchive reports whether it is inside of a .tar.gz, and InImage of an ISO.
func (f File) InArchive() bool { return f.Inside != "" && strings.HasSuffix(f.URL, ".tar.gz") }

// InImage is the same for an ISO.
func (f File) InImage() bool { return f.Inside != "" && strings.HasSuffix(f.URL, ".iso") }

func host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Download says where a release is fetched from. Some have no place that anybody may fetch
// from, and it takes an image that somebody has.
func (r Release) Download(arch models.Arch) (d Download, published bool) {
	mirror := r.mirror(arch)
	if mirror == "" || !slices.Contains(r.Arches, arch) {
		return Download{}, false
	}
	d = Download{URL: mirror, Files: map[string]File{}, Bytes: r.says.Megabytes[arch] * 1_000_000}
	for _, name := range slices.Sorted(maps.Keys(r.says.SyncFiles)) {
		d.Files[name] = at(mirror, r.fill(r.says.SyncFiles[name], arch))
		switch path.Base(name) {
		case "vmlinuz", "linux", "kernel":
			d.Kernel = name
		case "initrd", "initrd.gz", "initrd.img", "initramfs":
			d.Initrd = name
		}
	}
	if shim := r.says.Shim[arch]; shim != "" {
		d.Shim = "boot/shim.efi"
		d.Files[d.Shim] = at(mirror, r.fill(shim, arch))
	}
	return d, true
}

// at is where a file is that the catalogue has the address of, or its name at the mirror. That is
// inside of it when the mirror is no folder. Of any other file that has some inside, the name of
// one is behind its address, after a #.
func at(mirror, said string) File {
	if whole := (File{URL: mirror, Inside: said}); !isAddress(said) && (whole.InArchive() || whole.InImage()) {
		return whole
	}
	if !isAddress(said) {
		said = strings.TrimSuffix(mirror, "/") + "/" + said
	}
	address, inside, _ := strings.Cut(said, "#")
	return File{URL: address, Inside: inside}
}

// Boot is what the boot entry of a release begins with.
type Boot struct {
	Cmdline   string            // some of it is filled in when a machine asks, as in a template
	Template  string            // the name of its answer file, if there is one for it
	Variables map[string]string // for both of them
}

// Boot says how a release is started and installed.
func (r Release) Boot(arch models.Arch) Boot { return r.boot(r.says.Boot, arch) }

// FromImage says the same of one whose files came out of an image, where start is how the kernel
// finds the rest of it. That is in the image too, and fits the kernel, which what the mirror has
// by now may not. What is not in the catalogue has nothing but this to start with.
func (r Release) FromImage(arch models.Arch, start string) Boot {
	b := r.Boot(arch)
	if r.says.Image != nil {
		b = r.fromImage(arch)
	}
	b.Cmdline = cmp.Or(strings.TrimSpace(strings.ReplaceAll(b.Cmdline, "{start}", start)), start)
	return b
}

func (r Release) fromImage(arch models.Arch) Boot {
	b := r.boot(r.says.Image, arch)
	if r.says.Boot != nil {
		// What said where the mirror has something would only mislead whoever reads the entry,
		// unless it is said of an image too.
		maps.DeleteFunc(b.Variables, func(name, _ string) bool {
			_, meant := r.says.Image.Variables[name]
			return !meant && strings.Contains(r.says.Boot.Cmdline, name) && !strings.Contains(r.says.Image.Cmdline, name)
		})
	}
	return b
}

func (r Release) boot(says *fileBoot, arch models.Arch) Boot {
	from := fileBoot{}
	if says != nil {
		from = *says
	}
	b := Boot{Cmdline: r.fill(from.Cmdline, arch), Template: from.Template, Variables: map[string]string{}}
	for _, variables := range []map[string]string{from.Variables, r.says.Variables, r.says.ArchVariables[arch]} {
		for name, value := range variables {
			b.Variables[name] = r.fill(value, arch)
		}
	}
	return b
}

func (r Release) mirror(arch models.Arch) string {
	return strings.ReplaceAll(cmp.Or(r.says.MirrorURLs[arch], r.says.MirrorURL), "{arch}", r.called(arch))
}

// fill puts in what the file leaves open. What is in two brackets is for the machine that asks,
// and stays as it is.
func (r Release) fill(text string, arch models.Arch) string {
	return strings.NewReplacer("{{", "{{",
		"{arch}", r.called(arch), "{version}", r.Version, "{mirror}", r.mirror(arch), "{folder}", Slug(r.system.Name, r.Version, arch),
	).Replace(text)
}

// called is what a system calls an architecture in its addresses. Debian and what is made from
// it have names of their own.
func (r Release) called(arch models.Arch) string {
	if r.system.ID == "debian" || r.system.ID == "ubuntu" {
		switch arch {
		case models.ArchX8664:
			return "amd64"
		case models.ArchAArch64:
			return "arm64"
		}
	}
	return string(arch)
}

func isAddress(text string) bool {
	return strings.HasPrefix(text, "https://") || strings.HasPrefix(text, "http://")
}
