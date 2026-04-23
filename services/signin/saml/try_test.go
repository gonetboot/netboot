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
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/saml"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

func TestATrialSaysWhatIsInTheMetadata(t *testing.T) {
	t.Parallel()
	until := time.Date(time.Now().Year()+1, time.June, 3, 12, 0, 0, 0, time.UTC)
	provider, sends := serve(t, samlidp.Config{})
	provider.Use(samlidp.NewKey(t, until))
	host := strings.TrimSuffix(strings.TrimPrefix(provider.URL, "http://"), "/metadata")

	trial, found := sends.Try(t.Context())
	check.Equal(t, "the trial", trial, signin.Trial{
		{Name: "metadata", State: signin.Passed, Title: "Read its metadata", Detail: provider.URL},
		{Name: "provider", State: signin.Passed, Title: "Found " + host + "/metadata"},
		{Name: "certificate", State: signin.Passed, Title: "Its certificate is good until " + until.Format("January 2, 2006")},
	})
	check.Equal(t, "what it is called", found.EntityID, provider.URL)
	check.Equal(t, "where people are sent", found.SignIn, "http://"+host+"/sso")
	check.Equal(t, "how many certificates", len(found.Certificates), 1)
	one := found.Certificates[0]
	check.Equal(t, "whom it is for", one.For, "id.example.net")
	check.Equal(t, "until when", one.Until, until)
	check.Equal(t, "from when", one.From, until.AddDate(-2, 0, 0))
	check.Equal(t, "how long its sum is", len(one.SHA256), 32*3-1)

	named := strings.Replace(provider.Metadata(), provider.URL, "urn:id", 1)
	pasted, _ := open(t, saml.Settings{Metadata: named}).Try(t.Context())
	check.Equal(t, "where pasted metadata is from", pasted[0], signin.Step{Name: "metadata", State: signin.Passed, Title: "Read its metadata"})
	check.Equal(t, "a name that is no address", pasted[1].Title, "Found urn:id")
}

func TestATrialSaysWhereItEndedAndWhy(t *testing.T) {
	t.Parallel()
	now := time.Now()
	const start, end = "<ds:X509Data>", "</ds:X509Data>"
	only := func(what string) func(string) string {
		return func(text string) string {
			before, _, after := cut(t, text, "ds:X509Data")
			return before + start + what + end + after
		}
	}
	const (
		wiki   = `<EntityDescriptor entityID="wiki"><SPSSODescriptor/></EntityDescriptor>`
		second = `<EntityDescriptor entityID="id"><IDPSSODescriptor/></EntityDescriptor>`
		none   = "It describes no provider that people can be sent to"
	)
	for what, one := range map[string]struct {
		config samlidp.Config
		ended  int // the step
		title  string
		detail string
	}{
		"it is not there":           {samlidp.Config{Instead: answers(http.StatusNotFound, "")}, 0, "It does not give its metadata", "404 Not Found at HERE"},
		"it is a page":              {samlidp.Config{Instead: answers(http.StatusOK, "<html></html>")}, 0, "It answers with something that is not metadata", `it begins with "html", and metadata with an EntityDescriptor`},
		"it is nothing":             {samlidp.Config{Instead: answers(http.StatusOK, "")}, 0, "It answers with something that is not metadata", "it is not one XML document"},
		"it is of a service":        {samlidp.Config{Says: swap(t, "IDPSSODescriptor", "SPSSODescriptor")}, 0, "It answers with something that is not metadata", "IDPSSODescriptor ends where SPSSODescriptor should"},
		"it is of many":             {samlidp.Config{Says: group(wiki, second)}, 1, none, "it describes 2 identity providers, and only one can be used"},
		"it is of nobody":           {samlidp.Config{Says: func(string) string { return string(this(t).Metadata()) }}, 1, none, "nobody can sign in at what it describes. The metadata of this server is for the provider, and here goes the provider’s"},
		"it has no name":            {samlidp.Config{Says: swap(t, ` entityID="`, ` xmlns:x="urn:x" x:entityID="`)}, 1, none, "it does not say what the provider is called"},
		"it takes no requests":      {samlidp.Config{Says: swap(t, "HTTP-Redirect", "SOAP")}, 1, none, "it has no address that a browser can be sent to with a request (HTTP-Redirect)"},
		"it takes them nowhere":     {samlidp.Config{Says: swap(t, `HTTP-Redirect" Location="http`, `HTTP-Redirect" Location="javascript`)}, 1, none, "it has no address that a browser can be sent to with a request (HTTP-Redirect)"},
		"it takes them too far":     {samlidp.Config{Says: swap(t, `/sso"`, `/sso?`+strings.Repeat("a", 2000)+`"`)}, 1, none, "it has no address that a browser can be sent to with a request (HTTP-Redirect)"},
		"its certificate is cut":    {samlidp.Config{Says: only("<ds:X509Certificate>MIIC</ds:X509Certificate>")}, 1, none, "a certificate in it is not to be read: x509: malformed certificate"},
		"its certificate is spoilt": {samlidp.Config{Says: only("<ds:X509Certificate>M…C</ds:X509Certificate>")}, 1, none, "a certificate in it is not to be read: illegal base64 data at input byte 1"},
		"it has no certificate":     {samlidp.Config{Says: only("")}, 2, "It shows no certificate that can be used", "it has no certificate to sign with"},
		"its certificate is old": {samlidp.Config{Says: only(certificate(t, "old", now.AddDate(-2, 0, 0), time.Date(2000, time.March, 1, 0, 0, 0, 0, time.UTC)))}, 2,
			"It shows no certificate that can be used", "its certificate was good until March 1, 2000"},
		"its certificate is for later": {samlidp.Config{Says: only(certificate(t, "new", time.Date(2100, time.March, 1, 0, 0, 0, 0, time.UTC), time.Date(2101, time.March, 1, 0, 0, 0, 0, time.UTC)))}, 2,
			"It shows no certificate that can be used", "its certificate is good from March 1, 2100 on"},
		"its key is of another kind": {samlidp.Config{Says: only(certificate(t, "curves", now.AddDate(-1, 0, 0), now.AddDate(1, 0, 0)))}, 2,
			"It shows no certificate that can be used", "its key is one for ECDSA, and only what is signed with RSA can be checked"},
	} {
		provider, sends := serve(t, one.config)
		trial, _ := sends.Try(t.Context())
		for i, step := range trial {
			want := map[bool]signin.State{true: signin.Passed, false: signin.NotReached}[i < one.ended]
			if i == one.ended {
				want = signin.Failed
				check.Equal(t, what, step.Title, one.title)
				check.Equal(t, what, step.Detail, strings.ReplaceAll(one.detail, "HERE", provider.URL))
			}
			check.Equal(t, what+": "+step.Name, step.State, want)
		}
	}
}

