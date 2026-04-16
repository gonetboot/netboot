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

package render_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nikolalohinski/gonja/v2/builtins"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/render"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport/check"
)

// among is a renderer that knows these snippets, by their names.
func among(snippets map[string]string) *render.Renderer {
	return render.New(func(_ context.Context, name string) (string, error) {
		if body, found := snippets[name]; found {
			return body, nil
		}
		return "", apierr.NotFound("There is no snippet called “%s”.", name)
	})
}

// machine is what a template is told of a machine with two interfaces, as far as these tests
// need it.
func machine() map[string]any {
	first := map[string]any{
		"name": "ens192", "ip_address": "192.0.2.11", "netmask": "255.255.255.0", "if_gateway": "192.0.2.1",
		"network_cidr": "192.0.2.0/24", "primary": true, "mtu": 0,
	}
	second := map[string]any{
		"name": "ens224", "ip_address": "198.51.100.11", "netmask": "255.255.255.0", "if_gateway": "198.51.100.1",
		"network_cidr": "198.51.100.0/24", "primary": false, "mtu": 9000,
	}
	return map[string]any{
		"name": "web01", "hostname": "web01.lab.example", "disk": "/dev/nvme0n1", "uefi": true, "keys": "one\ntwo\n",
		"post_kernel_options": "auto=true console=ttyS0,115200", "name_servers": []string{"192.0.2.53", "192.0.2.54"},
		"interfaces": map[string]any{"ens224": second, "ens192": first}, "interface_names": []string{"ens192", "ens224"},
		"primary": first, "primary_interface": "ens192", "group": nil, "variables": map[string]string{"disk": "/dev/nvme0n1"},
		"boot_entry": map[string]any{"name": "Debian 13", "template": nil},
	}
}

// preseed is an answer file as they are written: what the installer asks, and then a file of
// the machine's own.
const preseed = `{# Debian, with a network that is told and not asked for #}
d-i debian-installer/add-kernel-opts string {{ post_kernel_options }}
d-i netcfg/choose_interface select {{ primary_interface }}
d-i netcfg/get_ipaddress string {{ primary.ip_address }}
d-i netcfg/get_nameservers string {{ name_servers | join(' ') }}
d-i netcfg/get_hostname string {{ hostname }}
{% if disk %}
d-i partman-auto/disk string {{ disk }}
{% endif %}
{% for name in interface_names %}
{% set at = interfaces[name] %}

iface {{ name }} inet static
    address {{ at.ip_address }}
    netmask {{ at.netmask }}
    {% if at.primary %}
    gateway {{ at.if_gateway }}
    {% else %}
    post-up ip route add {{ at.network_cidr }} dev {{ name }} src {{ at.ip_address }} table {{ name }}
    {% endif %}
    {% if at.mtu %}
    mtu {{ at.mtu }}
    {% endif %}
{% endfor %}
`

const filledIn = `d-i debian-installer/add-kernel-opts string auto=true console=ttyS0,115200
d-i netcfg/choose_interface select ens192
d-i netcfg/get_ipaddress string 192.0.2.11
d-i netcfg/get_nameservers string 192.0.2.53 192.0.2.54
d-i netcfg/get_hostname string web01.lab.example
d-i partman-auto/disk string /dev/nvme0n1

iface ens192 inet static
    address 192.0.2.11
    netmask 255.255.255.0
    gateway 192.0.2.1

iface ens224 inet static
    address 198.51.100.11
    netmask 255.255.255.0
    post-up ip route add 198.51.100.0/24 dev ens224 src 198.51.100.11 table ens224
    mtu 9000
`

func TestAnAnswerFileIsFilledIn(t *testing.T) {
	out := check.Must[string](t)(among(nil).Render(t.Context(), preseed, machine()))
	check.Equal(t, "the file", out, filledIn)
}

