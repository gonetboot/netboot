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

package entries

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/variables"
)

const (
	// longestSlug is what the column holds. One that is made here is shorter, so that something
	// can come after it.
	longestSlug = 255
	longestStem = 200

	// longestLocation is more than most servers take in an address.
	longestLocation = 2000
	longestScript   = 64 << 10
	// room is what the columns hold in which there is a list, as JSON.
	room = 1<<16 - 1
)

// Icons is what an entry can be drawn as: the logo of a system, or a picture of what is none.
// The pages have the same list, in content/systems.ts.
var Icons = []string{
	"debian", "ubuntu", "rhel", "centos", "rocky", "almalinux", "fedora", "opensuse", "alpine", "arch", "proxmox", "windows",
	"rescue", "firmware", "memory", "disk", "shell", "other",
}

// check puts an entry as it is kept, and says all that is wrong with it. What it lacks still
// is not wrong.
func check(tx *gorm.DB, e *models.BootEntry) error {
	wrong := apierr.Fields{}
	e.Name = names.Clean(wrong, "name", e.Name)
	e.Description = names.Comment(wrong, "description", e.Description)
	e.Variables = variables.Clean(wrong, "variables", e.Variables)
	if e.Icon = cmp.Or(e.Icon, "other"); !slices.Contains(Icons, e.Icon) {
		wrong.Add("icon", "There is no such icon. It can be one of %s.", strings.Join(Icons, ", "))
	}
	if !slices.Contains(models.Arches, e.Arch) {
		wrong.Add("arch", "This has to be x86_64, aarch64, i386 or arm.")
	}
	checkLoads(wrong, e)
	if err := checkNames(tx, wrong, e); err != nil {
		return err
	}
	if err := checkTemplate(tx, wrong, e); err != nil {
		return err
	}
	return wrong.Err()
}

// checkLoads leaves nothing of what an entry loads but what its method makes something of.
// Otherwise whoever looks at one has to know which half of it counts.
func checkLoads(wrong apierr.Fields, e *models.BootEntry) {
	given := *e
	e.Kernel, e.Initrds, e.Shim, e.Cmdline = "", []string{}, "", ""
	e.Files, e.WimbootArgs = map[string]string{}, ""
	e.Image, e.Script = "", ""
	switch e.Method {
	case models.MethodLinux:
		e.Kernel = location(wrong, "kernel", given.Kernel)
		e.Initrds = locations(wrong, "initrds", given.Initrds)
		e.Shim = location(wrong, "shim", given.Shim)
		e.Cmdline = variables.Cmdline(wrong, "cmdline", given.Cmdline)
	case models.MethodWindows:
		e.Files = files(wrong, "files", given.Files)
		e.WimbootArgs = variables.Cmdline(wrong, "wimboot_args", given.WimbootArgs)
	case models.MethodImage:
		e.Image = location(wrong, "image", given.Image)
	case models.MethodScript:
		e.Script = script(wrong, "script", given.Script)
	default:
		wrong.Add("method", "This has to be linux, wimboot, iso or ipxe.")
	}
}

// checkNames says when another entry has the name already, or is stored as the same. When
// nobody said what this one is stored as, that follows from its name.
func checkNames(tx *gorm.DB, wrong apierr.Fields, e *models.BootEntry) error {
	var others []models.BootEntry
	if err := tx.Select("name", "slug").Where("id <> ?", e.ID).Find(&others).Error; err != nil {
		return err
	}
	stored := make(map[string]string, len(others))
	for _, other := range others {
		stored[other.Slug] = other.Name
		if strings.EqualFold(other.Name, e.Name) {
			wrong.Add("name", "There is a boot entry called %s already.", other.Name)
		}
	}

	e.Slug = strings.TrimSpace(e.Slug)
	would := names.Slug(e.Slug)
	other, taken := stored[e.Slug]
	switch {
	case e.Slug == "":
		e.Slug = freeSlug(e, stored)
	case e.Slug != would:
		wrong.Add("slug", "This takes small letters, digits, dots, hyphens and underscores, such as %s.", cmp.Or(would, "debian-13"))
	case len(e.Slug) > longestSlug:
		wrong.Add("slug", "This may have %d characters at most.", longestSlug)
	case taken:
		wrong.Add("slug", "%s is stored as this already.", other)
	}
	return nil
}

// freeSlug is made of the name, with the architecture after it when another entry has that,
// and with a number after both when that is not enough: Debian 13 and Debian-13 are two names.
func freeSlug(e *models.BootEntry, stored map[string]string) string {
	slug := names.Slug(e.Name)
	slug = names.Slug(slug[:min(len(slug), longestStem)])
	if _, taken := stored[slug]; slug != "" && !taken {
		return slug
	}
	stem := names.Slug(slug + " " + string(e.Arch))
	slug = stem
	for n := 2; ; n++ {
		if _, taken := stored[slug]; !taken {
			return slug
		}
		slug = fmt.Sprintf("%s-%d", stem, n)
	}
}

