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

package directives_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
)

// typed are answers of every kind to some fields: all that can be chosen, and for the others some
// that somebody may type.
func typed(fields []directives.Field) []map[string]string {
	all := answers(fields)
	all[0] = map[string]string{}
	for _, field := range fields {
		var some []string
		switch field.Type {
		case "text":
			some = []string{"other", `{{ some | default("x") }}`}
		case "words":
			some = []string{"one", "one two three", "one,two"}
		case "arguments":
			some = []string{"one", "one two,three"}
		case "snippets":
			some = []string{`{% include "disk-tuning" %}`, "{% include \"a\" %}\necho hello\n{% include \"b\" %}"}
		}
		if len(some) > 0 && field.Type != "snippets" && (field.Optional || field.Default == "") {
			some = append(some, "")
		}
		for _, answer := range some {
			all = append(all, map[string]string{field.Name: answer})
		}
	}
	return all
}

// settingAt is what a text has of a directive on a line.
func settingAt(t *testing.T, f *directives.Format, text, id string, line int) directives.Setting {
	t.Helper()
	found := read(t, f, text)
	i := slices.IndexFunc(found.Settings, func(s directives.Setting) bool {
		return s.ID == id && slices.ContainsFunc(s.Lines, func(l directives.Lines) bool { return line >= l.From && line <= l.To })
	})
	if i < 0 {
		t.Fatalf("%s is not on line %d of\n%s", id, line, text)
	}
	return found.Settings[i]
}

// linesSorted is a text whose lines are in no order, but for the empty ones, which do not count.
func linesSorted(text string) []string {
	all := slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return line == "" })
	slices.Sort(all)
	return all
}

// Whatever is answered is found in the file again, can be answered in another way there, and can be
// taken out.
func TestWhatIsAnsweredCanBeChanged(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, f := range all.Formats {
		t.Run(string(f.ID), func(t *testing.T) {
			t.Parallel()
			ours := starter(t, f.ID)
			for in, text := range texts(t, f) {
				for _, d := range directivesOf(f) {
					said := map[string]string{} // what it says with some answers, by those
					for i, values := range typed(d.Fields) {
						each := comesAndGoes{T: t, f: f, d: d, said: said, name: fmt.Sprintf("%s with %q in %s", d.ID, values, in), text: text}
						if text == ours || i == 0 { // One file is enough for all that can become of each other.
							each.others = typed(d.Fields)[1:]
						}
						each.check(values)
					}
				}
			}
		})
	}
}

type comesAndGoes struct {
	*testing.T
	f          *directives.Format
	d          *directives.Directive
	said       map[string]string
	name, text string
	others     []map[string]string
}

// same is whether the directive says the same with two sets of answers.
func (c comesAndGoes) same(a, b map[string]string) bool {
	says := func(values map[string]string) string {
		key := fmt.Sprintf("%q", values)
		if _, any := c.said[key]; !any {
			c.said[key] = with(c.T, c.f, "", c.d.ID, values)
		}
		return c.said[key]
	}
	return says(a) == says(b)
}