func TestWhatATemplateCanSay(t *testing.T) {
	r := among(map[string]string{"motd": "This is {{ hostname }}.", "each": "<{{ x }}>", "in": "[{% include 'motd' %}]"})
	for body, want := range map[string]string{
		"{{ hostname }} { and } {x} ${HOME}":                                                                            "web01.lab.example { and } {x} ${HOME}",
		"{{ nothing }}|{{ group.name }}|":                                                                               "||",
		"{{ 'x' if uefi else 'y' }}{{ 'z' if no }}":                                                                     "x",
		"{{ '}}' }}{{ \"%}\" }}{{ {'a': {'b': 1}}['a']['b'] }}":                                                         "}}%}1",
		"{% raw %}{{ x }}{% endraw %}":                                                                                  "{{ x }}",
		"{# {% if %} #}a{#- b -#} c":                                                                                    "ac",
		`{{ 'it\'s' }} {{ "a\"}}" }}`:                                                                                   `it's a"}}`,
		"{% if name == 'web01' and not no %}a{% elif x %}b{% else %}c{% endif %}":                                       "a",
		"{% if group %}a{% else %}b{% endif %}":                                                                         "b",
		"{% for x in [1, 2] %}{{ loop.index }}{% if not loop.last %},{% endif %}{% endfor %}":                           "1,2",
		"{% for x in nothing %}{{ x }}{% else %}none{% endfor %}":                                                       "none",
		"{% for a in [1, 2, 3] if a != 2 %}{{ a }}{% endfor %}":                                                         "13",
		"{% for a in [1, 2, 3] %}{% if a == 2 %}{% continue %}{% endif %}{{ a }}{% endfor %}":                           "13",
		"{% for a in [1, 2, 3] %}{% if a == 2 %}{% break %}{% endif %}{{ a }}{% endfor %}":                              "1",
		"{% for name, at in interfaces | dictsort %}{{ name }}={{ at.ip_address }} {% endfor %}":                        "ens192=192.0.2.11 ens224=198.51.100.11 ",
		"{% for key in keys.strip().splitlines() %}({{ key }}){% endfor %}":                                             "(one)(two)",
		"{{ hostname.split('.')[0] }} {{ hostname | replace('.', '-') }}":                                               "web01 web01-lab-example",
		"{{ nothing | default('a') }}{{ group | default('b', true) }}{{ name | upper }}":                                "abWEB01",
		"{{ 'Web Servers' | slug }}.conf {{ '!!' | slug }}|":                                                            "web-servers.conf |",
		"{{ name_servers | tojson }} {{ name_servers | length }}":                                                       `["192.0.2.53","192.0.2.54"] 2`,
		"{% filter upper %}a{{ name }}{% endfilter %}":                                                                  "AWEB01",
		"{% filter oneline %}\nif [ -f /x ]; then\n  foo\nfi\n{% endfilter %}":                                          "if [ -f /x ]; then foo ; fi",
		"{% set x = 1 %}{% set y %}{{ x }}{{ x }}{% endset %}{{ y }}":                                                   "11",
		"{% with x = 1 %}{{ x }}{% endwith %}{{ x }}":                                                                   "1",
		"{% set ns = namespace(n=0) %}{% for x in [1, 2] %}{% set ns.n = ns.n + x %}{% endfor %}{{ ns.n }}":             "3",
		"{% set ns = namespace(n=[], no=none) %}{% for x in [1, 2] %}{% set ns.n = ns.n + [x] %}{% endfor %}{{ ns.n }}": "[1, 2]",
		"{% set boot_entry.arch = 'arm' %}{{ boot_entry.arch }}{% set x = group %}{{ x.name }}":                         "arm",
		"{% set l = [] %}{% do l.append(1) %}{{ l }}":                                                                   "[1]",
		"{{ range(3) | join }} {{ range(1, 3) | join }} {{ range(5, 1, -2) | join }}{{ range(3, 1) | join }}":           "012 12 53",
		"{{ dict(a=1).a }}{% set c = cycler('x', 'y') %}{{ c.next() }}{{ c.next() }}":                                   "1xy",
		"{% include 'motd' %} {% include \"in\" %}":                                                                     "This is web01.lab.example. [This is web01.lab.example.]",
		"{% include 'gone' ignore missing %}|{% include 'motd' without context %}":                                      "|This is web01.lab.example.",
		"{% for x in [1, 2] %}{% include 'each' %}{% endfor %}":                                                         "<1><2>",
		"a\r\n{% if uefi %}\r\nb\r\n{% endif %}\r\nc":                                                                   "a\nb\nc",
		"{% autoescape true %}{{ '<a>' }}{% endautoescape %}{{ '<b>' }}{{ '<c>' | e }}":                                 "&lt;a&gt;<b>&lt;c&gt;",
	} {
		out, err := r.Render(t.Context(), body, machine())
		if err != nil || out != want {
			t.Errorf("%s\n came out as: %q, %v\nbut should as: %q", body, out, err, want)
		}
		if err := r.Check(body); err != nil {
			t.Errorf("%s\nis said to have a mistake: %v", body, err)
		}
	}
}

