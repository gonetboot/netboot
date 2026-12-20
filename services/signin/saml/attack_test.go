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
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

// swap puts something else in the place of a text, which has to be there: an attack that
// changes nothing would prove nothing.
func swap(t *testing.T, before, after string) func(string) string {
	return func(text string) string {
		t.Helper()
		if !strings.Contains(text, before) {
			t.Errorf("%s is not in %s", before, text)
		}
		return strings.Replace(text, before, after, 1)
	}
}

// cut is an element out of a document, and what is around it.
func cut(t *testing.T, text, name string) (before, element, after string) {
	t.Helper()
	at := regexp.MustCompile("(?s)<" + name + "[ >].*?</" + name + ">").FindStringIndex(text)
	if at == nil {
		t.Fatalf("there is no %s in %s", name, text)
	}
	return text[:at[0]], text[at[0]:at[1]], text[at[1]:]
}

func without(t *testing.T, name string) func(string) string {
	return func(text string) string {
		t.Helper()
		before, _, after := cut(t, text, name)
		return before + after
	}
}

// refused has a provider answer in many ways, none of which gets anybody in.
func refused(t *testing.T, attacks map[string]attack) {
	t.Helper()
	provider, sends := serve(t, samlidp.Config{})
	for what, one := range attacks {
		person, err := signIn(t, provider, sends, one.change)
		if apierr.CodeOf(err) != apierr.CodeUnauthorized || !strings.Contains(err.Error(), one.says) {
			t.Errorf("%s: %v", what, err)
		}
		check.Equal(t, "who that is", person, signin.Person{})
	}
}

type attack struct {
	change func(*samlidp.Answer)
	says   string // to the log
}

