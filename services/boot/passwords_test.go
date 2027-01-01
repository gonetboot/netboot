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

package boot_test

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

const answersWithPasswords = `<?xml version="1.0" encoding="utf-8"?>
<unattend xmlns="urn:schemas-microsoft-com:unattend">
  <Credentials><Password>{{ windows_join_password | e }}</Password></Credentials>
  <AutoLogon>
    <Password><PlainText> True </PlainText><Value>{{ windows_admin_password | e }}</Value></Password>
  </AutoLogon>
  <AdministratorPassword>
    <Value>{{ windows_admin_password | e }}</Value>
    <PlainText>true</PlainText>
  </AdministratorPassword>
  <LocalAccount>
    <Password>
      <Value>new-{{ windows_user_password | e }}!</Value>
      <PlainText>true</PlainText>
    </Password>
    <Name>{{ hostname }}</Name>
  </LocalAccount>
  <Password><Value/><PlainText>true</PlainText></Password>
  <Password><Value>aABpAA==</Value><PlainText>false</PlainText></Password>
  <Password><Value>nothing says how it is</Value></Password>
</unattend>
`

func withPasswords(m *models.Machine) {
	m.Variables = map[string]string{
		"windows_admin_password": "Conformance-Pass-4821!", "windows_user_password": `é🙂<&"'`, "windows_join_password": "join-me",
	}
}

func TestNobodyReadsAPasswordThatWindowsIsSent(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	file := seed.Template(t, b.db, "windows", func(f *models.Template) { f.Format, f.Body = models.FormatUnattend, answersWithPasswords })
	web01 := b.web01(b.windows(func(e *models.BootEntry) { e.TemplateID = &file.ID }), withPasswords)
	sent := b.sent(web01)
	text := check.Must[string](t)(sent.AnswerFile(t.Context()))

	// What Windows System Image Manager makes of them.
	const forAdministrator = "QwBvAG4AZgBvAHIAbQBhAG4AYwBlAC0AUABhAHMAcwAtADQAOAAyADEAIQBBAGQAbQBpAG4AaQBzAHQAcgBhAHQAbwByAFAAYQBzAHMAdwBvAHIAZAA="
	forUser := hiddenAs("new-é🙂<&\"'!Password")
	check.Equal(t, "the file", text, strings.NewReplacer(
		"{{ windows_join_password | e }}", "join-me",
		"<PlainText> True </PlainText><Value>{{ windows_admin_password | e }}</Value>", "<PlainText>false</PlainText><Value>"+hiddenAs("Conformance-Pass-4821!Password")+"</Value>",
		"{{ windows_admin_password | e }}</Value>\n    <PlainText>true", forAdministrator+"</Value>\n    <PlainText>false",
		"new-{{ windows_user_password | e }}!</Value>\n      <PlainText>true", forUser+"</Value>\n      <PlainText>false",
		"{{ hostname }}", "web01",
	).Replace(answersWithPasswords))

	// And a page still knows which value is where.
	var filled []string
	for _, f := range sent.FilledIn(t.Context()) {
		filled = append(filled, f.Names[0]+" "+text[f.From:f.To])
	}
	check.Equal(t, "what was filled in", strings.Join(filled, "\n"), strings.Join([]string{
		"windows_join_password join-me",
		"windows_admin_password " + hiddenAs("Conformance-Pass-4821!Password"),
		"windows_admin_password " + forAdministrator,
		"windows_user_password " + forUser,
		"hostname web01",
	}, "\n"))
}

func hiddenAs(text string) string {
	var raw []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		raw = append(raw, byte(unit), byte(unit>>8))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func TestAPasswordIsHiddenInAFileThatIsOnlyTriedOrBroken(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	const password = "<AdministratorPassword><Value>secret</Value><PlainText>true</PlainText></AdministratorPassword>"
	web01 := b.web01(b.windows(b.unattended("1")))
	sent := func(format models.Format, body string) string {
		t.Helper()
		file := &models.Template{Name: "draft", Format: format, Body: body}
		tried := check.Must[*boot.Sent](t)(b.writer().For(t.Context(), plan.For{Machine: web01.ID, Answers: file}, base))
		return check.Must[string](t)(tried.AnswerFile(t.Context()))
	}
	hides := "<AdministratorPassword><Value>" + hiddenAs("secretAdministratorPassword") + "</Value><PlainText>false</PlainText></AdministratorPassword>"
	check.Equal(t, "with a mistake after it", sent(models.FormatUnattend, "<unattend>"+password+"<b></unattend>"), "<unattend>"+hides+"<b></unattend>")
	check.Equal(t, "in a file that nobody has said the format of", sent(models.FormatOther, password), hides)
}

func TestAFileForAnotherSystemIsSentAsItIs(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	web01 := b.web01(seed.Entry(t, b.db, "Debian 13", installs(t, b.db, "debian-preseed", answersWithPasswords)), withPasswords)
	text := check.Must[string](t)(b.sent(web01).AnswerFile(t.Context()))
	check.Contains(t, text, "<Value>Conformance-Pass-4821!</Value>\n    <PlainText>true</PlainText>")
}