// broken is what people write by mistake, always in the second line, with what they are told.
var broken = map[string]string{
	"{{ hostname }":                "This {{ never ends. It needs a }}.",
	"{{ hostname":                  "This {{ never ends. It needs a }}.",
	"{{ hostname\nb {{ x }}":       "This {{ never ends. It needs a }}.",
	"{{ (hostname\nb) ] {{ x }}":   "This {{ never ends. It needs a }}.",
	"{{ hostname %}":               "This {{ never ends. It needs a }}.",
	"{% if hostname }}{% endif %}": "This {% never ends. It needs a %}.",
	"{# never":                     "This {# never ends. It needs a #}.",
	"{{ 'x }}\nb":                  "There is a “'” missing here.",
	"{{ (1 }}":                     "There is a “)” missing here.",
	"{{ (1] }}":                    "There is a “)” missing here.",
	"{{ names[ }}":                 "There is a “]” missing here.",
	"{% if (x %}{% endif %}":       "There is a “)” missing here.",
	"{{ 1) }}":                     "There is a “)” too many here.",
	"{{ }}":                        "There is nothing in this {{ }}.",
	"{%- -%}":                      "There is nothing in this {% %}.",
	"{{ !hostname }}":              "“{{ !hostname }}” can’t be read from “!” on.",
	"{{ hostname hostname | default('a value that is long enough for nobody to want to read all of it') }}": "“{{ hostname hostname | default('a value that is long enough for nobody to want t…” can’t be read from “hostname” on.",
	"{{ hostname | }}": "“{{ hostname | }}” ends too early.",
	"{{ | hostname }}": "“{{ | hostname }}” can’t be read from “|” on.",
	"{# x #}{% if x %}{% else %}{% endif %}{{ hostname name }}": "“{{ hostname name }}” can’t be read from “name” on.",
	"{{ hostname name }}":     "“{{ hostname name }}” can’t be read from “name” on.",
	"{% endif %}":             "{% endif %} ends nothing that has begun.",
	"{% if x %}{% endif x %}": "{% endif %} says nothing more.",

	"{% if x %}\nb":                               "This {% if %} never ends. It needs an {% endif %}.",
	"{% raw %}\nb":                                "This {% raw %} never ends. It needs an {% endraw %}.",
	"{% set x %}\nb":                              "This {% set %} never ends. It needs an {% endset %}.",
	"{% if %}{% endif %}":                         "{% if %} needs to say more.",
	"{% else %}":                                  "{% else %} belongs to no {% if %}.",
	"{% elif x %}":                                "{% elif %} belongs to no {% if %}.",
	"{% if x %}{% else if y %}{% endif %}":        "{% else %} says nothing more. With a condition it is {% elif %}.",
	"{% if x %}{% elsif y %}{% endif %}":          "{% elsif %} can’t be used here: it is called {% elif %}.",
	"{% if x %}{% else %}{% else %}{% endif %}":   "{% else %} comes after the {% else %} of the {% if %} in line 2.",
	"{% if x %}{% else %}{% elif x %}{% endif %}": "{% elif %} comes after the {% else %} of the {% if %} in line 2.",
	"{% if x = 1 %}{% endif %}":                   "“{% if x = 1 %}” can’t be read. Two things are compared with ==.",
	"{% if x == %}{% endif %}":                    "“{% if x == %}” can’t be read. Something is missing at its end.",
	"{% for x of names %}{% endfor %}":            "A loop is written like this: {% for name in names %}.",
	"{% for x in y recursive %}{% endfor %}":      "A loop can’t go through itself here.",
	"{% break %}":                                 "{% break %} belongs to no {% for %}.",
	"{% if x %}{% continue %}{% endif %}":         "{% continue %} belongs to no {% for %}.",
	"{% set x = %}":                               "“{% set x = %}” can’t be read. Something is missing at its end.",
	"{% set a, b = 1, 2 %}":                       "A value is given a name like this: {% set name = value %}.",
	"{% set 1 = 2 %}":                             "A value is given a name like this: {% set name = value %}.",
	"{% for 1 in x %}{% endfor %}":                "A loop is written like this: {% for name in names %}.",
	"{% for x in | %}{% endfor %}":                "“{% for x in | %}” can’t be read from “|” on.",
	"{% if x %}{% elif | %}{% endif %}":           "“{% elif | %}” can’t be read from “|” on.",
	"{% end %}":                                   "{% end %} is nothing that a template can say.",
	"{% endmacro %}":                              "{% endmacro %} is nothing that a template can say.",
	"{% include name %}":                          "{% include %} needs the name of a snippet in quotes.",
	"{% iff x %}{% endif %}":                      "{% iff %} is nothing that a template can say.",
	"{% macro x() %}{% endmacro %}":               "{% macro %} can’t be used here: a snippet does the same.",
	"{% extends 'x' %}":                           "{% extends %} can’t be used here: include a snippet.",
	"{% import 'x' as y %}":                       "{% import %} can’t be used here: include a snippet.",
	"{% with x %}{% endwith %}":                   "“{% with x %}” can’t be read. ",
	"{% filter %}{% endfilter %}":                 "{% filter %} needs to say more.",
	"{% do %}":                                    "{% do %} needs to say more.",
}