func TestWhatAProviderSignsHasToBeForThisServerAndThisSignInAndNow(t *testing.T) {
	t.Parallel()
	in := func(before, after string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Assertion = swap(t, before, after) }
	}
	take := func(name string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Assertion = without(t, name) }
	}
	when := func(name string, later time.Duration) string {
		return name + `="` + time.Now().Add(later).UTC().Format(time.RFC3339) + `"`
	}
	conditions := func(more ...string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) {
			a.Assertion = func(text string) string {
				before, _, after := cut(t, text, "saml:Conditions")
				return before + `<saml:Conditions ` + strings.Join(more, " ") + `><saml:AudienceRestriction><saml:Audience>` +
					a.Service + `</saml:Audience></saml:AudienceRestriction></saml:Conditions>` + after
			}
		}
	}
	refused(t, map[string]attack{
		"for another server":            {func(a *samlidp.Answer) { a.Service = "https://wiki.example.net" }, "AudienceRestriction does not contain"},
		"for any server":                {take("saml:AudienceRestriction"), "has no AudienceRestriction"},
		"on no conditions":              {take("saml:Conditions"), "its assertion has no Conditions"},
		"on a condition of its own":     {in("<saml:AudienceRestriction>", `<x:Weather xmlns:x="urn:x">dry</x:Weather><saml:AudienceRestriction>`), "unrecognised conditions"},
		"for two servers":               {in("</saml:Conditions>", "<saml:AudienceRestriction><saml:Audience>wiki</saml:Audience></saml:AudienceRestriction></saml:Conditions>"), "AudienceRestriction does not contain"},
		"from a while ago":              {func(a *samlidp.Answer) { a.Issued = time.Now().Add(-2 * time.Minute) }, "expired"},
		"from later on":                 {func(a *samlidp.Answer) { a.Issued = time.Now().Add(4 * time.Minute) }, "in the future"},
		"no longer good":                {conditions(when("NotOnOrAfter", -4*time.Minute)), "Conditions is expired"},
		"not good yet":                  {conditions(when("NotBefore", 4*time.Minute)), "Conditions is not yet valid"},
		"from another provider":         {func(a *samlidp.Answer) { a.Provider = "https://id.example.com" }, "response Issuer does not match"},
		"from another provider, inside": {func(a *samlidp.Answer) { a.Assertion = swap(t, a.Provider, "https://id.example.com") }, "issuer is not"},
		"from nobody":                   {take("saml:Issuer"), "its assertion has no Issuer"},
		"about nobody":                  {take("saml:Subject"), "its assertion has no Subject"},
		"about nobody by name":          {take("saml:NameID"), "does not say whom it is about"},
		"about a blank":                 {func(a *samlidp.Answer) { a.NameID = " \n" }, "does not say whom it is about"},
		"about somebody foreign": {func(a *samlidp.Answer) {
			a.Assertion = func(text string) string {
				return swap(t, "</saml:NameID>", "</x:NameID>")(swap(t, "<saml:NameID", `<x:NameID xmlns:x="urn:x"`)(text))
			}
		}, "Subject has NameID in it where there should be none"},
		"about two people":   {in("<saml:SubjectConfirmation ", "<saml:NameID>admin</saml:NameID><saml:SubjectConfirmation "), "Subject has NameID in it"},
		"to another sign-in": {func(a *samlidp.Answer) { a.Request = "id-of-another" }, "does not match any of the possible request IDs"},
		"to another sign-in, inside": {func(a *samlidp.Answer) {
			a.Assertion = swap(t, `InResponseTo="`+a.Request, `InResponseTo="id-of-another`)
		}, "possible request IDs"},
		"to nobody who asked": {func(a *samlidp.Answer) {
			a.Response = swap(t, ` InResponseTo="`+a.Request+`" IssueInstant`, " IssueInstant")
		}, "does not match any of the possible request IDs"},
		"to nobody who asked, inside": {func(a *samlidp.Answer) { a.Assertion = swap(t, ` InResponseTo="`+a.Request+`"`, "") }, "possible request IDs"},
		"to be taken elsewhere":       {func(a *samlidp.Answer) { a.Callback = "https://wiki.example.net/callback" }, "does not match"},
		"to be taken elsewhere inside": {func(a *samlidp.Answer) {
			a.Assertion = swap(t, `Recipient="`+here, `Recipient="https://wiki.example.net`)
		}, "Recipient is not"},
		"to be taken anywhere": {func(a *samlidp.Answer) {
			a.SignsResponse, a.Response = true, swap(t, ` Destination="`+a.Callback+`"`, "")
		}, "`Destination` does not match"},
		"without a word on who can bring it": {take("saml:SubjectConfirmation"), "no bearer SubjectConfirmation"},
		"for whoever has a certain key":      {in("cm:bearer", "cm:holder-of-key"), "no bearer SubjectConfirmation"},
		"to be brought at any time":          {in(` NotOnOrAfter="`, ` NotAfter="`), "SubjectConfirmationData is expired"},
		"without an assertion":               {func(a *samlidp.Answer) { a.Sent = without(t, "saml:Assertion") }, "it has no assertion"},
		"without a sign-in":                  {take("saml:AuthnStatement"), "has no AuthnStatement"},
		"of another version":                 {in(`Version="2.0"`, `Version="1.1"`), "is not 2.0"},
	})
}