func (c comesAndGoes) check(values map[string]string) {
	t, f, id := c.T, c.f, c.d.ID
	t.Helper()
	place := check.Must[directives.Edit](t)(f.Place(c.text, id, values))
	once := place.Apply(c.text)
	is := settingAt(t, f, once, id, place.Found)
	if is.Values == nil {
		t.Errorf("%s: nobody can tell what it says", c.name)
		return
	}
	values = maps.Clone(values)
	for _, field := range c.d.Fields {
		if _, given := values[field.Name]; field.Shared && !given {
			values[field.Name] = is.Values[field.Name] // which is as others there have it
		}
	}
	check.True(t, c.name+" is what the file says", c.same(is.Values, values))

	before := wrong(t, f, once)
	for _, other := range c.others {
		change := check.Must[directives.Edit](t)(f.Change(once, id, place.Found, other))
		after := change.Apply(once)
		now := settingAt(t, f, after, id, change.Found)
		want := maps.Clone(values)
		maps.Copy(want, other)
		if now.Values == nil || !c.same(now.Values, want) {
			t.Errorf("%s, and then %q, is %q", c.name, other, now.Values)
			continue
		}
		check.Equal(t, fmt.Sprintf("what is wrong with %s, and then %q", c.name, other), wrong(t, f, after), before)
		back := check.Must[directives.Edit](t)(f.Change(after, id, change.Found, is.Values)).Apply(after)
		if back != once { // Where all of something goes and comes again, it comes beside the same as ever.
			check.Equal(t, fmt.Sprintf("%s, and then %q, and back", c.name, other), linesSorted(back), linesSorted(once))
		}
	}

	out := check.Must[directives.Edit](t)(f.TakeOut(once, id, place.Found)).Apply(once)
	has := lines(t, f, c.text)
	had := len(has[id]) > 0 && !c.d.Repeatable
	for _, other := range directivesOf(f) {
		had = had || (other.InsteadOf == id || c.d.InsteadOf == other.ID) && len(has[other.ID]) > 0
	}
	if !had && c.text != "" {
		check.Equal(t, c.name+" is out again", out, c.text)
	}
}

// Every file of ours says only what the directives know, and says it as they would.
func TestEverySettingOfOursCanBeRead(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, f := range all.Formats {
		ours := []string{starter(t, f.ID)}
		for _, choices := range answers(f.Choices) {
			ours = append(ours, check.Must[string](t)(f.Start(choices)))
		}
		for i, text := range ours {
			found := read(t, f, text)
			name := fmt.Sprintf("%s %d", f.ID, i)
			check.Equal(t, "what nobody knows in "+name, found.ByHand, []directives.Lines(nil))
			for _, s := range found.Settings {
				check.True(t, fmt.Sprintf("%s has %s, which can be read", name, s.ID), s.Values != nil)
				edit := check.Must[directives.Edit](t)(f.Change(text, s.ID, s.Lines[0].From, nil))
				check.Equal(t, fmt.Sprintf("%s after nothing was changed on line %d", name, s.Lines[0].From), edit.Apply(text), text)
			}
		}
	}
}

func TestAnAnswerIsReadHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, c := range []struct {
		format   models.Format
		text, id string
		want     map[string]string // or nil, where it says what the directive does not
	}{
		{"preseed", "d-i   debian-installer/locale\tstring  de_DE.UTF-8  \n", "locale", map[string]string{"locale": "de_DE.UTF-8"}},
		{"preseed", "d-i pkgsel/include string curl htop \\\n  vim\n", "packages", map[string]string{"packages": "curl\nhtop\nvim"}},
		{"preseed", "d-i pkgsel/include string {{ ours }} curl{% if a %} vim{% endif %}\n", "packages", map[string]string{"packages": "{{ ours }}\ncurl\n{% if a %} vim{% endif %}"}},
		{"preseed", "d-i partman-auto/expert_recipe string mine :: 1 1 1 ext4 .\n", "recipe", nil},
		{"preseed", "d-i preseed/late_command string in-target true\n", "late-command", nil},
		{"preseed", "popularity-contest popularity-contest/participate boolean true\n", "no-popcon", nil},
		{"preseed", "d-i passwd/root-password password a\nd-i passwd/root-password-again password a\n", "root-password", nil},
		{"preseed", "d-i mirror/http/hostname string a\n# Why\nd-i mirror/http/directory string /b\n", "mirror", map[string]string{"host": "a", "path": "/b"}},
		{"preseed", "d-i mirror/http/hostname string a\n", "mirror", map[string]string{"host": "a"}}, // The directory is not said.
		{"preseed", "d-i passwd/username string a\nd-i passwd/user-fullname string A B\nd-i passwd/user-default-groups string sudo adm\n", "user",
			map[string]string{"username": "a", "fullname": "A B"}}, // Nor is whether it may use sudo in any way that is known.

		{"kickstart", "lang en_US.UTF-8 --addsupport=de_DE\n", "lang", nil},
		{"kickstart", "keyboard 'us' # ours\n", "keyboard", map[string]string{"layout": "us"}},
		{"kickstart", "keyboard --xlayouts='us','de'\n", "keyboard", map[string]string{"layout": "'us','de'"}},
		{"kickstart", "keyboard --xlayouts=\"us\" --vckeymap=us\n", "keyboard", map[string]string{"layout": "us"}},
		{"kickstart", "keyboard --xlayouts=de --vckeymap=us\n", "keyboard", nil},
		{"kickstart", "timezone --utc \\\n  Europe/Berlin\n", "timezone", map[string]string{"zone": "Europe/Berlin", "utc": "true"}},
		{"kickstart", "firewall --service=\"ssh,http\" --enabled\n", "firewall", map[string]string{"services": "ssh\nhttp"}},
		{"kickstart", "url --url=http://a/b\n", "url", map[string]string{"url": "http://a/b"}},
		{"kickstart", "autopart\n", "autopart", map[string]string{"type": "lvm"}},
		{"kickstart", "autopart --type=thinp\n", "autopart", map[string]string{"type": "thinp"}},
		{"kickstart", "autopart --type=thinp --encrypted\n", "autopart", nil},
		{"kickstart", "bootloader --append=\"a b=c\" --location=mbr\n", "bootloader", map[string]string{"options": "a b=c"}},
		{"kickstart", "bootloader --location=partition\n", "bootloader", nil},
		{"kickstart", "rootpw --plaintext a\n", "rootpw", nil},
		{"kickstart", "%packages\n@^minimal-environment\n# Not these\n-iwl* # radios\n\nvim\n%end\n", "packages",
			map[string]string{"environment": "@^minimal-environment", "packages": "-iwl*\nvim"}},
		{"kickstart", "%post\n  # Say so\n  echo a\n%end\n", "post", map[string]string{"snippets": "  # Say so\n  echo a"}},
		{"kickstart", "%post --nochroot\necho a\n%end\n", "post", nil},

		{"cloud-init", "autoinstall:\n  locale: 'en_GB.UTF-8' # ours\n", "locale", map[string]string{"locale": "en_GB.UTF-8"}},
		{"cloud-init", "autoinstall:\n  locale: 'it''s'\n", "locale", map[string]string{"locale": "'it''s'"}},
		{"cloud-init", "autoinstall:\n  packages: [ curl,vim ]\n", "packages", map[string]string{"packages": "curl\nvim"}},
		{"cloud-init", "autoinstall:\n  packages:\n  - curl # to fetch\n  # An editor\n  - vim\n", "packages", map[string]string{"packages": "curl\nvim"}},
		{"cloud-init", "autoinstall:\n  late-commands:\n    - echo a\n", "late-command", map[string]string{"command": "echo a"}},
		{"cloud-init", "autoinstall:\n  storage:\n    layout: {name: lvm}\n", "storage", nil},
		{"cloud-init", "autoinstall:\n  storage:\n    layout:\n      name: lvm\n", "storage", map[string]string{"layout": "lvm", "size": "largest"}},

		{"autoyast", "<profile><keyboard><keymap>de</keymap></keyboard></profile>", "keyboard", map[string]string{"keymap": "de"}},
		{"autoyast", "<profile><keyboard>\n<!-- ours --><keymap> de </keymap>\n</keyboard></profile>", "keyboard", map[string]string{"keymap": "de"}},
		{"autoyast", "<profile><keyboard><keymap/></keyboard></profile>", "keyboard", nil},
		{"unattend", "<unattend><settings pass='specialize'><component name='Microsoft-Windows-Shell-Setup'><RegisteredOwner>A &amp; B</RegisteredOwner></component></settings></unattend>",
			"owner", map[string]string{"owner": "A & B", "organisation": ""}},
		{"ignition", "{\"ignition\":{\"version\":\"3.3.0\"}}", "version", map[string]string{"version": "3.3.0"}},
		{"ignition", "{\"kernelArguments\": {\"shouldExist\": [\n\"quiet\",\"console=ttyS0,115200n8\"\n]}}", "kernel-arguments",
			map[string]string{"arguments": "quiet\nconsole=ttyS0,115200n8"}},
	} {
		f := check.Must[*directives.Format](t)(all.Format(c.format))
		found := read(t, f, c.text)
		i := slices.IndexFunc(found.Settings, func(s directives.Setting) bool { return s.ID == c.id })
		if i < 0 {
			t.Errorf("%s is not in\n%s", c.id, c.text)
			continue
		}
		check.Equal(t, c.text, found.Settings[i].Values, c.want)
	}
}