// A variable by such a name would be set, and never seen or break the file. That it is refused
// when it is saved is for the variables, which know nothing of templates.
func TestNoVariableHasANameThatIsSomethingElseInATemplate(t *testing.T) {
	t.Parallel()
	taken := []string{}
	for word := range strings.FieldsSeq(`and as autoescape block break call caller context continue cycler debug defined dict do elif else
		endfor endif extends False false filter for from gettext gonja if ignore import in include is joiner kwargs lipsum loop macro
		missing namespace ngettext None none not or pluralize print range raw recursive scoped self set super trans True true
		undefined varargs with without`) {
		body := "{{ " + word + " }}{% for n in [1] %} {{ " + word + " }}{% endfor %}"
		text, err := among(nil).Render(t.Context(), body, map[string]any{word: "kept"})
		if err != nil || text != "kept kept" {
			taken = append(taken, word)
			wrong := apierr.Fields{}
			variables.Clean(wrong, "variables", map[string]string{word: "kept"})
			check.Contains(t, wrong["variables"], word+" means something else in an answer file.")
		}
	}
	check.Contains(t, strings.Join(taken, " "), "loop")
}

func TestAMistakeIsToldWithItsLine(t *testing.T) {
	r := among(nil)
	for body, want := range broken {
		body = "a\n" + body
		for what, err := range map[string]error{
			"Check":  r.Check(body),
			"Render": func() error { _, err := r.Render(t.Context(), body, machine()); return err }(),
		} {
			if err == nil || !strings.HasPrefix(err.Error(), "Line 2: "+want) {
				t.Errorf("%s of %q\n   says: %v\nshould: Line 2: %s", what, body, err, want)
			}
		}
	}

	check.Equal(t, "an end in the wrong place", r.Check("{% if x %}\n{% for y in z %}\n{% endif %}{% endfor %}").Error(),
		"Line 3: {% endif %} comes too early. The {% for %} in line 2 has to be ended first.")
}