func TestATrialSaysThatNobodyIsThere(t *testing.T) {
	t.Parallel()
	provider := samlidp.Start(t, samlidp.Config{Encrypted: true})
	host := check.Must[*url.URL](t)(url.Parse(provider.URL)).Host
	trial, _ := open(t, saml.Settings{MetadataAddress: provider.URL}).Try(t.Context())
	check.Contains(t, trial[0].Detail, "x509: ")
	trial[0].Detail = "" // It is worded differently on each system.
	check.Equal(t, "the trial", trial, signin.Trial{
		{Name: "metadata", State: signin.Failed, Title: host + " shows a certificate that is not trusted"},
		{Name: "provider", State: signin.NotReached, Title: "The provider"},
		{Name: "certificate", State: signin.NotReached, Title: "Its certificate"},
	})
	for _, s := range []saml.Settings{{Authority: provider.Authority()}, {Unchecked: true}} {
		s.MetadataAddress = provider.URL
		trial, _ := open(t, s).Try(t.Context())
		check.Equal(t, "how it ends when that is trusted", trial[2].State, signin.Passed)
	}
}

// The one that is good for longest is what counts, since the others can go before it does.
func TestATrialSaysHowLongTheLastCertificateIsGood(t *testing.T) {
	t.Parallel()
	next, old := samlidp.NewKey(t, time.Now().AddDate(2, 0, 0)), samlidp.NewKey(t, time.Now().AddDate(0, 0, -1))
	other := certificate(t, "other", time.Now().AddDate(-1, 0, 0), time.Now().AddDate(3, 0, 0))
	_, sends := serve(t, samlidp.Config{Says: swap(t, "</ds:X509Data>", next.Certificate()+old.Certificate()+other+"</ds:X509Data>")})
	trial, found := sends.Try(t.Context())
	check.Equal(t, "until when", trial[2].Title, "Its certificate is good until "+time.Now().AddDate(2, 0, 0).UTC().Format("January 2, 2006"))
	check.Equal(t, "how many there are", len(found.Certificates), 4)
	check.Equal(t, "whom one without a name is for", found.Certificates[3].For, "O=other")
}
