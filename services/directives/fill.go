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
	"unicode"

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

// ours are the filters that an insert has besides those of the engine: for names that somebody
// gave with blanks or commas between them, and that the file has to have in its own way.
var ours = map[string]string{"words": " ", "commas": ",", "lines": "\n"}

func filters() *exec.FilterSet {
	all := exec.NewFilterSet(map[string]exec.FilterFunction{}).Update(builtins.Filters)
	for name, between := range ours {
		filter := func(_ *exec.Evaluator, in *exec.Value, _ *exec.VarArgs) *exec.Value {
			names := strings.FieldsFunc(in.String(), func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
			return exec.AsSafeValue(strings.Join(names, between))
		}
		if err := all.Register(name, filter); err != nil {
			panic(err) // The engine has one by that name now.
		}
	}
	return all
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
		Filters:           filters(),
		Tests:             builtins.Tests,
		ControlStructures: builtins.ControlStructures,
		Methods:           builtins.Methods,
	})
	if err != nil {
		return "", err
	}
	return template.ExecuteToString(exec.NewContext(given))
}