// A tag that goes over more than one line, or that has something else before it, is still told
// by where it begins.
func TestTheLineOfAMistakeIsWhereItsTagBegins(t *testing.T) {
	r := among(nil)
	for body, line := range map[string]int{
		"{% if\n uefi %}\n{{ a b }}{% endif %}":                               3,
		"{#\n\n#}\n{{ a b }}":                                                 4,
		"{% raw %}\n{%\n{% endraw %}\n{{ a b }}":                              4,
		"{% if nope.x %}\n\na{% endif %}":                                     1,
		"{% for x in nope.y %}\n\na{% endfor %}":                              1,
		"{% with x = nope.y %}\n\na{% endwith %}":                             1,
		"{% filter nope %}\n\na{% endfilter %}":                               1,
		"{% set x = nope.y %}\n\na":                                           1,
		"{% set x %}\n\n{{ nope() }}{% endset %}":                             3,
		"{% do nope.x.y %}\n\na":                                              1,
		"{% for x in nope.y %}\n{% for z in x %}{% endfor %}{% endfor %}":     1,
		"{% for x in [1] %}\n{% for z in nope.y %}\n{% endfor %}{% endfor %}": 2,
		"{% for x in [1] %}{% endfor %}\na {% for x in nope.y %}\nb{% endfor %}\n{% for x in [1] %}{% endfor %}": 2,
		"a {# x #}{# x #}{# x #}{% for x in nope.y %}\n{% for z in x %}{% endfor %}{% endfor %}":                 1,
		"a {% if uefi %}b{% endif %} {% for x in nope.y %}{% for z in x %}{% endfor %}{% endfor %}\n":            1,
	} {
		_, err := r.Render(t.Context(), body, machine())
		var mistake *render.Mistake
		if !errors.As(err, &mistake) || mistake.Line != line {
			t.Errorf("%q\n   says: %v\nshould be about line %d", body, err, line)
		}
	}
}

// Some of it is only found out with a machine at hand.
func TestAMistakeThatShowsWhenAFileIsFilledIn(t *testing.T) {
	r := among(nil)
	for body, want := range map[string]string{
		"{{ nope() }}":                                  "There is no function called “nope”.",
		"{{ hostname.nope() }}":                         "There is no method called “nope”.",
		"{{ nope.x }}":                                  "There is nothing called “nope”.",
		"{{ interfaces['eth9'].mtu }}":                  "There is nothing called “interfaces['eth9']”.",
		"{% set x = nope.y %}":                          "There is nothing called “nope”.",
		"{{ nope + 1 }}":                                "There is nothing in “nope” to work with.",
		"{{ group + 1 }}":                               "There is nothing in “group” to work with.",
		"{% for x in group %}{% endfor %}":              "There is nothing here to go through.",
		"{% include 'gone' %}":                          "There is no snippet called “gone”.",
		"{% if uefi %}\n{{ nope() | slug }}{% endif %}": "There is no function called “nope”.",
		"{{ range() }}":                                 "Range takes one number, two or three.",
		"{{ range(1, 2, 3, 4) }}":                       "Range takes one number, two or three.",
		"{{ range('a') }}":                              "Range takes whole numbers.",
		"{{ range(1, 2, 0) }}":                          "Range gets nowhere in steps of 0.",
		"{{ range(100000) }}":                           "Range gives 10,000 numbers at most.",
	} {
		line := 2 + strings.Count(strings.SplitN(body, "{{", 2)[0], "\n")
		_, err := r.Render(t.Context(), "a\n"+body, machine())
		if want := fmt.Sprintf("Line %d: %s", line, want); err == nil || err.Error() != want {
			t.Errorf("%q\n   says: %v\nshould: %s", body, err, want)
		}
		check.OK(t, r.Check("a\n"+body))
	}

	_, err := r.Render(t.Context(), "{{ 1 % 0 }}", nil)
	check.Fails(t, err, "Something is divided by 0.")
}

// What a machine never gets to is found as well, because another one may.
func TestWhatNothingIsCalledIsFoundWithoutAMachine(t *testing.T) {
	r := among(nil)
	for body, want := range map[string]string{
		"{{ hostname | nope }}":                                  "There is no filter called “nope”.",
		"{{ hostname | default('a | b') | upper | nope('c') }}":  "There is no filter called “nope”.",
		"{% filter nope %}a{% endfilter %}":                      "There is no filter called “nope”.",
		"{% if group %}{{ hostname\n | nope }}{% endif %}":       "There is no filter called “nope”.",
		"{% if hostname is nope %}{% endif %}":                   "There is no test called “nope”.",
		"{% if hostname is not nope %}{% endif %}":               "There is no test called “nope”.",
		"{% for x in name_servers if x is nope %}{% endfor %}":   "There is no test called “nope”.",
		"{% set x = 'it is here' ~ \"a | b \\\" | c\" | nope %}": "There is no filter called “nope”.",
	} {
		check.Equal(t, "Check of "+body, fmt.Sprint(r.Check("a\n"+body)), "Line 2: "+want)
		if _, err := r.Render(t.Context(), "a\n"+body, machine()); !strings.Contains(body, "group") {
			check.Equal(t, "Render of "+body, fmt.Sprint(err), "Line 2: "+want)
		}
	}
	for _, body := range []string{
		"{{ 'this is nope | nope' }}", "{# is nope | nope #}", "{% raw %}{{ a | nope }}{% endraw %}",
		"{% if a is defined and b is not none and 'c' is in name_servers %}{% endif %}", "{% filter oneline | upper %}a{% endfilter %}",
	} {
		check.OK(t, r.Check(body))
	}
}

