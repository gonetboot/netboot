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
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestReadingSaysWhatIsThereAndOnWhichLine(t *testing.T) {
	f, text := format(t, "kickstart"), starter(t, "kickstart")
	found := read(t, f, text)
	check.Equal(t, "nothing is wrong", found.Problems, []directives.Problem(nil))
	for id, start := range map[string]string{
		"lang": "lang ", "keyboard": "keyboard ", "timezone": "timezone ", "rootpw": "rootpw --iscrypted",
	} {
		check.Equal(t, id, linesIn(found)[id], []int{lineOf(t, text, start)})
	}
	var parts [][2]int
	for _, s := range f.Sections {
		there := 0
		for _, d := range s.Directives {
			if len(linesIn(found)[d.ID]) > 0 {
				there++
			}
		}
		parts = append(parts, [2]int{there, len(s.Directives)})
	}
	check.Equal(t, "how much of each part is there", parts, [][2]int{{3, 4}, {3, 3}, {1, 2}, {1, 4}, {4, 5}, {3, 4}, {1, 1}, {2, 2}})
	check.Equal(t, "with the line ends of Windows", read(t, f, strings.ReplaceAll(text, "\n", "\r\n")), found)
}

func TestWhatIsNeededAndWhatIsThereTwice(t *testing.T) {
	f := format(t, "kickstart")
	lines := strings.Split(starter(t, "kickstart"), "\n")
	lines = slices.DeleteFunc(lines, func(line string) bool { return strings.HasPrefix(line, "timezone ") })
	first := lineOf(t, strings.Join(lines, "\n"), "selinux ")
	lines = slices.Insert(lines, first, "", "selinux --permissive")
	check.Equal(t, "the problems", read(t, f, strings.Join(lines, "\n")).Problems, []directives.Problem{
		{Title: "“Time zone” is missing", More: "The installer stops without it, or stops to ask.", Stops: true, Mend: "timezone"},
		{Title: "“SELinux” is set more than once", More: fmt.Sprintf("Also on line %d.", first), Line: first + 2, Also: first},
	})
}

func missing(t *testing.T, f *directives.Format, text string) []string {
	t.Helper()
	var ids []string
	for _, p := range read(t, f, text).Problems {
		if p.Line == 0 && p.Mend != "" {
			ids = append(ids, p.Mend)
		}
	}
	return ids
}

func TestTheAlternativeIsAsGood(t *testing.T) {
	f := format(t, "kickstart")
	check.Equal(t, "with nothing in it", missing(t, f, ""),
		[]string{"text", "reboot", "lang", "keyboard", "timezone", "network-static", "rootpw", "firstboot", "disk", "disk-layout", "bootloader", "packages"})
	check.Equal(t, "with the others", missing(t, f, "graphical\nhalt\nlang C\nkeyboard us\ntimezone UTC\nnetwork --bootproto=dhcp\nrootpw --lock\nfirstboot --disable\nclearpart --all\nautopart\nbootloader\n"),
		[]string{"packages"})
	check.Equal(t, "both of them", wrong(t, f, "autopart\nrootpw --lock\npart / --size=1\nrootpw x\n"), []string{
		"3: “Partitions” is set in two ways. “As the installer likes” is on line 1, and a machine can only have one of them.",
		"4: “Root signs in” is set in two ways. “Only by key” is on line 2, and a machine can only have one of them.",
	})
	check.Equal(t, "the other way round", wrong(t, f, "rootpw x\nrootpw --lock\n"), []string{
		"2: “Root signs in” is set in two ways. “By password” is on line 1, and a machine can only have one of them.",
	})
	var also []int
	for _, p := range read(t, f, "rootpw x\nrootpw --lock\n").Problems {
		if p.Also > 0 {
			also = append(also, p.Also)
		}
	}
	check.Equal(t, "the line of the other one", also, []int{1})
}