// turns checks what a text is once a setting on a line has other answers, which are name=value.
func turns(t *testing.T, f *directives.Format, text, id string, line int, want string, values ...string) {
	t.Helper()
	given := map[string]string{}
	for _, v := range values {
		name, value, _ := strings.Cut(v, "=")
		given[name] = value
	}
	edit, err := f.Change(text, id, line, given)
	check.OK(t, err)
	if got := edit.Apply(text); got != want {
		t.Errorf("%s with %v\n--- got\n%s\n--- want\n%s", id, values, got, want)
	}
}

func goes(t *testing.T, f *directives.Format, text, id string, line int, want string) {
	t.Helper()
	edit, err := f.TakeOut(text, id, line)
	check.OK(t, err)
	if got := edit.Apply(text); got != want {
		t.Errorf("without %s\n--- got\n%s\n--- want\n%s", id, got, want)
	}
}

// What somebody wrote round an answer, and how, is theirs.
func TestOnlyTheAnswerChanges(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	preseed := check.Must[*directives.Format](t)(all.Format("preseed"))
	kickstart := check.Must[*directives.Format](t)(all.Format("kickstart"))
	ubuntu := check.Must[*directives.Format](t)(all.Format("cloud-init"))
	windows := check.Must[*directives.Format](t)(all.Format("unattend"))
	ignition := check.Must[*directives.Format](t)(all.Format("ignition"))

	turns(t, preseed, "# Where\nd-i  debian-installer/locale string de_DE {# ours #}\n\nd-i a/b string c\n", "locale", 2,
		"# Where\nd-i  debian-installer/locale string en_GB {# ours #}\n\nd-i a/b string c\n", "locale=en_GB")
	turns(t, preseed, "d-i mirror/country string manual\n# Ours\nd-i mirror/http/hostname string a\n\nd-i mirror/http/directory string /b\n", "mirror", 5,
		"d-i mirror/country string manual\n# Ours\nd-i mirror/http/hostname string c\n\nd-i mirror/http/directory string /b\n", "host=c")
	turns(t, preseed, "d-i pkgsel/include string a b{% if packages %} {{ packages }}{% endif %} {# why #}\n\n", "packages", 1,
		"d-i pkgsel/include string a c{% if packages %} {{ packages }}{% endif %} {# why #}\n\n", "packages=a c")
	turns(t, kickstart, "keyboard --xlayouts='us' --vckeymap=us # ours\n", "keyboard", 1, "keyboard --xlayouts='de' --vckeymap=de # ours\n", "layout=de")
	turns(t, kickstart, "keyboard 'us'\n", "keyboard", 1, "keyboard it's\n", "layout=it's") // It would end those.
	turns(t, kickstart, "%packages\n@core\n# An editor\nvim # this one\n\ncurl\n%end\n", "packages", 4,
		"%packages\n@core\n# An editor\nvim # this one\ntmux\n\ncurl\n%end\n", "packages=vim tmux curl")
	turns(t, kickstart, "%packages\n@core\nvim\n%end\n", "packages", 4, "%packages\n@core\n%end\n", "packages=")
	turns(t, kickstart, "%post\necho a\n%end\n", "post", 1, "%post\necho a\necho b\n%end\n", "snippets=echo a\necho b")
	turns(t, ubuntu, "autoinstall:\n    locale: 'en_GB' # ours\n    packages: [curl, vim]\n", "locale", 2,
		"autoinstall:\n    locale: 'de_DE' # ours\n    packages: [curl, vim]\n", "locale=de_DE")
	turns(t, ubuntu, "autoinstall:\n    packages: [curl, vim] # ours\n", "packages", 2, "autoinstall:\n    packages: [curl, htop] # ours\n", "packages=curl,htop")
	turns(t, ubuntu, "autoinstall:\n  packages:\n  # For people\n  - vim\n  - curl # for scripts\n", "packages", 2,
		"autoinstall:\n  packages:\n  # For people\n  - vim\n  - htop\n  - curl # for scripts\n", "packages=vim htop curl")
	turns(t, ubuntu, "autoinstall:\n  packages:\n  - vim\n  # For scripts\n  - curl\n", "packages", 2,
		"autoinstall:\n  packages:\n  - htop\n  - vim\n  # For scripts\n  - curl\n", "packages=htop vim curl")
	turns(t, ubuntu, "autoinstall:\n      packages:\n            - vim\n", "packages", 2,
		"autoinstall:\n      packages:\n            - vim\n            - htop\n", "packages=vim htop")
	turns(t, windows, "<unattend><settings pass=\"specialize\"><component name=\"Microsoft-Windows-Shell-Setup\"><RegisteredOwner>a</RegisteredOwner></component></settings></unattend>", "owner", 1,
		"<unattend><settings pass=\"specialize\"><component name=\"Microsoft-Windows-Shell-Setup\"><RegisteredOwner>A &amp; {{ b & c }}</RegisteredOwner></component></settings></unattend>", "owner=A & {{ b & c }}")
	turns(t, ignition, "{\"kernelArguments\": {\"shouldExist\": [\"quiet\"]}}", "kernel-arguments", 1,
		"{\"kernelArguments\": {\"shouldExist\": [\"quiet\", \"a=b,c\"]}}", "arguments=quiet a=b,c")

	// Of two, it is the one that is meant.
	either := "{% if a %}\nselinux --permissive\n{% else %}\nselinux --enforcing\n{% endif %}\n"
	turns(t, kickstart, either, "selinux", 4, strings.Replace(either, "enforcing", "disabled", 1), "mode=disabled")
	turns(t, kickstart, either, "selinux", 2, strings.Replace(either, "permissive", "disabled", 1), "mode=disabled")
	turns(t, kickstart, "repo --name=\"a\" --baseurl=\"b\"\nrepo --name=\"c\" --baseurl=\"d\"\n", "extra-repo", 2,
		"repo --name=\"a\" --baseurl=\"b\"\nrepo --name=\"e\" --baseurl=\"d\"\n", "name=e")
}