func TestWhatATemplateIncludes(t *testing.T) {
	t.Parallel()
	const text = `{% include "find-disk" %}
{# {% include "remark" %} #}{% raw %}{% include "raw" %}{% endraw %}
{%- if uefi %}
{% include 'Wipe disk' ignore missing with context %}{% include "motd" without context -%}
{% endif %}`
	check.Equal(t, "what it includes", render.Includes(text), []render.Include{
		{Name: "find-disk", Line: 1}, {Name: "Wipe disk", Line: 4, Optional: true}, {Name: "motd", Line: 4},
	})
	check.Equal(t, "as far as it can be read", render.Includes("{% include 'a' %}\n{% if %}\n{% include 'b' %}"), []render.Include{{Name: "a", Line: 1}})
	check.Equal(t, "nothing", len(render.Includes("include 'a'")), 0)
}

func TestAMistakeInASnippetNamesIt(t *testing.T) {
	r := among(map[string]string{
		"unread":  "a\n\n{% if %}",
		"unknown": "a\n{{ nope() }}",
		"further": "\n\n\n{% if uefi %}{% include 'unknown' %}{% endif %}",
		"asks":    "\n{% include 'gone' %}",
		"divides": "\n{{ 1 % 0 }}",
		"round":   "\n{% include 'back' %}",
		"back":    "\n\n{% include 'round' %}",
		"itself":  "{% include 'itself' %}",
	})
	for name, want := range map[string]string{
		"unread":  "Line 3 of the snippet “unread”: {% if %} needs to say more.",
		"unknown": "Line 2 of the snippet “unknown”: There is no function called “nope”.",
		"further": "Line 2 of the snippet “unknown”: There is no function called “nope”.",
		"asks":    "Line 2 of the snippet “asks”: There is no snippet called “gone”.",
		"round":   "Line 3 of the snippet “back”: The snippet “round” includes itself.",
		"itself":  "Line 1 of the snippet “itself”: The snippet “itself” includes itself.",
	} {
		_, err := r.Render(t.Context(), "\n{% include '"+name+"' %}", machine())
		check.Fails(t, err)
		check.Equal(t, name, err.Error(), want)
	}
	check.Equal(t, "without a line", (&render.Mistake{Snippet: "x", Why: "So."}).Error(), "In the snippet “x”: So.")

	// One that may be missing is no mistake, but one that is there has to be right.
	_, err := r.Render(t.Context(), "{% include 'gone' ignore missing %}{% include 'unread' ignore missing %}", nil)
	check.Fails(t, err, "Line 3 of the snippet “unread”")
	_, err = r.Render(t.Context(), "{% include 'gone' ignore missing %}{{ nope() }}", nil)
	check.Fails(t, err, "Line 1: There is no function called “nope”.")
}

func TestWhatFailsOfTheServersOwnIsNoMistake(t *testing.T) {
	away := errors.New("the database went away")
	r := render.New(func(context.Context, string) (string, error) { return "", away })
	for _, body := range []string{"{% include 'x' %}", "{% include 'x' ignore missing %}"} {
		_, err := r.Render(t.Context(), body, nil)
		check.Equal(t, body, err, away)
	}

	gone, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := among(nil).Render(gone, "a", nil)
	check.Equal(t, "when nobody waits for it any more", err, context.Canceled)
}

func TestASnippetIsLookedForOnce(t *testing.T) {
	asked := 0
	r := render.New(func(context.Context, string) (string, error) { asked++; return "x", nil })
	out := check.Must[string](t)(r.Render(t.Context(), "{% for a in range(5) %}{% include 'x' %}{% endfor %}", nil))
	check.Equal(t, "what came out", out, "xxxxx")
	check.Equal(t, "how often it was looked for", asked, 1)
}

