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
	"strings"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
)

// cut is the parts of a text, a line for each: from where to where, what it is called, what it is
// about, and what is offered in it.
func cut(t *testing.T, f *directives.Format, text string) []string {
	t.Helper()
	var all []string
	next := 1
	for _, p := range read(t, f, text).Parts {
		check.Equal(t, "where a part begins, which is where the one before ends", p.From, next)
		next = p.To + 1
		all = append(all, strings.TrimSpace(fmt.Sprintf("%d-%d %s [%s] %s", p.From, p.To, p.Title, p.Section, strings.Join(p.Offers, " "))))
	}
	if last := len(strings.Split(strings.TrimSuffix(text, "\n"), "\n")); len(all) > 0 {
		check.Equal(t, "where the last part ends", next, last+1)
	}
	return all
}

func TestAFileIsCutWhereItHasHeadings(t *testing.T) {
	f := format(t, "preseed")
	check.Equal(t, "the starter", cut(t, f, starter(t, "preseed")), []string{
		"1-31 About this file []",
		"32-36 Localisation [localisation] localisation",
		"37-46 Network [network] network",
		"47-69 Mirror [mirror] mirror",
		"70-86 Accounts [accounts] accounts",
		"87-95 Clock [clock] clock",
		"96-168 Partitioning [partitioning] partitioning",
		"169-178 Base system [packages] packages",
		"179-189 Boot loader [bootloader] bootloader",
		"190-205 After the install [post] post",
	})
	for _, heading := range []string{
		"### Networking\n", "## Networking ##\n", "# --- Networking ---\n", "# ==== Networking: ====\n", "#### Networking ####\n",
		"####################\n# Networking\n####################\n", "# ------------------\n# Networking #\n# ------------------\n",
	} {
		lines := strings.Count(heading, "\n")
		got := read(t, f, "d-i debian-installer/locale string C\n"+heading+"# All of it by DHCP.\n").Parts
		check.Equal(t, "the parts under "+heading, len(got), 2)
		check.Equal(t, "the part under "+heading, got[1], directives.Part{From: 2, To: lines + 2, Title: "Networking", Heading: lines, Section: "network", Offers: []string{"network"}})
	}
	for _, note := range []string{"## Networking\n## by hand\n", "# Networking\n", "## A long sentence that somebody wrote to say why there is nothing here at all\n", "####################\n"} {
		check.Equal(t, "no heading in "+note, len(read(t, f, "d-i debian-installer/locale string C\n"+note).Parts), 1)
	}

	// Of a heading that is about the whole file there is not much to learn.
	check.Equal(t, "one heading for all of it", cut(t, f, "### Ours ###\nd-i debian-installer/locale string C\nd-i time/zone string UTC\nd-i partman/confirm boolean true\nd-i pkgsel/include string vim\n"), []string{
		"1-2 Ours [localisation] localisation", "3-3 Clock [clock] clock", "4-4 Disk [partitioning] partitioning", "5-5 Packages [packages] packages",
	})
}

func TestAFileWithoutHeadingsIsCutByWhatItSays(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	kickstart := check.Must[*directives.Format](t)(all.Format("kickstart"))
	check.Equal(t, "a kickstart", cut(t, kickstart, `text
# What we speak
lang C
keyboard us

{% if a %}
# Not here
selinux --permissive
{% endif %}
autopart
frobnicate

%packages
@core
%end
`), []string{
		"1-1 How it installs [mode] mode",
		"2-5 Language and keyboard [localisation] localisation",
		"6-9 Security and services [security] security",
		"10-12 Disk [partitioning] partitioning",
		"13-15 Packages [packages] packages",
	})
	check.Equal(t, "nothing", cut(t, kickstart, " \n\n"), []string(nil))
	check.Equal(t, "nothing that is known", cut(t, kickstart, "frobnicate\n"), []string{"1-1 Written by hand []"})
	check.Equal(t, "what is said about it", cut(t, kickstart, "# One\n# Two\n# Three\n# Four\n# Five\ntext\n"), []string{"1-5 About this file []", "6-6 How it installs [mode] mode"})
	check.Equal(t, "what is said about a line", cut(t, kickstart, "# One\n# Two\ntext\n"), []string{"1-3 How it installs [mode] mode"})
	check.Equal(t, "what is said about it, and an empty line", cut(t, kickstart, "# One\n# Two\n\ntext\n"), []string{"1-3 About this file []", "4-4 How it installs [mode] mode"})

	ubuntu := check.Must[*directives.Format](t)(all.Format("cloud-init"))
	check.Equal(t, "an autoinstall", cut(t, ubuntu, `#cloud-config
# Ours
autoinstall:
  version: 1
  # Where we are
  timezone: UTC
  frobnicate:
    a: b
{% if a %}
  packages:
    - curl
{% endif %}
  late-commands:
    - echo a
`), []string{
		"1-2 About this file []",
		"3-4 The installer [installer] installer",
		"5-8 Language, keyboard and time [localisation] localisation",
		"9-12 Packages and updates [packages] packages",
		"13-14 After the install [commands] commands",
	})

	windows := check.Must[*directives.Format](t)(all.Format("unattend"))
	component := func(name, what string) string {
		return "    <component name=\"Microsoft-Windows-" + name + "\">\n      " + what + "\n    </component>\n"
	}
	check.Equal(t, "an answer file", cut(t, windows, "<?xml version=\"1.0\"?>\n<!-- Ours -->\n<unattend>\n  <settings pass=\"specialize\">\n"+
		component("Shell-Setup", "<ComputerName>*</ComputerName>")+"    <!-- For us -->\n"+component("TerminalServices-LocalSessionManager", "<fDenyTSConnections>false</fDenyTSConnections>")+
		"  </settings>\n  <settings pass=\"oobeSystem\">\n"+component("International-Core", "<UILanguage>en-US</UILanguage>")+"  </settings>\n</unattend>\n"), []string{
		"1-7 Name and owner [identity] identity",
		"8-12 Remote access [remote] remote",
		"13-18 Language and region [language] language",
	})

	ignition := check.Must[*directives.Format](t)(all.Format("ignition"))
	check.Equal(t, "on one line", cut(t, ignition, `{"ignition": {"version": "3.3.0"}, "kernelArguments": {"shouldExist": ["a"]}}`), []string{"1-1 The configuration [ignition] ignition system"})
}