func TestWhatNobodyCouldTellIsAnsweredAnew(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	preseed := check.Must[*directives.Format](t)(all.Format("preseed"))
	kickstart := check.Must[*directives.Format](t)(all.Format("kickstart"))

	turns(t, kickstart, "text\nlang en_US.UTF-8 --addsupport=de_DE\ntext\n", "lang", 2, "text\nlang de_DE\ntext\n", "lang=de_DE")
	turns(t, preseed, "d-i passwd/root-password password a\nd-i passwd/root-password-again password a\nd-i a/b string c\n", "root-password", 1,
		"d-i passwd/root-login boolean true\nd-i passwd/root-password-crypted password {{ root_password_crypted | default(\"*\", true) }}\nd-i a/b string c\n")

	// What was said in its own way stays until there is an answer to that.
	user := "d-i passwd/username string a\nd-i passwd/user-fullname string A\nd-i passwd/user-default-groups string sudo adm\n"
	turns(t, preseed, user, "user", 1, strings.Replace(user, "string a\n", "string b\n", 1), "username=b")
	turns(t, preseed, user, "user", 1, strings.Replace(user, "sudo adm", "sudo", 1), "sudo=true")
	turns(t, preseed, user, "user", 1, strings.Replace(user, " sudo adm", "", 1), "sudo=false")

	// So does what is not said at all.
	turns(t, preseed, "d-i mirror/http/hostname string a\n", "mirror", 1, "d-i mirror/http/hostname string b\n", "host=b")
	turns(t, preseed, "d-i mirror/http/hostname string a\n", "mirror", 1,
		"d-i mirror/http/hostname string a\nd-i mirror/http/directory string {{ mirror_path | default(\"/debian\") }}\n", `path={{ mirror_path | default("/debian") }}`)
}

