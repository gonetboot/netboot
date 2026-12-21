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

package envfile

import (
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

func TestParse(t *testing.T) {
	t.Parallel()
	values, err := Parse("\ufeff# a comment\r\n" + `
PLAIN=text
EMPTY=
  BLANKS  =  left out	
KEPT="  in quotes "
DOLLAR=pa$SWORD${HOME}
HASH=a#b # c
EQUALS=c2VjcmV0==
PATH=C:\ProgramData\Netboot
QUOTED="C:\new\\files"
SHARE='\\server\images'
INNER=don't say "no"
BOTH="'a"b'"
TWICE=first
  # TWICE=not this
TWICE=last`)
	check.OK(t, err)
	check.Equal(t, "what the file says", values, map[string]string{
		"PLAIN": "text", "EMPTY": "", "BLANKS": "left out", "KEPT": "  in quotes ", "DOLLAR": "pa$SWORD${HOME}", "HASH": "a#b # c",
		"EQUALS": "c2VjcmV0==", "PATH": `C:\ProgramData\Netboot`, "QUOTED": `C:\new\\files`, "SHARE": `\\server\images`,
		"INNER": `don't say "no"`, "BOTH": `'a"b'`, "TWICE": "last",
	})
}

// This is what systemd 257 makes of the same lines.
func TestParseService(t *testing.T) {
	t.Parallel()
	values, err := ParseService(`
PLAIN=pa$SWORD
ESCAPED=pa\$S\\W\ORD
SINGLE='pa$S\\W\"ORD'
DOUBLE="pa\$S\\W\"O\RD"
HASH=a # b
INNER=a"b'c
SPACES = around
KEPT="  blanks "`)
	check.OK(t, err)
	check.Equal(t, "what the file says", values, map[string]string{
		"PLAIN": "pa$SWORD", "ESCAPED": `pa$S\WORD`, "SINGLE": `pa$S\\W\"ORD`, "DOUBLE": `pa$S\W"O\RD`,
		"HASH": "a # b", "INNER": `a"b'c`, "SPACES": "around", "KEPT": "  blanks ",
	})
}

func TestAWrongLineIsNamedAndNotShown(t *testing.T) {
	t.Parallel()
	for wrong, says := range map[string]string{
		"hunter2":          "line 2 is not NAME=value",
		"=hunter2":         "line 2 is not NAME=value",
		"DB-NAME=hunter2":  "line 2 is not NAME=value",
		"export A=hunter2": "line 2 is not NAME=value",
		"1ST=hunter2":      "line 2 is not NAME=value",
		`A="hunter2`:       "the value on line 2 begins with a quote and does not end with one",
		`A='hunter2"`:      "the value on line 2 begins with a quote and does not end with one",
		`A="`:              "the value on line 2 begins with a quote and does not end with one",
	} {
		_, err := Parse("ADDR=:80\n" + wrong + "\nDB_PASSWORD=hunter2\n")
		check.Fails(t, err, says)
		check.True(t, "it keeps to itself what is in "+wrong, err != nil && !strings.Contains(err.Error(), "hunter2"))
	}
}
