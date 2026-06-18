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

package library_test

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
)

const twoKeys = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ2ZbU1n1mX1mX1mX1mX1mX1mX1mX1mX1mX1mX1mX1mX alice@example\n" +
	"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ2ZbU1n1mX1mX1mX1mX1mX1mX1mX1mX1mX1mX1mX1mY ben@example"

// asLittleAndAsMuch is what can be said about a machine: nothing, and everything.
var asLittleAndAsMuch = map[string]told{
	"told nothing": nil,
	"told all": {
		"disk_passphrase": "correct horse battery", "filesystem": "ext4", "keymap": "de", "locale": "de_DE.UTF-8", "mirror_host": "mirror.example",
		"mirror_path": "/debian", "ntp_server": "time.example", "packages": "vim htop", "post_kernel_options": "console=ttyS1", "proxy": "http://10.0.0.8:3128",
		"repo_url": "http://10.20.0.5:8080/media/rocky/", "root_authorized_keys": twoKeys, "root_password_crypted": "$6$abc$def", "timezone": "Europe/Berlin",
		"ubuntu_pro_token": "C123456789ABCDEFGHJKLMNP", "user_password_crypted": "$6$ghi$jkl", "windows_admin_password": "Pa$$<w0rd>", "windows_join_password": "a&b",
		"windows_join_user": "joiner", "windows_product_key": "VK7JG-NPHTM-C97JM-9MPGT-3V66T", "windows_timezone": "W. Europe Standard Time",
		"windows_user_password": `"c"`,
	},
}

// Whatever somebody puts into a file on its page, with whatever choices, a machine gets a file
// that its installer can read, however much or little is said about the machine.
//
// WORKBENCH_FILES names a folder that all of them are written into, so that the installers' own
// tools can have a look at them.
func TestWhatIsPutIntoAFileCanBeRead(t *testing.T) {
	l := open(t)
	all := check.Must[*directives.Catalogue](t)(directives.Load(l.files))
	for _, f := range all.Formats {
		made := map[string]string{}
		for in, base := range bases(l, f) {
			made[in] = base
			for _, s := range f.Sections {
				for _, d := range s.Directives {
					for of, values := range choices(d.Fields) {
						made[strings.Join([]string{in, d.ID, of}, " ")] = check.Must[directives.Edit](t)(f.Place(base, d.ID, values)).Apply(base)
					}
				}
			}
		}
		delete(made, "nothing")
		for of, body := range made {
			for with, said := range asLittleAndAsMuch {
				text := l.filled(body, said)
				if err := readable(f.Syntax, text); err != nil {
					t.Errorf("%s with %s, %s, cannot be read: %v\n%s", f.ID, of, with, err, text)
				}
				if folder := os.Getenv("WORKBENCH_FILES"); folder != "" {
					file := regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(of+" "+with), "-") + "." + string(f.ID)
					check.OK(t, os.WriteFile(filepath.Join(folder, file), []byte(text), 0o600))
				}
			}
		}
	}
}

// bases is what a file can begin as.
func bases(l *lab, f *directives.Format) map[string]string {
	found := map[string]string{"nothing": "", "new": check.Must[string](l)(f.Start(nil))}
	for _, file := range l.files.Starters {
		if file.Format == f.ID {
			found["starter"] = file.Text
		}
	}
	return found
}

// choices is all that can be chosen for some fields, one of each in turn.
func choices(fields []directives.Field) map[string]map[string]string {
	all := map[string]map[string]string{"as it is": nil}
	for _, field := range fields {
		options := field.Options
		if field.Type == "boolean" {
			options = []string{"true", "false"}
		}
		for _, option := range options {
			all[field.Name+" "+option] = map[string]string{field.Name: option}
		}
	}
	return all
}

// readable is what the parser for a syntax has against a text. The lines of a preseed and of a
// kickstart have none.
func readable(syntax, text string) error {
	switch syntax {
	case "json":
		return json.Unmarshal([]byte(text), new(map[string]any))
	case "yaml":
		return yaml.Unmarshal([]byte(text), new(map[string]any))
	case "xml":
		for in := xml.NewDecoder(strings.NewReader(text)); ; {
			if _, err := in.Token(); errors.Is(err, io.EOF) {
				return nil
			} else if err != nil {
				return err
			}
		}
	}
	return nil
}