func TestAnAnswerHasToBeSignedByTheProvider(t *testing.T) {
	t.Parallel()
	stranger := samlidp.NewKey(t, time.Now().AddDate(1, 0, 0))
	sent := func(before, after string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Sent = swap(t, before, after) }
	}
	info := func(before, after string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Info = swap(t, before, after) }
	}
	refused(t, map[string]attack{
		"not signed":                      {func(a *samlidp.Answer) { a.SignsAssertion = false }, "signature element not present"},
		"signed by a stranger":            {func(a *samlidp.Answer) { a.Key, a.Shows = stranger, stranger }, "Could not verify certificate"},
		"signed by a stranger who lies":   {func(a *samlidp.Answer) { a.Key = stranger }, "verification error"},
		"signed by a stranger, unshown":   {func(a *samlidp.Answer) { a.Key, a.Sent = stranger, without(t, "ds:KeyInfo") }, "verification error"},
		"signed by a stranger, all of it": {func(a *samlidp.Answer) { a.Key, a.SignsResponse = stranger, true }, "verification error"},
		"signed twice, once by a stranger": {func(a *samlidp.Answer) {
			a.SignsResponse, a.Sent = true, func(text string) string { // The signature of all of it is good.
				before, assertion, after := cut(t, text, "saml:Assertion")
				return before + swap(t, "<ds:SignatureValue>", "<ds:SignatureValue>AAAA")(assertion) + after
			}
		}, "cannot validate signature"},
		"with a name put in":            {sent(">248289761001<", ">admin<"), "Signature could not be verified"},
		"with a username put in":        {sent(">farah<", ">admin<"), "Signature could not be verified"},
		"with a group put in":           {sent("</saml:AttributeValue></saml:Attribute></saml:AttributeStatement>", "</saml:AttributeValue><saml:AttributeValue>netboot-admins</saml:AttributeValue></saml:Attribute></saml:AttributeStatement>"), "Signature could not be verified"},
		"with a statement put in":       {sent("<saml:AttributeStatement>", `<saml:AttributeStatement><saml:Attribute Name="groups"><saml:AttributeValue>netboot-admins</saml:AttributeValue></saml:Attribute></saml:AttributeStatement><saml:AttributeStatement>`), "Signature could not be verified"},
		"with its signature taken out":  {func(a *samlidp.Answer) { a.Sent = without(t, "ds:Signature") }, "signature element not present"},
		"with an empty signature":       {func(a *samlidp.Answer) { a.Sent = without(t, "ds:SignatureValue") }, "Invalid Signature"},
		"with nothing in the signature": {func(a *samlidp.Answer) { a.Sent = without(t, "ds:SignedInfo") }, "Invalid Signature"},
		"signed with SHA-1":             {func(a *samlidp.Answer) { a.SHA1 = true }, "SHA-1 based signature algorithms are not accepted"},
		"signed with a password":        {info("2001/04/xmldsig-more#rsa-sha256", "2001/04/xmldsig-more#hmac-sha256"), "Unknown signature method"},
		"signed for something else":     {info(`URI="#a`, `URI="#b`), "Missing signature referencing the top-level element"},
		"signed for whatever is there": {func(a *samlidp.Answer) {
			a.Info = func(text string) string {
				_, id, _ := strings.Cut(text, `URI="`)
				id, _, _ = strings.Cut(id, `"`)
				return swap(t, id, "")(text)
			}
		}, "Reference URI must be"},
		"signed in a way of its own":      {info("2001/10/xml-exc-c14n#\"></ds:Transform>", "1999/REC-xslt-19991116\"></ds:Transform>"), "Unknown Transform Algorithm"},
		"signed for two things":           {info("</ds:Reference>", `</ds:Reference><ds:Reference URI="#b"></ds:Reference>`), "SignedInfo has Reference in it where there should be none"},
		"with a reference from elsewhere": {info("<ds:Reference ", `<x:Reference xmlns:x="urn:x"></x:Reference><ds:Reference `), "SignedInfo has Reference in it where there should be none"},
	})
}

