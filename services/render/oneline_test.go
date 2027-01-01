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
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

// Each of these is a way to get it wrong that leaves something that still looks like a
// script. It would only be found out on a machine that is installed by half.
func TestAScriptGoesOnOneLine(t *testing.T) {
	r := among(nil)
	for _, one := range []struct{ what, script, want string }{
		{"a command a line", "foo\nbar\n", "foo ; bar"},
		{"a remark, which all the rest would be a part of", "# why\nfoo\n  # and why\nbar\n", "foo ; bar"},
		{"empty lines", "foo\n\n \nbar\n", "foo ; bar"},
		{"then", "if [ -f /x ]; then\n  foo\nfi\n", "if [ -f /x ]; then foo ; fi"},
		{"then by itself", "if [ -f /x ]\nthen\nfoo\nelse\nbar\nfi", "if [ -f /x ] ; then foo ; else bar ; fi"},
		{"do", "for i in a b\ndo\nfoo $i\ndone\n", "for i in a b ; do foo $i ; done"},
		{"what ends in an operator", "a &&\nb ||\nc |\nd\n", "a && b || c | d"},
		{"what ends by itself", "a ;\nb &\nc\n", "a ; b & c"},
		{"a backslash", "printf \"%s\" x \\\n  > /tmp/y\n", "printf \"%s\" x > /tmp/y"},
		{"a backslash before nothing", "foo \\\n\nbar\n", "foo bar"},
		{"a case", "case $x in\n  a|b.*)\n    foo\n    ;;\n  *)\n    bar ;;\nesac\n", "case $x in a|b.*) foo ;; *) bar ;; esac"},
		{"a bracket that ends no case", "x=$(date)\ny=1\n", "x=$(date) ; y=1"},
		{"a function and a subshell", "f() {\n  foo\n}\n(\nbar\n)\n", "f() { foo ; } ; ( bar ; )"},
		{"nothing", "\n# only a remark\n\n", ""},
	} {
		out := check.Must[string](t)(r.Render(t.Context(), "{{ script | oneline }}", map[string]any{"script": one.script}))
		check.Equal(t, one.what, out, one.want)
	}
}