// Somebody has to be able to sign in, and there are several ways to see to that.
func TestAnInstallerThatIsToldWhoSignsInAsksNobody(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, c := range []struct {
		format         models.Format
		missing        string
		text           string
		enough, tooFew []string
	}{
		{
			format: models.FormatPreseed, missing: "root-password", text: "%s\n",
			enough: []string{"d-i passwd/root-login boolean false", "d-i passwd/root-password-crypted password *", "d-i passwd/root-password password {{ a }}"},
			tooFew: []string{"", "d-i passwd/root-login boolean true", "d-i passwd/make-user boolean false", "#d-i passwd/root-login boolean false"},
		},
		{
			format: models.FormatKickstart, missing: "rootpw", text: "%s\n",
			enough: []string{"rootpw --lock", "user --name=ops --groups=adm,wheel", "user --groups wheel --name ops", "sshkey --username=root 'ssh-ed25519 AAAA'"},
			tooFew: []string{"", "user --name=ops", "user --name=wheel --groups=adm", "sshkey --username=ops 'ssh-ed25519 AAAA'"},
		},
		{
			format: models.FormatCloudInit, missing: "identity", text: "#cloud-config\nautoinstall:\n  version: 1\n%s\n",
			enough: []string{"  identity:\n    username: ops", "  user-data:\n    users: []", "  interactive-sections:\n    - identity"},
			tooFew: []string{"", "  ssh:\n    install-server: true"},
		},
	} {
		f := check.Must[*directives.Format](t)(all.Format(c.format))
		for _, line := range c.enough {
			check.Equal(t, line, slices.Contains(missing(t, f, fmt.Sprintf(c.text, line)), c.missing), false)
		}
		for _, line := range c.tooFew {
			check.Equal(t, "only "+line, slices.Contains(missing(t, f, fmt.Sprintf(c.text, line)), c.missing), true)
		}
	}
}

func TestWhatAFileMayHaveSeveralOfIsNotThereTwice(t *testing.T) {
	f := format(t, "kickstart")
	for _, text := range []string{
		"network --device=a\nnetwork --device=b\nnetwork --bootproto=dhcp --device=c\n",
		"%post\ntrue\n%end\n%post --nochroot\ntrue\n%end\n",
		"part / --size=1\npart /boot --size=1\n%include /tmp/netboot-disk.ks\n",
		"ignoredisk --only-use=sda\nautopart\n",
		"{% if a %}\nlang C\n{% else %}\nlang B\n{% endif %}\n{% if b %}\nlang D\n{% endif %}\nlang E\n",
		"{% for name in names %}\nlang {{ name }}\n{% endfor %}\nlang C\n",
	} {
		check.Equal(t, text, wrong(t, f, text), []string(nil))
	}
	check.Equal(t, "one that is there twice", wrong(t, f, "{% if a %}\nlang C\n{% endif %}\nlang D\n# Once more\nlang E\n"),
		[]string{"6: “Language” is set more than once. Also on line 4."})
}

func TestSectionsOfAKickstart(t *testing.T) {
	f := format(t, "kickstart")
	for text, want := range map[string][]string{
		"%packages\n@core\n%include /tmp/more\n%end\n": nil,
		"text\n%packages\n@core\n":                     {"2: %packages has no %end. All that comes after it is read as a part of it."},
		"%pre\ntrue\n%packages\n@core\n%end\n":         {"1: %pre has no %end. All that comes after it is read as a part of it."},
		"text\n%end\n":                                 {"2: This %end ends nothing. There is no section before it that has not ended."},
		"%packages\n%end\n\nselinux --enforcing\n":     {"4: selinux comes after a section. Commands go before the first section, such as %packages."},
		"%packages\n%end\nselinux\nlang C\n%end\n": {
			"3: selinux comes after a section. Commands go before the first section, such as %packages. This one and 1 more come after it.",
			"5: This %end ends nothing. There is no section before it that has not ended.",
		},
		"{% if a %}\n%post\n{% else %}\n%post --nochroot\n{% endif %}\ntrue\n%end\n": nil,
		"%post\ntrue\n{% if a %}\n%end\n{% else %}\n%end\n{% endif %}\n":             nil,
	} {
		check.Equal(t, text, wrong(t, f, text), want)
	}
	check.True(t, "nobody gets a thousand of them", len(read(t, f, strings.Repeat("%end\n", 1000)).Problems) < 200)
}

