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
	"os/exec"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

func TestAnyTextGetsThroughAShell(t *testing.T) {
	r := among(nil)
	for _, text := range []string{
		"ssh-ed25519 AAAAC3Nz+/= alice@example.net",
		"ssh-ed25519 AAAAC3Nz Alice's laptop",
		`from="10.0.0.0/8",command="/usr/bin/backup --all" ssh-ed25519 AAAAC3Nz backup`,
		"100% `id` $(id) $HOME ${HOME} \\n \\047 a\\\\b ! # ; & | < > * ? ~ [a] {b}",
		"Zoë’s 7",
		"'",
		"",
	} {
		for _, script := range []string{`printf "{{ text | octal }}\n"`, `sh -c 'printf "{{ text | octal }}\n"'`, `sh -c "printf '{{ text | octal }}\n'"`} {
			filled := check.Must[string](t)(r.Render(t.Context(), script, map[string]any{"text": text}))
			out, err := exec.CommandContext(t.Context(), "sh", "-c", filled).Output()
			check.OK(t, err)
			check.Equal(t, "what "+script+" writes", strings.TrimSuffix(string(out), "\n"), text)
		}
	}
}