func TestNothingIsReadFromTheDisk(t *testing.T) {
	asked := ""
	r := render.New(func(_ context.Context, name string) (string, error) {
		asked = name
		return "", apierr.NotFound("There is no snippet called “%s”.", name)
	})
	for _, path := range []string{"/etc/passwd", "../../../../etc/passwd", "render_test.go"} {
		out, err := r.Render(t.Context(), "{% include '"+path+"' %}", nil)
		check.Fails(t, err, "There is no snippet called “"+path+"”.")
		check.Equal(t, "what came out", out, "")
		check.Equal(t, "what was asked for", asked, path)
	}
}

// Each of these made the engine go on until the server had no more room, which nothing that
// is written in Go can come back from. That this test is still there to say so is the point.
func TestNoTemplateStopsTheServer(t *testing.T) {
	r := among(nil)
	const inside = "Line 1: There is too much in this, or it is inside itself."
	for body, want := range map[string]string{
		"{{ " + strings.Repeat("(", 200_000) + "1" + strings.Repeat(")", 200_000) + " }}":     "Line 1: More than 64 brackets are inside each other here.",
		"{% if " + strings.Repeat("[", 7_000) + strings.Repeat("]", 7_000) + " %}{% endif %}": "Line 1: More than 64 brackets are inside each other here.",
		"{{ " + strings.Repeat("not ", 100_000) + "x }}":                                      "Line 1: This tag is longer than 16 KB.",
		strings.Repeat("{% if x %}", 40_000) + strings.Repeat("{% endif %}", 40_000):          "Line 1: More than 64 tags are inside each other here.",
		strings.Repeat("a", 2<<20):                                                                         "This is longer than 1024 KB, which no installer reads.",
		"{% macro m() %}{{ m() }}{% endmacro %}{{ m() }}":                                                  "Line 1: {% macro %} can’t be used here: a snippet does the same.",
		"{% block a %}{{ self.a() }}{% endblock %}":                                                        "Line 1: {% block %} can’t be used here: a snippet does the same.",
		"{% for i in [1] recursive %}{{ loop([1]) }}{% endfor %}":                                          "Line 1: A loop can’t go through itself here.",
		"{% set ns = namespace() %}{% set [ns][0].me = ns %}{{ ns }}":                                      "Line 1: A value is given a name like this: {% set name = value %}.",
		"{% set ns = namespace() %}{% set (ns).me = ns %}{{ ns }}":                                         "Line 1: A value is given a name like this: {% set name = value %}.",
		"{% set ns = namespace() %}{% set ns.me = ns %}{{ ns }}":                                           inside,
		"{% set ns = namespace() %}{% set ns.me = [ns, ns] %}{{ ns }}":                                     inside,
		"{% set ns = namespace() %}{% set ns['me'] = {'a': dict(b=ns)} %}{{ ns }}":                         inside,
		"{% set ns = namespace(b=namespace()) %}{% set ns.b.c = ns %}{{ ns }}":                             inside,
		"{% set interfaces.me = interfaces %}{{ interfaces }}":                                             inside,
		"{% set ns = namespace(x='x') %}{% for i in range(60) %}{% set ns.x = ns.x ~ ns.x %}{% endfor %}":  inside,
		"{% set ns = namespace(x=[1]) %}{% for i in range(60) %}{% set ns.x = [ns.x, ns.x] %}{% endfor %}": inside,
		"{% set ns = namespace(x=[1]) %}{% for i in range(2000) %}{% set ns.x = [ns.x] %}{% endfor %}":     inside,
	} {
		_, err := r.Render(t.Context(), body, machine())
		check.Fails(t, err)
		check.Equal(t, body[:min(len(body), 100)], err.Error(), want)
	}
}

