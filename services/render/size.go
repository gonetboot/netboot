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

package render

import (
	"reflect"

	"github.com/nikolalohinski/gonja/v2/exec"
)

// fits reports whether there is no more in a value than there is room left.
func fits(value any, left *int) bool { return hasRoom(reflect.ValueOf(value), left, 0) }

// deepestValue is how deep a value may go. There is something in between wherever one thing is in
// another, and one that is inside itself goes on for ever.
const deepestValue = 1000

func hasRoom(v reflect.Value, left *int, deep int) bool {
	if *left--; *left < 0 || deep > deepestValue {
		return false
	}
	switch v.Kind() {
	case reflect.String:
		*left -= v.Len()
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return true
		}
		if value, ok := reflect.TypeAssert[*exec.Value](v); ok {
			return hasRoom(value.Val, left, deep+1)
		}
		return hasRoom(v.Elem(), left, deep+1)
	case reflect.Slice:
		for i := range v.Len() {
			if !hasRoom(v.Index(i), left, deep+1) {
				return false
			}
		}
	case reflect.Map:
		for _, value := range v.Seq2() {
			if !hasRoom(value, left, deep+1) {
				return false
			}
		}
	case reflect.Struct:
		// What the engine makes of {'a': 1}. All other structs are the engine's own.
		switch v.Interface().(type) {
		case exec.Dict, exec.Pair:
			for _, value := range v.Fields() {
				if !hasRoom(value, left, deep+1) {
					return false
				}
			}
		}
	}
	return *left >= 0
}