// YAML knows more ways to end a line than anybody else, and counts them.
func TestAMistakeAfterAnOddLineEndIsSaidToo(t *testing.T) {
	f := format(t, "cloud-init")
	for _, end := range []string{"\u2028", "\u2029", "\u0085", "\r"} {
		text := "a: 'b\n" + end + "\n\n\n\n" + strings.Repeat(end, 4)
		check.True(t, fmt.Sprintf("something is said of %q", text), len(read(t, f, text).Problems) > 0)
	}
}

func TestALineThatTakesTheNextOneWithIt(t *testing.T) {
	f := format(t, "preseed")
	const joined = "The next line becomes a part of this one. A tag at the end of a line takes the line break with it. Leave an empty line after it."
	check.Equal(t, "a condition at the end of a line", wrong(t, f, "d-i a/b string c{% if d %} e{% endif %}\nd-i f/g string h\n"), []string{"1: " + joined})
	check.Equal(t, "a comment at the end of a line", wrong(t, f, "\nd-i a/b string c {# why #}\nd-i f/g string h\n"), []string{"2: " + joined})
	for _, text := range []string{
		"d-i a/b string c{% if d %} e{% endif %}\n\nd-i f/g string h\n",
		"d-i a/b string c{% if d %} e{% endif +%}\nd-i f/g string h\n",
		"{% if d %} {# why #}\nd-i a/b string c {{ e }}\n{% endif %}\nd-i f/g string h{% if d %} e{% endif %}",
		"d-i a/b string {% filter oneline %}\nc {{ d }}\n{% if e %}\nf {% endif %}\ng\n{% endfilter %}\n",
	} {
		check.Equal(t, text, wrong(t, f, text), []string(nil))
	}
	all, _ := load(t)
	xml := check.Must[*directives.Format](t)(all.Format("unattend"))
	check.Equal(t, "where it does no harm", wrong(t, xml, "<unattend>{% if a %} {% endif %}\n</unattend>"), []string(nil))
}

func TestAWindowsSettingHasToBeInItsPass(t *testing.T) {
	f := format(t, "unattend")
	file := func(specialize, oobe string) string {
		return strings.NewReplacer("COMPONENT", `component name="Microsoft-Windows-Shell-Setup"`).Replace(
			"<unattend>\n<settings pass=\"specialize\">\n<COMPONENT>" + specialize + "</component>\n</settings>\n" +
				"<settings pass=\"oobeSystem\">\n<COMPONENT>" + oobe + "</component>\n</settings>\n</unattend>")
	}
	check.Equal(t, "a name where it is not read", slices.DeleteFunc(read(t, f, file("", "<ComputerName>a</ComputerName>")).Problems, func(p directives.Problem) bool { return p.Line == 0 }),
		[]directives.Problem{{
			Title: "“Computer name” is not where it is read",
			More:  `It is in <settings pass="oobeSystem">, and belongs in <settings pass="specialize">.`,
			Line:  6, Mend: "computer-name",
		}})
	for _, fine := range []string{
		file("<ComputerName>a</ComputerName>", ""),
		file("", "<TimeZone>UTC</TimeZone>"), // Read in both of them.
		file("<timezone>UTC</timezone>", ""), // Windows takes any letters.
		file("", "<Other><ComputerName>a</ComputerName></Other>"),
	} {
		check.Equal(t, fine, wrong(t, f, fine), []string(nil))
	}
	check.Equal(t, "one that is needed and somewhere else is not missing", missing(t, f, file("<OOBE/>", "")), []string{"admin-password"})
}

