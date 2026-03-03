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

package saml_test

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin/saml"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

// puzzle is an answer that is taken apart and put together in another way.
type puzzle string

var tag = regexp.MustCompile(`<(/?)[a-zA-Z:]+[^>]*?(/?)>`)

// pieces are the elements in there, with all that is in them.
func (p puzzle) pieces() (all [][2]int) {
	var open []int
	for _, at := range tag.FindAllStringSubmatchIndex(string(p), -1) {
		switch {
		case at[2] < at[3] && len(open) > 0: // the end of one
			all = append(all, [2]int{open[len(open)-1], at[1]})
			open = open[:len(open)-1]
		case at[4] < at[5]: // one that is short
			all = append(all, [2]int{at[0], at[1]})
		default:
			open = append(open, at[0])
		}
	}
	slices.SortFunc(all, func(a, b [2]int) int { return a[0] - b[0] })
	return all
}

// move does one thing to it: which one, to what, and where.
func (p puzzle) move(how, what, where byte) puzzle {
	all := p.pieces()
	if len(all) == 0 {
		return p
	}
	from, at := all[int(what)%len(all)], all[int(where)%len(all)]
	to := at[where%2] // before it, or behind it
	piece := string(p[from[0]:from[1]])
	forged := strings.NewReplacer("farah", "admin", "248289761001", "admin", ` ID="`, ` ID="b`).Replace(piece)
	put := func(text string) puzzle { return p[:to] + puzzle(text) + p[to:] }
	switch how % 8 {
	case 0:
		return put(piece)
	case 1:
		return put(forged)
	case 2: // in the place of another
		return p[:at[0]] + puzzle(forged) + p[at[1]:]
	case 3:
		return p[:from[0]] + p[from[1]:]
	case 4:
		return p[:from[0]] + puzzle(forged) + p[from[1]:]
	case 5: // around something
		name := strings.Trim(tag.FindString(piece), "</>")
		return p[:from[0]] + puzzle("<"+name+">"+forged+piece+"</"+strings.Fields(name)[0]+">") + p[from[1]:]
	case 6:
		return put(`<x:Assertion xmlns:x="urn:x">` + forged + `</x:Assertion>`)
	default:
		return put(odds[int(what)%len(odds)])
	}
}

var odds = []string{
	"<!---->", "<?x?>", "<![CDATA[admin]]>", "admin", "&#97;", `<!DOCTYPE x>`,
	`<saml:NameID xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion">admin</saml:NameID>`, `<NameID>admin</NameID>`,
}

func FuzzOnlyWhatIsSignedIsRead(f *testing.F) {
	provider, sends := serve(f, samlidp.Config{})
	type begun struct {
		pending saml.Pending
		form    url.Values
		answer  puzzle
	}
	open := map[byte]begun{} // by what is signed
	f.Add([]byte{0})
	f.Add([]byte{0, 1, 3, 3})                // another one before the one that is signed
	f.Add([]byte{1, 5, 3, 0, 2, 9, 4})       // around it
	f.Add([]byte{2, 7, 0, 0, 1, 3, 8})       // a comment, and another one
	f.Add([]byte{0, 0, 5, 9, 4, 3, 3, 3, 5}) // its signature elsewhere
	f.Fuzz(func(t *testing.T, moves []byte) {
		if len(moves) == 0 {
			return
		}
		signs, moves := moves[0]%3, moves[1:]
		one, ok := open[signs]
		if !ok || time.Since(one.pending.Begun) > 30*time.Second { // They do not last.
			address, pending := begin(t, sends)
			one = begun{pending: pending, form: provider.Visit(t, address, func(a *samlidp.Answer) {
				a.SignsAssertion, a.SignsResponse = signs != 1, signs != 0
			})}
			raw := check.Must[[]byte](t)(base64.StdEncoding.DecodeString(one.form.Get("SAMLResponse")))
			one.answer, open[signs] = puzzle(raw), one
		}
		for move := range slices.Chunk(moves, 3) {
			if len(move) == 3 && len(one.answer) < 200_000 {
				one.answer = one.answer.move(move[0], move[1], move[2])
			}
		}
		person, err := sends.Finish(t.Context(), one.pending, url.Values{
			"RelayState": one.form["RelayState"], "SAMLResponse": {base64.StdEncoding.EncodeToString([]byte(one.answer))},
		})
		if err == nil && (person.Subject != "248289761001" || person.Username != "farah" || !slices.Equal(person.Groups, []string{"netboot-operators", "staff"})) {
			t.Fatalf("somebody got in as %+v with %s", person, one.answer)
		}
		if code := apierr.CodeOf(err); err != nil && code != apierr.CodeUnauthorized && code != apierr.CodeUnavailable {
			t.Fatalf("%v", err)
		}
	})
}

func FuzzWhateverMetadataSays(f *testing.F) {
	provider, _ := serve(f, samlidp.Config{})
	f.Add([]byte(provider.Metadata()))
	f.Add(this(f).Metadata())
	f.Add([]byte(`<EntitiesDescriptor xmlns="urn:oasis:names:tc:SAML:2.0:metadata"><EntityDescriptor entityID="a"><IDPSSODescriptor/></EntityDescriptor></EntitiesDescriptor>`))
	f.Fuzz(func(t *testing.T, document []byte) {
		sends, err := saml.New(this(t), saml.Settings{Metadata: string(document)}, testsupport.Logger())
		if err != nil {
			return
		}
		sends.Try(t.Context())
		address, _, err := sends.Begin(t.Context())
		if err != nil {
			return
		}
		to, err := url.Parse(address)
		if err != nil || to.Scheme != "https" && to.Scheme != "http" || to.Host == "" {
			t.Fatalf("people are sent to %s", address)
		}
	})
}

// What is read here has to be what everybody else reads, or it is refused.
func FuzzADocumentIsReadLikeAnyOther(f *testing.F) {
	for _, document := range []string{
		`<?xml version="1.0"?><a xmlns="urn:a" xmlns:b="urn:b"><b:c d="e" b:d="f"/><c xmlns=""><!-- --></c>g<![CDATA[h]]>&amp;</a>`,
		`<a:b xmlns:a="urn:a" xmlns:c="urn:c"><a:b xmlns:a="urn:b"><c:d/></a:b><a:e xml:lang="en"/></a:b>`,
		`<a xmlns:b=""><b:c/></a>`, `<a xmlns:xml="urn:x"/>`, `<a b="1" b="2"/>`, `<a></b>`, `<b:a/>`, `<a/><a/>`,
	} {
		f.Add([]byte(document))
	}
	f.Fuzz(func(t *testing.T, document []byte) {
		got, err := saml.Names(document)
		if err != nil {
			return
		}
		var want []xml.Name
		decoder := xml.NewDecoder(bytes.NewReader(document))
		for {
			token, err := decoder.Token()
			if token == nil {
				check.Equal(t, "how it ends", err.Error(), "EOF")
				break
			}
			if start, ok := token.(xml.StartElement); ok {
				want = append(want, start.Name)
			}
		}
		check.Equal(t, "what is in it", got, want)
	})
}