func TestOneWayBecomesTheOther(t *testing.T) {
	f := format(t, "kickstart")
	turns(t, f, "# Root\nrootpw --plaintext a\ntext\n", "rootpw-locked", 2, "# Root\nrootpw --lock\ntext\n")
	turns(t, f, "autopart --type=lvm\ntext\n", "disk-layout", 1,
		"reqpart\npart /boot --fstype={{ filesystem }} --size=1024\npart swap --fstype=swap --size=2048\npart / --fstype={{ filesystem }} --size=1 --grow\ntext\n", "swap=2048")
	either := "{% if a %}\nrootpw --iscrypted b\n{% else %}\nrootpw --lock\n{% endif %}\n"
	turns(t, f, either, "rootpw", 4, strings.Replace(either, "rootpw --lock", `rootpw --iscrypted {{ root_password_crypted | default("*", true) }}`, 1))
}

// The file system of a partition is that which the installer is told of beside it.
func TestWhatTwoSettingsShareIsOneAnswer(t *testing.T) {
	f := format(t, "preseed")
	text := with(t, f, "d-i partman/default_filesystem string ext4\n", "recipe", nil)
	says := func(name, text, want string) {
		t.Helper()
		for _, s := range read(t, f, text).Settings {
			check.Equal(t, name+": "+s.ID, s.Values["filesystem"], want)
		}
	}
	says("as the other has it", text, "ext4")
	text = with(t, f, text, "recipe", map[string]string{"filesystem": "xfs"})
	says("put in with another", text, "xfs")
	text = check.Must[directives.Edit](t)(f.Change(text, "filesystem", lines(t, f, text)["filesystem"][0], map[string]string{"filesystem": "btrfs"})).Apply(text)
	says("changed", text, "btrfs")
}