func TestANameThatNobodyKnows(t *testing.T) {
	ubuntu := format(t, "cloud-init")
	found := wrong(t, ubuntu, "autoinstall:\n  packges:\n    - a\n  {{ b }}: c\n  frobnicate: d\n  network:\n    version: 2\n    renderer: networkd\n")
	check.Equal(t, "unknown keys", len(found), 2)
	check.Contains(t, found[0], "2: Ubuntu’s installer has no setting called “packges”. The nearest is packages. With version: 1 ")
	check.Contains(t, found[1], "5: Ubuntu’s installer has no setting called “frobnicate”. With version: 1 ")

	// The version of its network is not that of the file.
	check.True(t, "the version is still missing", slices.Contains(missing(t, ubuntu, "autoinstall:\n  network:\n    version: 2\n"), "version"))

	all, _ := load(t)
	f := check.Must[*directives.Format](t)(all.Format("unattend"))
	component := func(name string) string {
		return "<unattend>\n<settings pass=\"specialize\">\n<component name=\"" + name + "\"/>\n</settings>\n</unattend>"
	}
	check.Contains(t, strings.Join(wrong(t, f, component("Microsoft-Windows-Shel-Setup")), "\n"), "The nearest is Microsoft-Windows-Shell-Setup. ")
	check.Equal(t, "a pass", wrong(t, f, "<unattend>\n<settings pass=\"specialise\"/>\n</unattend>"), []string{
		"2: “specialise” is not a pass of Windows. The nearest is specialize. A setting does something only in a pass that it belongs to.",
	})
	check.Equal(t, "in other letters", wrong(t, f, component("microsoft-windows-shell-setup")), []string(nil))
	check.Equal(t, "one that depends on the machine", wrong(t, f, component("{{ name }}")), []string(nil))
}

func TestWhatNewerInstallersStopAt(t *testing.T) {
	f := format(t, "kickstart")
	check.Equal(t, "but not in a script", wrong(t, f, "authselect --enableshadow --passalgo=sha512\nauth --enableshadow\n%post\nauthconfig --update\n%end\n"), []string{
		"1: authselect does not know these options. It takes a command, such as select sssd. The installer of RHEL 10 stops at an " +
			"error here and waits for somebody. Passwords are shadowed and hashed without this line.",
		"2: This is gone from RHEL 10. Its installer stops here. Passwords are shadowed and hashed without this line.",
	})
	check.Equal(t, "what they take", wrong(t, f, "authselect select sssd with-mkhomedir\n"), []string(nil))
}

// Whatever else is answered, these make Debian's installer wait for somebody.
func TestWhatDebiansInstallerStopsAndAsksAbout(t *testing.T) {
	f := format(t, "preseed")
	const password = "The installer stops here and asks for root’s password. It does so for an empty one and for one that begins with a “!”. A star locks the password, and asks nothing."
	const name = "Debian keeps this name for itself. The installer stops here and asks for another one, such as ops."
	for text, want := range map[string][]string{
		"d-i passwd/root-password-crypted password\n":            {"1: " + password},
		"\nd-i passwd/root-password-crypted password !\n":        {"2: " + password},
		"d-i passwd/root-password-crypted password *\n":          nil,
		"d-i passwd/root-password-crypted password $6$a$b\n":     nil,
		"d-i passwd/root-password-crypted password {{ hash }}\n": nil,
		"d-i passwd/username string admin\n":                     {"1: " + name},
		"d-i passwd/username string administrator\n":             nil,
		"d-i passwd/username string ops\n":                       nil,
	} {
		check.Equal(t, text, wrong(t, f, text), want)
	}
	for _, account := range f.Sections {
		for _, d := range account.Directives {
			for _, values := range answers(d.Fields) {
				check.Equal(t, "with "+d.ID, wrong(t, f, with(t, f, "", d.ID, values)), []string(nil))
			}
		}
	}
	// It wants to know whether there should really be no swap, unless it is told that beforehand.
	for _, swap := range []string{"none", "1024"} {
		check.Contains(t, with(t, f, "", "recipe", map[string]string{"swap": swap}), "\nd-i partman-basicfilesystems/no_swap boolean false\n")
		check.Contains(t, check.Must[string](t)(f.Start(map[string]string{"swap": swap})), "\nd-i partman-basicfilesystems/no_swap boolean false\n")
	}
}