// What is signed stays as it is in these, and so does its signature. Somebody only puts more
// around it, to have that read instead.
func TestNothingIsReadButWhatIsSigned(t *testing.T) {
	t.Parallel()
	forge := func(text string) string {
		return swap(t, ">248289761001<", ">admin<")(swap(t, ">farah<", ">admin<")(swap(t, ` ID="`, ` ID="b`)(text)))
	}
	// into puts something into an element, behind who that is from.
	into := func(element, what string) string { return swap(t, "</saml:Issuer>", "</saml:Issuer>"+what)(element) }
	object := func(signature, what string) string {
		return swap(t, "</ds:Signature>", "<ds:Object>"+what+"</ds:Object></ds:Signature>")(signature)
	}
	// around has only the assertion signed, and puts something in its place that is made of it.
	around := func(wrap func(signed, bare, signature, forged string) string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) {
			a.Sent = func(text string) string {
				before, signed, after := cut(t, text, "saml:Assertion")
				_, signature, _ := cut(t, signed, "ds:Signature")
				bare := without(t, "ds:Signature")(signed)
				return before + wrap(signed, bare, signature, forge(bare)) + after
			}
		}
	}
	// beside has the whole answer signed, and makes another of it.
	beside := func(wrap func(signed, bare, signature, forged string) string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) {
			a.SignsAssertion, a.SignsResponse = false, true
			a.Sent = func(text string) string {
				_, signature, _ := cut(t, text, "ds:Signature")
				bare := without(t, "ds:Signature")(text)
				return wrap(text, bare, signature, forge(bare))
			}
		}
	}
	extended := func(what string) string { return "<samlp:Extensions>" + what + "</samlp:Extensions>" }
	foreign := func(assertion string) string {
		const start, end = "<saml:Assertion ", "</saml:Assertion>"
		return `<x:Assertion xmlns:x="urn:x" ` + strings.TrimSuffix(strings.TrimPrefix(assertion, start), end) + "</x:Assertion>"
	}

	const twice = "Response has Assertion in it where there should be none"
	refused(t, map[string]attack{
		"before it":                 {around(func(signed, _, _, forged string) string { return forged + signed }), twice},
		"behind it":                 {around(func(signed, _, _, forged string) string { return signed + forged }), twice},
		"with its signature":        {around(func(_, bare, signature, forged string) string { return into(forged, signature) + bare }), twice},
		"with its ID":               {around(func(signed, bare, _, _ string) string { return swap(t, ">farah<", ">admin<")(bare) + signed }), twice},
		"around it":                 {around(func(signed, _, _, forged string) string { return into(forged, signed) }), "Assertion has Assertion in it"},
		"around it, and its ID":     {around(func(signed, bare, _, _ string) string { return into(bare, signed) }), "Assertion has Assertion in it"},
		"around it in a signature":  {around(func(signed, _, signature, forged string) string { return into(forged, object(signature, signed)) }), "Object has Assertion in it"},
		"around it in its own":      {around(func(_, bare, signature, forged string) string { return into(forged, object(signature, bare)) }), "Object has Assertion in it"},
		"in an extension before it": {around(func(signed, _, _, forged string) string { return extended(forged) + signed }), "Extensions has Assertion in it"},
		"with it in an extension":   {around(func(signed, _, _, forged string) string { return extended(signed) + forged }), "Extensions has Assertion in it"},
		"foreign, before it":        {around(func(signed, _, _, forged string) string { return foreign(forged) + signed }), twice},
		"foreign, around it":        {around(func(signed, _, _, forged string) string { return foreign(into(forged, signed)) }), twice},
		"foreign, behind it":        {around(func(signed, _, _, forged string) string { return signed + foreign(forged) }), twice},

		"answer around the answer":             {beside(func(signed, _, _, forged string) string { return into(forged, signed) }), "Response has Response in it"},
		"answer around it, with its signature": {beside(func(_, bare, signature, forged string) string { return into(forged, bare+signature) }), "Response has Response in it"},
		"answer around it in its signature":    {beside(func(_, bare, signature, forged string) string { return into(forged, object(signature, bare)) }), "Object has Response in it"},
		"answer around it in an extension":     {beside(func(signed, _, _, forged string) string { return into(forged, extended(signed)) }), "Extensions has Response in it"},
		"answer with its signature and not it": {beside(func(_, _, signature, forged string) string { return into(forged, signature) }), "cannot validate signature"},
		"answer with a second signature":       {beside(func(_, _, signature, forged string) string { return into(forged, signature+signature) }), "Response has Signature in it"},
		"answer with one within its signature": {beside(func(_, _, signature, forged string) string { return into(forged, object(signature, signature)) }), "Object has Signature in it"},
		"answer with the signature in an issuer": {beside(func(_, _, signature, forged string) string {
			return swap(t, "</saml:Issuer>", signature+"</saml:Issuer>")(forged)
		}), "Issuer has Signature in it"},

		"an assertion that is called like the answer": {func(a *samlidp.Answer) {
			a.Sent = func(text string) string {
				_, answer, _ := strings.Cut(text, ` ID="`)
				answer, rest, _ := strings.Cut(answer, `"`)
				_, assertion, _ := strings.Cut(rest, ` ID="`)
				assertion, _, _ = strings.Cut(assertion, `"`)
				return swap(t, answer, assertion)(text)
			}
		}, "do not have one each"},
	})
}