func TestATemplateHasAnEnd(t *testing.T) {
	long := strings.Repeat("x", 1<<20)
	// The clock stands still here while anything is worked out, so that a slow computer does not
	// come to the time that is allowed before it comes to what each of these is about.
	synctest.Test(t, func(t *testing.T) {
		r := among(map[string]string{"long": long, "short": "x"})
		for body, want := range map[string]string{
			"{% for a in range(10000) %}{% for b in range(10000) %}x{% endfor %}{% endfor %}":                                  "Line 1: Its loops go round too often.",
			"{% for a in range(10000) %}{% for b in range(10000) %}{% endfor %}{% endfor %}":                                   "Line 1: Its loops go round too often.",
			"{% filter upper %}{% for a in range(10000) %}{% for b in range(10000) %}x{% endfor %}{% endfor %}{% endfilter %}": "Line 1: Its loops go round too often.",
			"{% filter upper %}\n{% for a in range(10000) %}" + strings.Repeat("x", 100_000) + "{% endfor %}{% endfilter %}":   "Line 2: Its loops go round too often.",
			"{% for a in range(10) %}{% include 'long' %}{% endfor %}":                                                         "What comes out of it is larger than 8 MB, which no installer reads.",
			"{% for a in range(300) %}{% include 'short' %}{% endfor %}":                                                       "It includes snippets more than 256 times.",
		} {
			_, err := r.Render(t.Context(), body, nil)
			check.Fails(t, err)
			check.Equal(t, body[:40], err.Error(), want)
		}

		slow := render.New(func(context.Context, string) (string, error) {
			time.Sleep(6 * time.Second)
			return "x", nil
		})
		_, err := slow.Render(t.Context(), "{% include 'x' %}", nil)
		check.Fails(t, err, "It takes longer than 5 seconds to fill in.")
	})
}

// Blanks and line breaks are what a file is made of as much as anything else.
func TestATagTakesTheBlanksOnlyWhereItIsFirst(t *testing.T) {
	r := among(map[string]string{"line": "x\n"})
	for body, want := range map[string]string{
		"{{ a }} {% if b %}{{ b }}{% endif %} c":                   "A B c",
		"a {% if b %} b {% endif %} c":                             "a  b  c",
		"  {% if b %} b {% endif %} c":                             " b  c",
		"  {{ a }}\n  {{ b }}":                                     "  A\n  B",
		"a\n  {% if b %}\n  b\n  {% endif %}\nc":                   "a\n  b\nc",
		"a\n\t{# x #}\nb":                                          "a\nb",
		"a {# x #} {# y #} b":                                      "a   b",
		"a\n  {%+ if b %}b{% endif %}":                             "a\n  b",
		"a \n {%- if b -%} \n b {%- endif %} c":                    "ab c",
		"{% if\n b %} {% if b %} b{% endif %}{% endif %}":          "  b",
		"{% raw %}\n {% if %} {% endraw %} {% if b %}b{% endif %}": " {% if %}  b",
		"a\n{% include 'line' %}\nb\n":                             "a\nx\nb\n",
		"a\n\n\n":                                                  "a\n\n\n",
	} {
		out, err := r.Render(t.Context(), body, map[string]any{"a": "A", "b": "B"})
		if err != nil || out != want {
			t.Errorf("%q\n came out as: %q, %v\nbut should as: %q", body, out, err, want)
		}
	}
}

func TestManyAreFilledInAtOnceAndNoneTouchesAnother(t *testing.T) {
	r := among(map[string]string{"motd": "{% set name = 'mine' %}{{ name }}"})
	given := machine()
	before := maps.Clone(given)
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() {
			out, err := r.Render(t.Context(), "{{ name }} {% set name = 'x' %}{% include 'motd' %} {{ name }}", given)
			if err != nil || out != "web01 mine x" {
				t.Errorf("this came out as %q, %v", out, err)
			}
		})
	}
	all.Wait()
	check.Equal(t, "what was given", given, before)

	// The engine's own filters are shared with whatever else uses it.
	check.True(t, "the engine is left as it is", !builtins.Filters.Exists("oneline"))
}

// FuzzRender looks for a template that takes the whole server with it.
func FuzzRender(f *testing.F) {
	f.Add(preseed)
	for body := range broken {
		f.Add(body)
	}
	f.Add("{% set ns = namespace(b=1) %}{% for a in range(3) %}{% set ns.b = ns.b ~ a %}{% endfor %}{{ ns.b | oneline }}")
	r := among(map[string]string{"x": "{% include 'x' %}"})
	f.Fuzz(func(t *testing.T, body string) {
		var mistake *render.Mistake
		if _, err := r.Render(t.Context(), body, machine()); err != nil && !errors.As(err, &mistake) {
			t.Errorf("%q: %v", body, err)
		}
	})
}