// More of something belongs under the heading that says so, and is put there.
func TestWhatIsNewGoesUnderItsHeading(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	preseed := check.Must[*directives.Format](t)(all.Format("preseed"))
	const text = "### Language\nd-i debian-installer/locale string C\n\n### Network\n# By DHCP\n\n### Base system\nd-i hw-detect/load_firmware boolean true\n"
	check.Equal(t, "where more of each is offered", cut(t, preseed, text), []string{
		"1-3 Language [localisation] localisation", "4-6 Network [network] network", "7-8 Base system [network]",
	})
	becomes(t, preseed, text, "hostname", changed(t, text, "# By DHCP\n", "# By DHCP\n\nd-i netcfg/get_hostname string {{ hostname }}\n"))
	becomes(t, preseed, "### Network\n\n### Mirror\n", "hostname", "### Network\nd-i netcfg/get_hostname string {{ hostname }}\n\n### Mirror\n")
	becomes(t, preseed, "### Network\nd-i a/b string c\n{% if d %}\nd-i e/f string g\n{% endif %}\n", "hostname",
		"### Network\nd-i a/b string c\n{% if d %}\nd-i e/f string g\n{% endif %}\nd-i netcfg/get_hostname string {{ hostname }}\n")

	// But a command of a kickstart never comes after a section, nor a section before a command.
	kickstart := check.Must[*directives.Format](t)(all.Format("kickstart"))
	becomes(t, kickstart, "text\n%post\ntrue\n%end\n### Security\n", "selinux", "text\n\nselinux --enforcing\n\n%post\ntrue\n%end\n### Security\n")
	becomes(t, kickstart, "### Packages\n### Disk\nautopart\n", "packages", "### Packages\n### Disk\nautopart\n\n%packages --ignoremissing\n@core\nvim\n"+
		"{% if filesystem == \"xfs\" %}\nxfsprogs\n{% endif %}\n{% if packages %}\n{{ packages | replace(\" \", \"\\n\") }}\n{% endif %}\n%end\n", "packages=vim")
}

func TestWhatIsOnlyThereForPeople(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	notes := func(id models.Format, text string) []directives.Lines {
		return read(t, check.Must[*directives.Format](t)(all.Format(id)), text).Notes
	}
	check.Equal(t, "in a kickstart", notes("kickstart", "# One\n#\n# Two\n\n### Network\n# Three\ntext\n{# Four\n\nfive #}\n%post\n# A part of the script\n%end\n"), []directives.Lines{{From: 1, To: 3}, {From: 6, To: 6}, {From: 8, To: 10}})
	check.Equal(t, "in YAML", notes("cloud-init", "autoinstall:\n  # One\n  version: 1 # two\n  late-commands:\n    - |\n      # A part of the script\n      true\n"), []directives.Lines{{From: 2, To: 2}})
	check.Equal(t, "in XML", notes("unattend", "<unattend>\n  <!-- One\n\n    two -->\n  <settings pass=\"specialize\"/> <!-- three -->\n</unattend>\n"), []directives.Lines{{From: 2, To: 4}})
	check.Equal(t, "in JSON, which has none", notes("ignition", "{\n  {# but these #}\n  \"ignition\": {}\n}\n"), []directives.Lines{{From: 2, To: 2}})
}