// Of two that say the same kind of thing, one reader takes the first and another the last.
func TestWhatDecidesIsThereOnce(t *testing.T) {
	t.Parallel()
	attacks := map[string]attack{}
	for name, in := range map[string]string{
		"samlp:Status": "Response", "samlp:StatusCode": "Status", "saml:Assertion": "Response",
		"saml:Issuer": "Response", "saml:Subject": "Assertion", "saml:NameID": "Subject",
		"saml:SubjectConfirmationData": "SubjectConfirmation", "saml:Conditions": "Assertion",
		"ds:Signature": "Assertion", "ds:SignedInfo": "Signature", "ds:SignatureValue": "Signature",
		"ds:CanonicalizationMethod": "SignedInfo", "ds:SignatureMethod": "SignedInfo", "ds:Reference": "SignedInfo",
		"ds:Transforms": "Reference", "ds:DigestMethod": "Reference", "ds:DigestValue": "Reference",
	} {
		_, local, _ := strings.Cut(name, ":")
		attacks[name] = attack{func(a *samlidp.Answer) {
			a.Sent = func(text string) string {
				before, one, after := cut(t, text, name)
				return before + one + one + after
			}
		}, in + " has " + local + " in it where there should be none"}
	}
	refused(t, attacks)
}

// A signature does not cover a comment, so that anybody can put one in without breaking it.
// Some readers have taken a name for over where one begins.
func TestANameIsNotCutByWhatNoSignatureCovers(t *testing.T) {
	t.Parallel()
	named := func(sent string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.NameID, a.Sent = "admin.farah", swap(t, "admin.farah", sent) }
	}
	refused(t, map[string]attack{
		"a comment":          {named("admin<!-- -->.farah"), "it has comments"},
		"an instruction":     {named("admin<?x y?>.farah"), "it has comments"},
		"one before it all":  {func(a *samlidp.Answer) { a.Sent = func(text string) string { return "<?x y?>" + text } }, "it has comments"},
		"a second beginning": {func(a *samlidp.Answer) { a.Sent = func(text string) string { return text + `<?xml version="1.0"?>` } }, "it has comments"},
		"another beginning":  {named(`admin<?xml version="1.0"?>.farah`), "it has comments"},
	})
}

