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
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/saml"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

func this(t testing.TB) *saml.Server {
	t.Helper()
	return check.Must[*saml.Server](t)(saml.NewServer(here, "", check.Must[saml.Key](t)(key())))
}

func open(t testing.TB, s saml.Settings) *saml.Provider {
	t.Helper()
	return check.Must[*saml.Provider](t)(saml.New(this(t), s, testsupport.Logger()))
}

// serve is a provider that knows this server, and what sends people there.
func serve(t testing.TB, config samlidp.Config) (*samlidp.Provider, *saml.Provider) {
	t.Helper()
	provider := samlidp.Start(t, config)
	provider.Know(t, this(t).Metadata())
	return provider, open(t, saml.Settings{MetadataAddress: provider.URL})
}

func begin(t testing.TB, sends *saml.Provider) (string, saml.Pending) {
	t.Helper()
	address, pending, err := sends.Begin(t.Context())
	check.OK(t, err)
	return address, pending
}

// signIn goes all the way there and back.
func signIn(t testing.TB, provider *samlidp.Provider, sends *saml.Provider, changes ...func(*samlidp.Answer)) (signin.Person, error) {
	t.Helper()
	address, pending := begin(t, sends)
	person, err := sends.Finish(t.Context(), pending, provider.Visit(t, address, changes...))
	if err == nil { // It is another each time, and the same for everybody.
		check.Equal(t, "whose word it is", person.Provider, provider.URL)
		person.Provider = ""
	}
	return person, err
}

func TestSomebodySignsInAtTheirProvider(t *testing.T) {
	t.Parallel()
	provider, sends := serve(t, samlidp.Config{})
	check.Equal(t, "asked before anybody signs in", provider.Asked(), 0)
	farah := signin.Person{
		Subject: "248289761001", Username: "farah", FullName: "Farah Nasser", Email: "farah@example.net",
		Groups: []string{"netboot-operators", "staff"},
	}
	for what, signs := range map[string][2]bool{"the assertion": {true, false}, "the response": {false, true}, "both": {true, true}} {
		person := check.Must[signin.Person](t)(signIn(t, provider, sends, func(a *samlidp.Answer) {
			a.SignsAssertion, a.SignsResponse = signs[0], signs[1]
		}))
		check.Equal(t, "who they are when it signs "+what, person, farah)
	}
	check.Equal(t, "how often it was asked", provider.Asked(), 1)
}

func TestThisServerCanBeCalledSomethingElse(t *testing.T) {
	t.Parallel()
	const odd = `urn:netboot:"<&>'` + "\t1"
	s := check.Must[*saml.Server](t)(saml.NewServer(here+"/a&b", odd, check.Must[saml.Key](t)(key())))
	provider := samlidp.Start(t, samlidp.Config{})
	provider.Know(t, s.Metadata())
	sends := check.Must[*saml.Provider](t)(saml.New(s, saml.Settings{MetadataAddress: provider.URL}, testsupport.Logger()))
	_, err := signIn(t, provider, sends)
	check.OK(t, err)
}

func TestPeopleCanBeSentToAnAddressWithAQuery(t *testing.T) {
	t.Parallel()
	provider, sends := serve(t, samlidp.Config{Query: "?for=netboot&in=C01"})
	_, err := signIn(t, provider, sends)
	check.OK(t, err)
}

func TestEveryBrowserIsSentWithARequestOfItsOwn(t *testing.T) {
	t.Parallel()
	_, sends := serve(t, samlidp.Config{})
	address, one := begin(t, sends)
	check.Equal(t, "what the provider hands back", check.Must[*url.URL](t)(url.Parse(address)).Query().Get("RelayState"), one.State)
	_, another := begin(t, sends)
	seen := map[string]bool{one.State: true, one.Request: true, another.State: true, another.Request: true}
	check.Equal(t, "how many differ", len(seen), 4)
	for each := range seen {
		check.True(t, "nobody guesses it", len(each) >= 26)
	}
}

func TestAnAnswerIsOnlyForTheBrowserThatBegan(t *testing.T) {
	t.Parallel()
	provider, sends := serve(t, samlidp.Config{})
	address, pending := begin(t, sends)
	form := provider.Visit(t, address)
	late := pending
	late.Begun = time.Now().Add(-10*time.Minute - time.Second)
	for what, one := range map[string]struct {
		pending saml.Pending
		state   string
	}{
		"another state":     {pending, "another"},
		"no state":          {pending, ""},
		"nothing was begun": {saml.Pending{Request: pending.Request, Begun: time.Now()}, ""},
		"too late":          {late, pending.State},
	} {
		_, err := sends.Finish(t.Context(), one.pending, url.Values{"SAMLResponse": form["SAMLResponse"], "RelayState": {one.state}})
		if apierr.CodeOf(err) != apierr.CodeBadRequest {
			t.Errorf("%s: %v", what, err)
		}
	}

	// Somebody puts the answer to another into their own sign-in, or theirs into another's.
	_, own := begin(t, sends)
	form.Set("RelayState", own.State)
	_, err := sends.Finish(t.Context(), own, form)
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Fails(t, err, "does not match any of the possible request IDs")
}

func TestAProviderCanSayNo(t *testing.T) {
	t.Parallel()
	provider, sends := serve(t, samlidp.Config{})
	_, err := signIn(t, provider, sends, func(a *samlidp.Answer) {
		a.Status, a.SignsAssertion = "urn:oasis:names:tc:SAML:2.0:status:Responder", false
		a.Response = func(text string) string {
			before, _, after := cut(t, text, "saml:Assertion")
			return swap(t, "</samlp:StatusCode>", `<samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:RequestDenied"></samlp:StatusCode></samlp:StatusCode>`+
				`<samlp:StatusMessage>not&#10;assigned</samlp:StatusMessage>`)(before + after)
		}
	})
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Fails(t, err, " did not sign you in.", "status:Responder", "status:RequestDenied", `not\nassigned`)

	// Only the outer one of its codes says how it went.
	const success = `<samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:Success"></samlp:StatusCode>`
	_, err = signIn(t, provider, sends, func(a *samlidp.Answer) {
		a.Status, a.Sent = "urn:oasis:names:tc:SAML:2.0:status:Responder", swap(t, "</samlp:StatusCode>", success+"</samlp:StatusCode>")
	})
	check.Fails(t, err, " did not sign you in.", "status:Responder", "status:Success")
}

func TestAProviderThatEncryptsIsToldNotTo(t *testing.T) {
	t.Parallel()
	provider, sends := serve(t, samlidp.Config{})
	for _, name := range []string{"Assertion", "NameID", "Attribute"} {
		_, err := signIn(t, provider, sends, func(a *samlidp.Answer) {
			a.SignsAssertion, a.SignsResponse = false, true
			a.Response = func(text string) string {
				before, _, after := cut(t, text, "saml:"+name)
				hidden := "saml:Encrypted" + strings.TrimPrefix(name, "Name")
				return before + "<" + hidden + ` xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion"></` + hidden + ">" + after
			}
		})
		check.Code(t, err, apierr.CodeUnavailable)
		check.Contains(t, apierr.Message(err), "encrypts what it says about you, and this server does not read that.")
	}
}

func TestAProviderThatCannotBeAskedIsNobodysFault(t *testing.T) {
	t.Parallel()
	for what, one := range map[string]struct {
		config samlidp.Config
		says   string
	}{
		"it is something else": {samlidp.Config{Instead: answers(http.StatusNotFound, "")}, "404 Not Found"},
		"it shows a page":      {samlidp.Config{Instead: answers(http.StatusOK, "<html></html>")}, `it begins with "html"`},
		"it says too little":   {samlidp.Config{Says: swap(t, "HTTP-Redirect", "SOAP")}, "it has no address that a browser can be sent to"},
		"it signs nothing":     {samlidp.Config{Says: swap(t, `use="signing"`, `use="encryption"`)}, "it has no certificate to sign with"},
	} {
		_, sends := serve(t, one.config)
		_, _, err := sends.Begin(t.Context())
		if apierr.CodeOf(err) != apierr.CodeUnavailable || !strings.Contains(err.Error(), "read its metadata: ") || !strings.Contains(err.Error(), one.says) {
			t.Errorf("%s: %v", what, err)
		}
	}

	// This server was started again while they were there, and the provider has gone.
	provider, sends := serve(t, samlidp.Config{})
	address, pending := begin(t, sends)
	form := provider.Visit(t, address)
	_, err := open(t, saml.Settings{MetadataAddress: "http://127.0.0.1:1/metadata"}).Finish(t.Context(), pending, form)
	check.Code(t, err, apierr.CodeUnavailable)

	ctx, leave := context.WithCancel(t.Context())
	leave()
	_, _, err = open(t, saml.Settings{MetadataAddress: provider.URL}).Begin(ctx)
	check.True(t, "somebody who leaves says nothing about it", errors.Is(err, context.Canceled))
	check.Equal(t, "the code", apierr.CodeOf(err), apierr.Code(""))
}

// answers has a provider answer something of the test's own instead of its metadata.
func answers(status int, body string) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
		return true
	}
}

func TestAProviderCanChangeItsKey(t *testing.T) {
	t.Parallel()
	provider := samlidp.Start(t, samlidp.Config{})
	provider.Know(t, this(t).Metadata())
	synctest.Test(t, func(t *testing.T) {
		provider.Use(samlidp.NewKey(t, time.Now().AddDate(1, 0, 0)))
		sends := open(t, saml.Settings{MetadataAddress: provider.URL})
		check.Must[signin.Person](t)(signIn(t, provider, sends))

		provider.Use(samlidp.NewKey(t, time.Now().AddDate(1, 0, 0)))
		_, err := signIn(t, provider, sends)
		check.Code(t, err, apierr.CodeUnauthorized)
		check.Equal(t, "it was only just asked", provider.Asked(), 1)

		time.Sleep(5 * time.Minute)
		check.Must[signin.Person](t)(signIn(t, provider, sends))
		check.Equal(t, "how often it was asked", provider.Asked(), 2)

		time.Sleep(5 * time.Minute)
		_, err = signIn(t, provider, sends, func(a *samlidp.Answer) { a.Service = "https://wiki.example.net" })
		check.Fails(t, err, "AudienceRestriction does not contain")
		check.Equal(t, "its key was the right one", provider.Asked(), 2)
	})
}

func TestACertificateThatHasRunOutIsLookedForAgain(t *testing.T) {
	t.Parallel()
	provider := samlidp.Start(t, samlidp.Config{})
	provider.Know(t, this(t).Metadata())
	synctest.Test(t, func(t *testing.T) {
		provider.Use(samlidp.NewKey(t, time.Now().Add(time.Hour)))
		sends := open(t, saml.Settings{MetadataAddress: provider.URL})
		address, pending := begin(t, sends)
		form := provider.Visit(t, address)
		pasted := open(t, saml.Settings{Metadata: provider.Metadata()})

		time.Sleep(2 * time.Hour)
		_, _, err := sends.Begin(t.Context())
		check.Code(t, err, apierr.CodeUnavailable)
		check.Fails(t, err, "its certificate was good until January 1, 2000")
		pending.Begun = time.Now()
		_, err = sends.Finish(t.Context(), pending, form)
		check.Code(t, err, apierr.CodeUnavailable)
		check.Equal(t, "how often it was asked", provider.Asked(), 2)

		provider.Use(samlidp.NewKey(t, time.Now().AddDate(1, 0, 0)))
		time.Sleep(5 * time.Minute)
		check.Must[signin.Person](t)(signIn(t, provider, sends))

		_, _, err = pasted.Begin(t.Context())
		check.Fails(t, err, "its certificate was good until January 1, 2000")
	})
}

func TestMetadataCanBePasted(t *testing.T) {
	t.Parallel()
	provider := samlidp.Start(t, samlidp.Config{})
	provider.Know(t, this(t).Metadata())
	sends := open(t, saml.Settings{Metadata: "\ufeff\n" + provider.Metadata()})
	check.Equal(t, "whose it is", check.Must[signin.Person](t)(signIn(t, provider, sends)).Username, "farah")
	check.Equal(t, "how often it was asked", provider.Asked(), 0)

	_, err := signIn(t, provider, sends, func(a *samlidp.Answer) { a.SignsAssertion = false })
	check.Contains(t, err.Error(), strings.TrimSuffix(strings.TrimPrefix(provider.URL, "http://"), "/metadata")+" does not prove")
}

func TestWhatMakesTheLibraryStopProvesNothing(t *testing.T) {
	t.Parallel()
	check.Fails(t, saml.VerifyWithNothing([]byte("<any/>")), "it could not be read: ")
}

func TestSettingsThatCannotWorkAreSaid(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		settings    saml.Settings
		field, says string
	}{
		{saml.Settings{}, "metadata_address", "metadata is needed, or the address where it is."},
		{saml.Settings{MetadataAddress: "id.example.net/metadata"}, "metadata_address", "begins with https://"},
		{saml.Settings{Metadata: "<html/>"}, "metadata", `This is not the metadata of an identity provider: it begins with "html"`},
		{saml.Settings{Metadata: string(this(t).Metadata())}, "metadata", "The metadata of this server is for the provider, and here goes the provider’s."},
		{saml.Settings{MetadataAddress: "https://id.example.net", Authority: "none"}, "certificate_authority", "not a certificate"},
	} {
		_, err := saml.New(this(t), one.settings, testsupport.Logger())
		check.Field(t, err, one.field, one.says)
	}
}
