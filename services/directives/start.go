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

import "strings"

// Start is the text that a new file begins as: made from a few choices, put together from
// some of the directives, or a starter of the library.
func (f *Format) Start(choices map[string]string) (string, error) {
	given, err := answers(f.Choices, choices)
	if err != nil {
		return "", err
	}
	if f.skeleton != "" {
		text, err := fillIn(f.skeleton, given)
		return strings.TrimRight(text, "\n") + "\n", err
	}
	text := f.starter
	for _, id := range f.Skeleton.Directives {
		edit, err := f.Place(text, id, nil)
		if err != nil {
			return "", err
		}
		text = edit.Apply(text)
	}
	return text, nil
}