func TestATimeZoneByAnOldName(t *testing.T) {
	const eastern = ": US/Eastern is an old name of a time zone. Debian 13, Ubuntu 24.04 and newer ones no longer know it. It is called America/New_York now."
	t.Parallel()
	all, _ := load(t)
	for _, each := range []struct {
		format models.Format
		text   string
		want   []string
	}{
		{"preseed", "d-i time/zone string US/Eastern\n", []string{"1" + eastern}},
		{"preseed", "\nd-i time/zone string {{ timezone | default(\"US/Eastern\", true) }}\n", []string{"2" + eastern}},
		{"preseed", "d-i time/zone string America/New_York\n", nil},
		{"preseed", "# US/Eastern\nd-i time/zone string {{ timezone }}\nd-i netcfg/get_hostname string Japan\n", nil},
		{"cloud-init", "autoinstall:\n  timezone: US/Eastern\n", []string{"2" + eastern}},
		{"cloud-init", "autoinstall:\n  timezone: geoip\n", nil},
		{"kickstart", "timezone US/Eastern --utc\n", nil},
	} {
		f := check.Must[*directives.Format](t)(all.Format(each.format))
		check.Equal(t, each.text, wrong(t, f, each.text), each.want)
	}
}

func TestTheNearestName(t *testing.T) {
	t.Parallel()
	names := []string{"disk-tuning", "find-disk", "wipe-disk", "ssh-authorized-keys"}
	for name, want := range map[string]string{
		"find-disks": "find-disk", "Find-disk": "find-disk", "ssh-autorised-keys": "ssh-authorized-keys",
		"time": "", "": "", strings.Repeat("find-disk", 1000): "",
	} {
		check.Equal(t, "the nearest to "+name, directives.Nearest(name, names), want)
	}
}

func TestATextThatIsNotOfItsFormat(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, c := range []struct {
		id   models.Format
		text string
		line int
		more string
	}{
		{"unattend", "<!-- <a/> -->\n", 0, "There is no element in it."},
		{"ignition", "{# {} #}", 0, "Unexpected end of JSON input."},
		{"unattend", "<?xml version=\"1.1\"?>\n<a/>", 1, "Unsupported version \"1.1\"; only version 1.0 is supported."},
		{"unattend", "<a>\n<b>\n</a>", 3, "Element <b> closed by </a>."},
		{"unattend", "<a>\n<b>\n<c/>", 2, "<b> has no end."},
		{"unattend", "<a/>\n\n<b/>", 3, "<b> is outside the element that holds everything."},
		{"unattend", "<a/>\ntext", 2, "There is text outside the element that holds everything."},
		{"unattend", "<a>\n{% if b %}\n<b>R&D</b>\n{% endif %}\n</a>", 3, "Invalid character entity &D (no semicolon)."},
		{"unattend", "<a>\n{% if b %}<b>{% else %}<c>{% endif %}\n</c></a>", 3, "Element <b> closed by </c>."},
		{"cloud-init", "autoinstall:\n  version: 1\n   locale: C\n", 3, "Mapping values are not allowed in this context."},
		{"cloud-init", "autoinstall:\n  version: 1\n  packages:\n    - a\n   - b\n  locale: C\n", 5, "Did not find expected key."},
		{"cloud-init", "autoinstall:\n  version: 1\n  packages\n  locale: C\n", 3, "Could not find expected ':'."},
		{"cloud-init", "autoinstall:\n  a: 'b' c\n  locale: C\n", 2, "Did not find expected key."},
		{"cloud-init", "autoinstall:\n  a: *b\n  locale: C\n", 2, "Unknown anchor 'b' referenced."},
		{"cloud-init", "autoinstall:\n\ta: b\n  locale: C\n", 2, "Found character that cannot start any token."},
		{"cloud-init", "autoinstall:\n  a: \"b\n" + strings.Repeat("  c: d\n", 20), 2, "Found unexpected end of stream."},
		{"cloud-init", "autoinstall:\n  a: b{% if c %} d{% endif %}\n  e: f\n", 2, "Mapping values are not allowed in this context."},
		{"cloud-init", "{% if a %}\n# {{\n  }}\n{% endif %}\nautoinstall:\n  a: b\n c: d\n", 7, "Did not find expected key."},
		{"ignition", "[]", 1, "It has to be an object, which begins with a {."},
		{"ignition", "{\n  \"a\": 1,\n}", 3, "Invalid character '}' looking for beginning of object key string."},
		{"ignition", "{\n  \"a\": {{ b }}\n  \"c\": 1\n}", 3, "Invalid character '\"' after object key:value pair."},
		{"ignition", "{}\n{}", 2, "Invalid character '{' after top-level value."},
		{"ignition", "{\n  \"a\": 1\n", 2, "Unexpected end of JSON input."},
	} {
		f := check.Must[*directives.Format](t)(all.Format(c.id))
		syntax := map[models.Format]string{"unattend": "XML", "cloud-init": "YAML", "ignition": "JSON"}[c.id]
		check.Equal(t, c.text, read(t, f, c.text).Problems, []directives.Problem{
			{Title: "This is not valid " + syntax, More: c.more, Line: c.line, Stops: true},
		})
	}
}

