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

package ways

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gonetboot/netboot/apierr"
)

// Refusal is why somebody came back from their provider and is not signed in. Their browser
// takes it along to the sign-in page. It is sealed for that, or others could have words of their
// own said on that page.
type Refusal struct {
	Code    apierr.Code `json:"code"`
	Message string      `json:"message"`
}

const refusalLabel = "why somebody was not signed in"

// SealRefusal makes a refusal ready for a cookie, which has room for only so much. There is none
// where nobody is sent anywhere: anybody can ask for one, and it is no reason to make a key.
func (s *Service) SealRefusal(is Refusal) (string, error) {
	if len(s.Buttons()) == 0 {
		return "", errOff
	}
	const longest = 600
	if letters := []rune(is.Message); len(letters) > longest {
		is.Message = string(letters[:longest]) + "…"
	}
	return s.sealed(refusalLabel, is)
}

// OpenRefusal is what SealRefusal has sealed.
func (s *Service) OpenRefusal(text string) (Refusal, error) {
	return opened[Refusal](s, refusalLabel, text)
}

// sealed is something for a browser to keep for a while, which can neither read nor change it.
func (s *Service) sealed(label string, what any) (string, error) {
	var text strings.Builder
	write := json.NewEncoder(&text)
	write.SetEscapeHTML(false) // which would make six letters of one
	if err := write.Encode(what); err != nil {
		return "", fmt.Errorf("seal: %w", err)
	}
	return s.box.Seal(label, text.String())
}

func opened[T any](s *Service, label, text string) (is T, err error) {
	raw, err := s.box.Open(label, text)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &is)
	}
	return is, err
}