func checkTemplate(tx *gorm.DB, wrong apierr.Fields, e *models.BootEntry) error {
	e.Template = nil
	if e.TemplateID == nil {
		return nil
	}
	var file models.Template
	if err := tx.Select("id", "name").Take(&file, *e.TemplateID).Error; err != nil {
		if db.IsNotFound(err) {
			wrong.Add("template_id", "This answer file is not here.")
			return nil
		}
		return err
	}
	e.Template = &file
	return nil
}

// location is where a file is that a machine fetches. A mistake in it would only show on the
// screen of that machine, which nobody looks at.
func location(wrong apierr.Fields, field, given string) string {
	at := strings.TrimSpace(given)
	if why := whyNot(at); why != "" {
		wrong.Add(field, "This %s", why)
	}
	return at
}

func locations(wrong apierr.Fields, field string, given []string) []string {
	all := []string{}
	for _, at := range given {
		if at = strings.TrimSpace(at); at == "" {
			continue
		}
		if why := whyNot(at); why != "" {
			wrong.Add(field, "“%.100s” %s", at, why)
		}
		all = append(all, at)
	}
	fits(wrong, field, all)
	return all
}

// whyNot is the rest of a sentence that begins with where a file is said to be, if there is
// something wrong with that.
func whyNot(at string) string {
	scheme, _, whole := strings.Cut(at, "://")
	address, err := url.Parse(at)
	switch {
	case at == "":
		return ""
	case utf8.RuneCountInString(at) > longestLocation:
		return fmt.Sprintf("is too long. It may have %d characters at most.", longestLocation)
	case strings.ContainsFunc(at, unicode.IsSpace):
		return "has a space in it. Write %20 for one."
	case !utf8.ValidString(at) || strings.ContainsFunc(at, unicode.IsControl):
		return "has a character in it that cannot be seen."
	case strings.HasPrefix(at, "/"):
		return ""
	case !whole || !slices.Contains([]string{"http", "https", "tftp"}, scheme):
		return "is neither a path on this server, which begins with /, nor an http, https or tftp address."
	case err != nil || address.Hostname() == "":
		return "names no server to fetch it from, as http://10.20.0.5/vmlinuz does."
	}
	return ""
}

// files is what wimboot is given, by the names that Windows looks for. Windows does not tell
// BCD from bcd, so neither is that done here.
func files(wrong apierr.Fields, field string, given map[string]string) map[string]string {
	all := map[string]string{}
	for _, typed := range slices.Sorted(maps.Keys(given)) {
		name, at := strings.ToLower(strings.TrimSpace(typed)), strings.TrimSpace(given[typed])
		if at == "" {
			continue // the same as none
		}
		_, twice := all[name]
		why := whyNot(at)
		switch {
		case name == "":
			wrong.Add(field, "Each file needs a name.")
		case strings.ContainsFunc(name, notInAName):
			wrong.Add(field, "“%.100s” can’t be the name of a file. It takes no path and no space.", name)
		case twice:
			wrong.Add(field, "%s is there twice.", name)
		case why != "":
			wrong.Add(field, "“%.100s” %s", at, why)
		}
		all[name] = at
	}
	fits(wrong, field, all)
	return all
}

func notInAName(r rune) bool {
	return r == '/' || r == '\\' || r == utf8.RuneError || unicode.IsSpace(r) || unicode.IsControl(r)
}

func fits(wrong apierr.Fields, field string, all any) {
	if text, err := json.Marshal(all); err != nil || len(text) > room {
		wrong.Add(field, "All of them together are too long. There is room for %d KB.", (room+1)>>10)
	}
}

// script is one of iPXE's own. Its first line is how iPXE knows one, and by itself no script
// yet: a machine would do nothing and say nothing.
func script(wrong apierr.Fields, field, given string) string {
	const begins = "#!ipxe"
	text := strings.TrimSpace(strings.ReplaceAll(given, "\r\n", "\n"))
	rest, is := strings.CutPrefix(text, begins)
	switch {
	case text == "", text == begins:
		return ""
	case !is || !strings.ContainsAny(rest[:1], " \t\n"):
		wrong.Add(field, "It has to begin with %s, or iPXE does not take it for a script.", begins)
	case len(text) > longestScript:
		wrong.Add(field, "A script may have %d KB at most.", longestScript>>10)
	case !utf8.ValidString(text) || strings.ContainsFunc(text, unseen):
		wrong.Add(field, "This has a character in it that cannot be seen.")
	}
	return text
}

func unseen(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }
