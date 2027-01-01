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
	"fmt"
	"strings"
)

// octal writes a text so that printf in a shell script makes it again, whatever quotes stand
// around it there. A snippet has double ones of its own, and can be put between the single ones of
// another command, so nothing that anybody has written may have either of them. All that a shell or
// printf reads something into is said by its number instead:
//
//	printf "{{ key | octal }}\n" >> /root/.ssh/authorized_keys
func octal(text string) string {
	const plain = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/=@._:,- "
	var out strings.Builder
	for _, one := range []byte(text) {
		if strings.IndexByte(plain, one) >= 0 {
			out.WriteByte(one)
		} else {
			fmt.Fprintf(&out, `\%03o`, one)
		}
	}
	return out.String()
}