func TestWhatNobodyKnowsIsByHand(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	byHand := func(id models.Format, text string) []directives.Lines {
		return read(t, check.Must[*directives.Format](t)(all.Format(id)), text).ByHand
	}
	check.Equal(t, "in a preseed", byHand("preseed", "d-i a/b string c\nd-i d/e string f \\\n  g\n\n# Why\nd-i h/i string j\nd-i debian-installer/locale string C\n{% include \"k\" %}\n{% if l %}\nd-i m/n string o\n{% endif %}\n"),
		[]directives.Lines{{From: 1, To: 3}, {From: 6, To: 6}, {From: 8, To: 8}, {From: 10, To: 10}})
	check.Equal(t, "in a kickstart", byHand("kickstart", "text\n%addon a\nb\n%end\nlang C\n{% set a = \"b\" %}\n%post\n{% include \"c\" %}\n%end\n"), []directives.Lines{{From: 2, To: 4}})
	check.Equal(t, "in YAML", byHand("cloud-init", "autoinstall:\n  version: 1\n  snaps:\n    - name: a\n  late-commands: []\n  apt:\n    a: b\nwrite_files:\n  - path: c\n"), []directives.Lines{{From: 3, To: 4}, {From: 8, To: 9}})
	check.Equal(t, "in XML", byHand("unattend", "<unattend>\n<settings pass=\"specialize\">\n<component name=\"Microsoft-Windows-Shell-Setup\">\n<ComputerName>*</ComputerName>\n<Display>\n<ColorDepth>32</ColorDepth>\n</Display>\n</component>\n"+
		"<component name=\"Ours\">\n<A/>\n</component>\n</settings>\n<settings pass=\"generalize\"/>\n</unattend>\n"), []directives.Lines{{From: 5, To: 7}, {From: 9, To: 11}, {From: 13, To: 13}})
	check.Equal(t, "on a line with what is known", byHand("ignition", "{\"ignition\": {\"version\": \"3.3.0\"}, \"a\": 1,\n\"b\": 2}"), []directives.Lines{{From: 2, To: 2}})
}

func TestWhatASettingIsWithin(t *testing.T) {
	f := format(t, "kickstart")
	within := func(text string) directives.Within {
		t.Helper()
		settings := read(t, f, text).Settings
		if in := settings[len(settings)-1].Within; in != nil {
			return *in
		}
		return directives.Within{}
	}
	check.Equal(t, "nothing", within("{% if a %}\ntext\n{% endif %}\nlang C\n"), directives.Within{})
	check.Equal(t, "a condition", within("{% if a and b %}\nlang C\n{% endif %}\n"), directives.Within{Word: "if", Says: "a and b", Line: 1})
	check.Equal(t, "the other branch", within("{%- if a -%}\ntext\n{% else %}\nlang C\n{% endif %}\n"), directives.Within{Word: "else", Says: "a", Line: 3})
	check.Equal(t, "another condition", within("{% if a %}\n{% if b %}\n{% else %}\n{% endif %}\n{% elif c %}\nlang C\n{% endif %}\n"), directives.Within{Word: "elif", Says: "c", Line: 5})
	check.Equal(t, "after two of them", within("{% if a %}\n{% elif b %}\n{% else %}\nlang C\n{% endif %}\n"), directives.Within{Word: "else", Line: 3})
	check.Equal(t, "a loop", within("{% if a %}\n{% for b in c %}\nlang {{ b }}\n{% endfor %}\n{% endif %}\n"), directives.Within{Word: "for", Says: "b in c", Line: 2})
	check.Equal(t, "not what belongs to it", within("{% if repo_url %}\nurl --url=\"{{ repo_url }}\"\n{% endif %}\n"), directives.Within{})
}

// What is known to put a mistake right does so, and leaves all else as it is.
func TestAMistakeIsPutRight(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	for _, c := range []struct {
		format     models.Format
		text, want string
	}{
		{"preseed", "d-i time/zone string {{ timezone | default(\"US/Eastern\") }}\n", "d-i time/zone string {{ timezone | default(\"America/New_York\") }}\n"},
		{"preseed", "d-i a/b string c\nd-i passwd/root-password-crypted password !\nd-i d/e string f\n", "d-i a/b string c\nd-i passwd/root-login boolean true\n" +
			"d-i passwd/root-password-crypted password *\nd-i d/e string f\n"},
		{"preseed", "d-i a/b string c{% if d %} e{% endif %}\nd-i f/g string h\n", "d-i a/b string c{% if d %} e{% endif %}\n\nd-i f/g string h\n"},
		{"kickstart", "text\nauthconfig --enableshadow\nlang C\n", "text\nlang C\n"},
		{"kickstart", "%pre\ntrue\n\n%packages\n@core\n%end\n", "%pre\ntrue\n%end\n\n%packages\n@core\n%end\n"},
		{"kickstart", "%post\ntrue", "%post\ntrue\n%end"},
		{"kickstart", "text\n%end\nlang C\n", "text\nlang C\n"},
		{"cloud-init", "autoinstall:\n  packges:\n    - a\n", "autoinstall:\n  packages:\n    - a\n"},
		{"unattend", "<unattend><settings pass=\"specialise\"/></unattend>", "<unattend><settings pass=\"specialize\"/></unattend>"},
	} {
		f := check.Must[*directives.Format](t)(all.Format(c.format))
		text := c.text
		for _, p := range read(t, f, c.text).Problems {
			if p.Line > 0 && p.Fix != nil {
				text = p.Fix.Apply(text)
				break
			}
		}
		check.Equal(t, c.text, text, c.want)
		check.Equal(t, "what is wrong with "+text, wrong(t, f, text), []string(nil))
	}
}