func TestASettingGoesWithAllThatIsOnlyThereForIt(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	kickstart := check.Must[*directives.Format](t)(all.Format("kickstart"))
	ubuntu := check.Must[*directives.Format](t)(all.Format("cloud-init"))
	windows := check.Must[*directives.Format](t)(all.Format("unattend"))
	ignition := check.Must[*directives.Format](t)(all.Format("ignition"))
	suse := check.Must[*directives.Format](t)(all.Format("autoyast"))
	preseed := check.Must[*directives.Format](t)(all.Format("preseed"))

	goes(t, kickstart, "text\n\n{% if a %}\n# Safe\nselinux --permissive\n{% endif %}\n\nlang C\n", "selinux", 5, "text\n\nlang C\n")
	goes(t, kickstart, "{% if a %}\nselinux --permissive\n{% else %}\nselinux --enforcing\n{% endif %}\n", "selinux", 4, "{% if a %}\nselinux --permissive\n{% else %}\n{% endif %}\n")
	goes(t, kickstart, "{% if a %}\nselinux --permissive\n{% include \"b\" %}\n{% endif %}\n", "selinux", 2, "{% if a %}\n{% include \"b\" %}\n{% endif %}\n")
	goes(t, ubuntu, "autoinstall:\n  version: 1\n  late-commands:\n  - echo a\n", "late-command", 4, "autoinstall:\n  version: 1\n")
	goes(t, ubuntu, "autoinstall:\n  late-commands:\n  - echo a\n  - echo b\n", "late-command", 3, "autoinstall:\n  late-commands:\n  - echo b\n")
	goes(t, windows, "<unattend>\n<settings pass=\"specialize\">\n<component name=\"Microsoft-Windows-Shell-Setup\">\n<RegisteredOwner>a</RegisteredOwner>\n</component>\n</settings>\n</unattend>\n",
		"owner", 4, "<unattend>\n</unattend>\n")
	goes(t, ignition, "{\n  \"ignition\": {\"version\": \"3.3.0\"},\n  \"kernelArguments\": {\"shouldExist\": [\"a\"]}\n}\n", "kernel-arguments", 3, "{\n  \"ignition\": {\"version\": \"3.3.0\"}\n}\n")
	goes(t, ignition, "{\n  \"kernelArguments\": {\"shouldExist\": [\"a\"]},\n  \"ignition\": {\"version\": \"3.3.0\"}\n}\n", "kernel-arguments", 2, "{\n  \"ignition\": {\"version\": \"3.3.0\"}\n}\n")

	// Lines that go with one go too, but not those in another branch, which are for other machines.
	mirror := "d-i mirror/http/hostname string a\nd-i apt-setup/use_mirror boolean true\n"
	goes(t, preseed, mirror, "mirror", 1, "")
	goes(t, preseed, "{% if a %}\n"+mirror+"{% else %}\nd-i apt-setup/no_mirror boolean true\n{% endif %}\n", "mirror", 2,
		"{% if a %}\n{% else %}\nd-i apt-setup/no_mirror boolean true\n{% endif %}\n")

	// A package stays that something else may want as well.
	text := with(t, suse, with(t, suse, "", "software", map[string]string{"packages": "vim"}), "firewall", nil)
	out := check.Must[directives.Edit](t)(suse.TakeOut(text, "firewall", lines(t, suse, text)["firewall"][0])).Apply(text)
	check.True(t, "the firewall is gone", !strings.Contains(out, "<firewall>"))
	check.Contains(t, out, "<package>firewalld</package>")
}

func TestASettingHasToBeWhereItIsSaidToBe(t *testing.T) {
	f := format(t, "kickstart")
	for _, do := range []func(text, id string, line int) (directives.Edit, error){
		func(text, id string, line int) (directives.Edit, error) { return f.Change(text, id, line, nil) }, f.TakeOut,
	} {
		_, err := do("lang C\ntext\n", "lang", 2)
		check.Code(t, err, apierr.CodeNotFound)
		_, err = do("lang C\n", "colour", 1)
		check.Code(t, err, apierr.CodeNotFound)
		_, err = do(strings.Repeat("lang C\n", models.BodySize/6), "lang", 1)
		check.Code(t, err, apierr.CodeTooLarge)
	}
	_, err := f.Change("selinux --enforcing\n", "selinux", 1, map[string]string{"mode": "a lot"})
	check.Field(t, err, "mode", "one of")
	_, err = check.Must[*directives.Format](t)(first(load(t)).Format("cloud-init")).Change("autoinstall:\n  locale: a\n", "locale", 2, map[string]string{"locale": "\"b"})
	check.Code(t, err, apierr.CodeInvalid)

	// With the line ends of Windows it is the same.
	turns(t, f, "text\r\nlang C\r\n", "lang", 2, "text\r\nlang de_DE\r\n", "lang=de_DE")
}

func first[A, B any](a A, _ B) A { return a }

// Of a long script it is not worked out how the old one and the new one are best laid over each other,
// which would take all the memory there is.
func TestALongScriptIsChangedInTime(t *testing.T) {
	f := format(t, "kickstart")
	script := func(word string) string { return strings.TrimSpace(strings.Repeat(word+" %d\n", 20_000)) }
	text := "%post\n# Ours\n" + script("a") + "\n%end\ntext\n"
	turns(t, f, text, "post", 1, strings.ReplaceAll(text, "a %d", "b %d"), "snippets=# Ours\n"+script("b"))
}
