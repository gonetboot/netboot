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

package directives

import (
	"slices"
	"strings"

	"github.com/nikolalohinski/gonja/v2/builtins"
	"github.com/nikolalohinski/gonja/v2/config"
	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/loaders"

	"github.com/gonetboot/netboot/apierr"
)

// answers are the values of some fields as a template has them, with the default of each that
// was left empty.
func answers(fields []Field, values map[string]string) (map[string]any, error) {
	wrong := apierr.Fields{}
	given := map[string]any{}
	for _, field := range fields {
		value := values[field.Name]
		if strings.TrimSpace(value) == "" {
			value = field.Default
		}
		given[field.Name] = value
		switch {
		case field.Type == "boolean":
			given[field.Name] = value == "true"
			if value != "true" && value != "false" {
				wrong.Add(field.Name, "This is either true or false.")
			}
		case field.Type == "choice" && !slices.Contains(field.Options, value):
			wrong.Add(field.Name, "This is one of %s.", strings.Join(field.Options, ", "))
		case strings.ContainsAny(value, "\r\n") && !strings.Contains(field.Default, "\n"):
			// The next line would be something else to the installer.
			wrong.Add(field.Name, "This has to fit on one line.")
		}
	}
	for name := range values {
		if _, asked := given[name]; !asked {
			wrong.Add(name, "Nothing here is called this.")
		}
	}
	return given, wrong.Err()
}

// fillIn answers what a template of ours asks. Its tags are written << >> and <% %>, because
// those with braces belong to the file it goes into, and are for when a machine asks for that.
func fillIn(source string, given map[string]any) (string, error) {
	settings := config.New()
	settings.VariableStartString, settings.VariableEndString = "<<", ">>"
	settings.BlockStartString, settings.BlockEndString = "<%", "%>"
	settings.CommentStartString, settings.CommentEndString = "<#", "#>"
	settings.TrimBlocks, settings.LeftStripBlocks = true, true

	loader, err := loaders.NewShiftedLoader("insert", strings.NewReader(source), nil)
	if err != nil {
		return "", err
	}
	template, err := exec.NewTemplate("insert", settings, loader, &exec.Environment{
		Context:           exec.EmptyContext().Update(builtins.GlobalFunctions).Update(builtins.GlobalVariables),
		Filters:           builtins.Filters,
		Tests:             builtins.Tests,
		ControlStructures: builtins.ControlStructures,
		Methods:           builtins.Methods,
	})
	if err != nil {
		return "", err
	}
	return template.ExecuteToString(exec.NewContext(given))
}