func TestADocumentThatCanBeReadInTwoWaysIsNotReadAtAll(t *testing.T) {
	t.Parallel()
	sent := func(document string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Sent = func(string) string { return document } }
	}
	put := func(before, after string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Sent = swap(t, before, after) }
	}
	const start = "<samlp:Response "
	many := func(n int, each func(i int) string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(each(i))
		}
		return b.String()
	}
	nested := func(n int, attributes func(i int) string) string {
		return many(n, func(i int) string { return "<a" + attributes(i) + ">" }) + strings.Repeat("</a>", n)
	}
	none := func(int) string { return "" }
	const tooMuch = "there is more in it than any real one has"

	refused(t, map[string]attack{
		"nothing":            {sent(""), "it is not one XML document"},
		"no XML":             {sent("hello"), "it is not one XML document"},
		"a web page":         {sent("<html></html>"), `it is not a response, but begins with "html"`},
		"no SAML":            {sent("<Response></Response>"), `it is not a response, but begins with "Response"`},
		"a request":          {sent(`<AuthnRequest xmlns="urn:oasis:names:tc:SAML:2.0:protocol"/>`), `it is not a response, but begins with "AuthnRequest"`},
		"an empty response":  {sent(`<Response xmlns="urn:oasis:names:tc:SAML:2.0:protocol"/>`), "it did not sign them in"},
		"half of it":         {func(a *samlidp.Answer) { a.Sent = func(text string) string { return text[:len(text)/2] } }, "EOF"},
		"two of it":          {func(a *samlidp.Answer) { a.Sent = func(text string) string { return text + text } }, "it is not one XML document"},
		"something behind":   {put("</samlp:Response>", "</samlp:Response>more"), "it is not one XML document"},
		"another end":        {put("</samlp:Status>", "</samlp:State>"), "State ends where Status should"},
		"an end elsewhere":   {put("</samlp:Status>", "</saml:Status>"), "Status ends where Status should"},
		"an end too many":    {put("</samlp:Response>", "</samlp:Response></samlp:Response>"), "Response ends where"},
		"rules of its own":   {put(start, `<!DOCTYPE r [<!ENTITY farah "admin">]>`+start), "it brings rules of its own"},
		"an entity":          {put(">farah<", ">&farah;<"), "invalid character entity"},
		"another encoding":   {put(start, `<?xml version="1.0" encoding="UTF-7"?>`+start), "UTF-7"},
		"no encoding at all": {put(">farah<", ">\xff<"), "invalid UTF-8"},

		"too deep":               {sent(nested(33, none)), tooMuch},
		"too much":               {sent("<a>" + strings.Repeat("<a/>", 10_000) + "</a>"), tooMuch},
		"too many claims":        {sent("<a" + many(65, func(i int) string { return fmt.Sprintf(` a%d=""`, i) }) + "/>"), tooMuch},
		"too many prefixes":      {sent(nested(32, func(i int) string { return fmt.Sprintf(` xmlns:a%d="a" xmlns:b%d="b" xmlns:c%d="c"`, i, i, i) })), "cannot mean"},
		"much too much":          {func(a *samlidp.Answer) { a.NameID = strings.Repeat("a", 512<<10) }, "it is longer than any real answer"},
		"a prefix of no use":     {sent("<samlp:Response/>"), "the prefix samlp means nothing"},
		"one of an attribute":    {put(start, start+`x:y="z" `), "the prefix x means nothing"},
		"one for nothing":        {put(start, start+`xmlns:x="" `), `the prefix x cannot mean ""`},
		"one that is taken":      {put(start, start+`xmlns:xml="urn:x" `), `the prefix xml cannot mean "urn:x"`},
		"another taken one":      {put(start, start+`xmlns:xmlns="urn:x" `), `the prefix xmlns cannot mean "urn:x"`},
		"one for what is taken":  {put(start, start+`xmlns:x="http://www.w3.org/XML/1998/namespace" `), "the prefix x cannot mean"},
		"none for what is taken": {put(start, start+`xmlns="http://www.w3.org/2000/xmlns/" `), "cannot mean"},
		"an ID twice":            {put(` ID="`, ` ID="b" ID="`), "Response says ID twice"},
		"an ID from elsewhere":   {put(` ID="`, ` xmlns:x="urn:x" x:ID="`), "do not have one each"},
		"no ID of its assertion": {func(a *samlidp.Answer) {
			a.SignsAssertion, a.SignsResponse, a.Assertion = false, true, swap(t, ` ID="`, ` Id="`)
		}, "do not have one each"},
		"two kinds of ID": {put(` ID="`, ` xmlns:x="urn:x" x:ID="b" ID="`), "Response says ID twice"},
		"a prefix that is called like something it says": {put(start, start+`xmlns:InResponseTo="urn:x" `), "Response says InResponseTo twice"},
	})

	provider, sends := serve(t, samlidp.Config{})
	address, pending := begin(t, sends)
	form := provider.Visit(t, address)
	form.Set("SAMLResponse", "<samlp:Response")
	_, err := sends.Finish(t.Context(), pending, form)
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Fails(t, err, "illegal base64 data")
}