// What a template comes out as is what has to be of its format, and not the template.
func TestATemplateMayLookLikeAnything(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for id, texts := range map[models.Format][]string{
		"unattend": {
			"{{ header }}\n{# <a> #}\n<a {% if b %}c=\"d\"{% endif %}>{% if b %}<b>{% else %}<b e=\"f\">{% endif %}</b></a>\n",
			"<?xml version=\"1.0\" encoding=\"windows-1252\"?>\n{% macro b() %}<b>{% endmacro %}\n<a>{{ b() }}</a>",
			"{% raw %}<a>{{ not a tag</a>{% endraw %}",
		},
		"cloud-init": {
			"autoinstall:\n  {{ more }}\n  proxy: {{ b }}{% if c %} d{% endif %}\n\n{% if e %}  locale: g{% endif %}\n\n",
			"{% if a -%}\n  autoinstall:\n{% endif %}\n  proxy: b\n\n\n{%- if c %} # d{% endif %}\n\n  locale: e\n",
			"autoinstall:\n  {{ name }}: 1\n  {{ other }}: 2\n",
			"autoinstall:\n  packages:\n    - {% filter oneline %}\nb\nc: d\n{% endfilter %}\n\n  proxy: f\n",
		},
		"ignition": {
			`{"a": [{% for b in c %}{"b": {{ b | tojson }}}{% if not loop.last %},{% endif %}{% endfor %}]}`,
			`{"a": [{% for b in c %}"{{ b }}"{{ "," if not loop.last }}{% endfor %}]}`,
			"{\"a\": 1{% if b %},{% endif %}\n{% if b %}\"b\": \"c {{ b }}\"{% endif %}}",
			`{"a": 1 {% include "more" %}}`,
			`{ {{ a | tojson }}: {{ b }}{{ c }} }`,
		},
	} {
		f := check.Must[*directives.Format](t)(all.Format(id))
		for _, text := range texts {
			check.Equal(t, text, wrong(t, f, text), []string(nil))
		}
	}
}

// Looking for the end of what is in quotes from each quote again would take hours.
func TestATextWhoseQuotesNeverEndIsReadOnce(t *testing.T) {
	f := format(t, "ignition")
	for _, text := range []string{`"\`, `\"`, `{"a": "\`} {
		text = strings.Repeat(text, models.BodySize/len(text))
		check.Equal(t, "how much is wrong", len(read(t, f, text).Problems), 1)
	}
}

func TestATextThatIsTooLongIsNotRead(t *testing.T) {
	f := format(t, "preseed")
	long := strings.Repeat("d-i a/b string c\n", models.BodySize/16)
	_, err := f.Read(long)
	check.Code(t, err, apierr.CodeTooLarge)
	_, err = f.Place(long, "locale", nil)
	check.Code(t, err, apierr.CodeTooLarge)
}
