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

package accounts

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

// longestText is what the columns for names and addresses hold.
const longestText = 255

// foldUsername is a name as it is kept and looked for.
func foldUsername(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// checkText takes the space around a text away, and says what is wrong with the rest.
func checkText(wrong apierr.Fields, field, text string) string {
	text = strings.TrimSpace(text)
	switch {
	case utf8.RuneCountInString(text) > longestText:
		wrong.Add(field, "This may have %d characters at most.", longestText)
	case strings.ContainsFunc(text, unicode.IsControl):
		wrong.Add(field, "This has a character in it that cannot be seen.")
	}
	return text
}

func checkRole(wrong apierr.Fields, role models.Role) {
	if !role.Valid() {
		wrong.Add("role", "This has to be viewer, operator or admin.")
	}
}

func checkEmail(wrong apierr.Fields, email string) string {
	email = checkText(wrong, "email", email)
	if email == "" {
		return ""
	}
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		wrong.Add("email", "This is not an email address.")
	}
	return email
}