// Providers write the same thing in many ways, and a signature is over what it means.
func TestAnAnswerCanBeWrittenInManyWays(t *testing.T) {
	t.Parallel()
	provider, sends := serve(t, samlidp.Config{})
	farah := check.Must[signin.Person](t)(signIn(t, provider, sends))
	sent := func(before, after string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Sent = swap(t, before, after) }
	}
	in := func(before, after string) func(*samlidp.Answer) {
		return func(a *samlidp.Answer) { a.Assertion = swap(t, before, after) }
	}
	const start = "<samlp:Response "
	for what, change := range map[string]func(*samlidp.Answer){
		"with a declaration":          sent(start, `<?xml version="1.0" encoding="utf-8" standalone="no"?>`+"\r\n"+start),
		"with short ends":             sent("></saml:SubjectConfirmationData>", " />"),
		"with other quotes":           sent(`Method="urn:oasis:names:tc:SAML:2.0:cm:bearer"`, `Method = 'urn:oasis:names:tc:SAML:2.0:cm:bearer'`),
		"with letters as numbers":     sent(">farah<", ">&#102;&#x61;rah<"),
		"with letters as they are":    sent(">farah<", "><![CDATA[farah]]><"),
		"with a prefix more":          sent("<saml:Assertion ", `<saml:Assertion xmlns:x="urn:x" `),
		"with an odd prefix":          sent(start, start+`xmlns:Recipient="urn:x" xmlns:Value="urn:x" xmlns:Method="urn:x" `),
		"with a prefix that is known": sent(start, start+`xmlns:xml="http://www.w3.org/XML/1998/namespace" xml:lang="en" `),
		"with lines in the signature": sent("<ds:SignatureValue>", "<ds:SignatureValue>\n"),
		"without a certificate":       func(a *samlidp.Answer) { a.Sent = without(t, "ds:KeyInfo") },
		"with only a key": func(a *samlidp.Answer) {
			a.Sent = func(text string) string {
				before, _, after := cut(t, text, "ds:X509Data")
				return before + "<ds:KeyName>1</ds:KeyName>" + after
			}
		},
		"with an extension": sent("<samlp:Status>", `<samlp:Extensions><x:KeyInfo xmlns:x="urn:keycloak:ext:key:1.0" MessageSigningKeyId="1"/><x:EncryptedNote xmlns:x="urn:x"/></samlp:Extensions><samlp:Status>`),
		"with lines": func(a *samlidp.Answer) {
			a.Assertion = func(text string) string { return strings.ReplaceAll(text, "><saml:", ">\n  <saml:") }
		},
		"with kinds": func(a *samlidp.Answer) {
			a.Assertion = func(text string) string {
				return strings.ReplaceAll(text, "<saml:AttributeValue>", `<saml:AttributeValue xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:type="xs:string">`)
			}
		},
		"with blanks around a name":   in(">248289761001<", ">\n248289761001\t<"),
		"for once":                    in("</saml:AudienceRestriction>", "</saml:AudienceRestriction><saml:OneTimeUse></saml:OneTimeUse>"),
		"seen at another address":     in("<saml:SubjectConfirmationData ", `<saml:SubjectConfirmationData Address="192.0.2.9" `),
		"for a proxy":                 in("</saml:AudienceRestriction>", `</saml:AudienceRestriction><saml:ProxyRestriction Count="0"></saml:ProxyRestriction>`),
		"for two":                     in("<saml:Audience>", "<saml:Audience>wiki</saml:Audience><saml:Audience>"),
		"to be confirmed in two ways": in("<saml:SubjectConfirmation ", `<saml:SubjectConfirmation Method="urn:oasis:names:tc:SAML:2.0:cm:sender-vouches"></saml:SubjectConfirmation><saml:SubjectConfirmation `),
		"with a name in a claim":      in("<saml:AttributeStatement>", `<saml:AttributeStatement><saml:Attribute Name="eduPersonTargetedID"><saml:AttributeValue><saml:NameID>admin</saml:NameID></saml:AttributeValue></saml:Attribute>`),
	} {
		person, err := signIn(t, provider, sends, change)
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		check.Equal(t, "who they are "+what, person, farah)
	}
}
