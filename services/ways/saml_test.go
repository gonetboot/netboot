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

package ways_test

import (
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/signin/saml"
	"github.com/gonetboot/netboot/services/ways"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/samlidp"
)

const browser = "what only this browser shows"

// provider is one that this server uses, and that knows this server.
func provider(h *here) *samlidp.Provider {
	h.t.Helper()
	at := samlidp.Start(h.t, samlidp.Config{})
	h.save(models.SourceSAML, providerAt(at.URL))
	at.Know(h.t, check.Must[[]byte](h.t)(h.Metadata()))
	return at
}

// sent is somebody whom this server has sent to their provider, with what they come back with.
func sent(h *here, at *samlidp.Provider, changes ...func(*samlidp.Answer)) url.Values {
	h.t.Helper()
	address, err := h.BeginSAML(h.t.Context(), browser, home, wanted)
	check.OK(h.t, err)
	return at.Visit(h.t, address, changes...)
}

func TestSomebodySignsInAtTheirProvider(t *testing.T) {
	h := start(t)
	at := provider(h)
	ticket, back, err := h.AnswerSAML(t.Context(), home, sent(h, at, func(a *samlidp.Answer) {
		a.Attributes[3].Values = []string{"Netboot-Admins"}
	}))
	check.OK(t, err)
	check.Equal(t, "where they wanted to go", back, wanted)
	who, back, err := h.FinishSAML(ticket, browser)
	check.OK(t, err)
	check.Equal(t, "who they are", []any{who.Source, who.Provider, who.Username, who.Role, back}, []any{models.SourceSAML, at.URL, "farah", models.RoleAdmin, wanted})
	check.True(t, "whom the provider means by that", who.Subject != "")
}

func TestAnAnswerIsForOneSignInAndForTheBrowserThatBeganIt(t *testing.T) {
	h := start(t)
	at := provider(h)
	answers := func(form url.Values) (string, error) {
		ticket, _, err := h.AnswerSAML(t.Context(), home, form)
		return ticket, err
	}

	// Somebody who got hold of an answer, or of the address that comes after it.
	form := sent(h, at)
	ticket := check.Must[string](t)(answers(form))
	check.Code(t, second(answers(form)), apierr.CodeBadRequest)
	for _, shows := range []string{"", "what another browser shows", browser + "x", strings.ToUpper(browser)} {
		check.Code(t, third(h.FinishSAML(ticket, shows)), apierr.CodeBadRequest)
		ticket = check.Must[string](t)(answers(sent(h, at)))
	}
	check.OK(t, third(h.FinishSAML(ticket, browser)))
	check.Code(t, third(h.FinishSAML(ticket, browser)), apierr.CodeBadRequest) // It was for one use.
	check.Code(t, third(h.FinishSAML("", browser)), apierr.CodeBadRequest)

	// One whose browser showed nothing when it began is nobody's.
	address, err := h.BeginSAML(t.Context(), "", home, wanted)
	check.OK(t, err)
	ticket = check.Must[string](t)(answers(at.Visit(t, address)))
	check.Code(t, third(h.FinishSAML(ticket, "")), apierr.CodeBadRequest)

	// Two answers, each brought back to the sign-in of the other.
	one, other := sent(h, at), sent(h, at)
	one["RelayState"], other["RelayState"] = other["RelayState"], one["RelayState"]
	check.Code(t, second(answers(one)), apierr.CodeUnauthorized)
	check.Code(t, second(answers(other)), apierr.CodeUnauthorized)

	// One that nobody here has asked for, as some providers send them.
	form = sent(h, at)
	for _, state := range [][]string{nil, {""}, {"/machines"}} {
		form["RelayState"] = state
		check.Code(t, second(answers(form)), apierr.CodeBadRequest)
	}
}

func TestASignInEndsWithTheProviderThatItWasBegunAt(t *testing.T) {
	h := start(t)
	at := provider(h)
	form := sent(h, at)
	h.save(models.SourceSAML, texts{"saml_metadata_url": samlidp.Start(t, samlidp.Config{}).URL})
	_, _, err := h.AnswerSAML(t.Context(), home, form)
	check.Code(t, err, apierr.CodeBadRequest)

	at = provider(h)
	form = sent(h, at)
	h.save(models.SourceSAML, texts{"saml_enabled": "false"})
	_, _, err = h.AnswerSAML(t.Context(), home, form)
	check.Code(t, err, apierr.CodeUnavailable)
	check.Code(t, second(h.Metadata()), apierr.CodeNotFound)
}

func TestAProviderThatDoesNotSignSomebodyInIsHeard(t *testing.T) {
	h := start(t)
	at := provider(h)
	form := sent(h, at)
	form.Set("SAMLResponse", "bm90aGluZw==")
	_, back, err := h.AnswerSAML(t.Context(), home, form)
	check.Code(t, err, apierr.CodeUnauthorized)
	check.Equal(t, "where to start again from", back, wanted)
	h.save(models.SourceSAML, texts{"saml_metadata_url": "http://127.0.0.1:1/metadata"})
	check.Code(t, second(h.BeginSAML(t.Context(), browser, home, wanted)), apierr.CodeUnavailable)
	check.True(t, "it is looked into", h.Way(models.SourceSAML).Asking)
}

func certificate(h *here) saml.Certificate {
	h.t.Helper()
	is := check.Must[*saml.Certificate](h.t)(h.Certificate())
	check.True(h.t, "there is one", is != nil)
	return *is
}

func TestThisServerHasAKeyWithoutAnybodyDealingWithOne(t *testing.T) {
	h := start(t)
	check.True(t, "there is none before", check.Must[*saml.Certificate](t)(h.Certificate()) == nil)
	h.save(models.SourceSAML, providerAt("https://id.example.net/metadata"))
	first := certificate(h)
	check.Equal(t, "whom it is for", first.For, "netboot.example.net")
	h.save(models.SourceSAML, texts{"saml_name": "Work"})
	check.OK(t, h.MakeKey(t.Context(), server, ""))
	check.Equal(t, "it stays the same", certificate(h), first)
	check.Equal(t, "after a restart as well", certificate(h.again("", nil)), first)

	check.Code(t, h.MakeKey(t.Context(), server, "7C:41"), apierr.CodeConflict)
	check.OK(t, h.MakeKey(t.Context(), "no address", first.SHA256))
	then := certificate(h)
	check.True(t, "a new one is another", then.SHA256 != first.SHA256)
	check.Equal(t, "whom it is for then", then.For, "Netboot")
	check.Code(t, h.MakeKey(t.Context(), server, first.SHA256), apierr.CodeConflict) // Somebody else was faster.
	check.Contains(t, string(check.Must[[]byte](t)(h.Metadata())), server+saml.CallbackPath)

	testsupport.FaultsIn(t, h.db).Each(t, func() error { return h.MakeKey(t.Context(), server, certificate(h).SHA256) })
	h.save(models.SourceSAML, texts{"saml_name": "Example ID"})
	check.True(t, "both of it have changed", certificate(h).SHA256 != then.SHA256 && second(h.Metadata()) == nil)
}

func TestAServerThatIsSetUpInItsEnvironmentMakesItsKeyWhenItStarts(t *testing.T) {
	environment := texts{"SAML_ENABLED": "true", "SAML_METADATA_URL": "http://127.0.0.1:1/metadata", "SAML_ROOT_URL": server}
	h := start(t).again("", environment)
	check.Equal(t, "without one", h.Way(models.SourceSAML).State, ways.Failing)
	check.Lacks(t, h.said(), "cannot be used")
	h.run()
	for h.set.Now().SAML.Certificate == "" {
		time.Sleep(time.Millisecond)
	}
	first := certificate(h)
	next := h.again("", environment)
	next.run()
	next.becomes(models.SourceSAML, ways.Failing) // Nobody answers there.
	check.Equal(t, "what it signs with after a restart", certificate(next), first)

	key := check.Must[saml.Key](t)(saml.NewKey("ours"))
	environment["SAML_PRIVATE_KEY"], environment["SAML_CERTIFICATE"] = key.Private, strings.ReplaceAll(key.Certificate, "\n", `\n`)
	given := h.again("", environment)
	check.Equal(t, "or what the environment has", certificate(given).For, "ours")
	check.Field(t, given.MakeKey(t.Context(), server, certificate(given).SHA256), "saml_private_key", "SAML_PRIVATE_KEY says this")
	check.OK(t, second(given.Metadata()))
}

func TestWhatThisServerIsCanBeToldBeforeAnythingIsKnownOfTheProvider(t *testing.T) {
	h := start(t)
	check.Code(t, second(h.Metadata()), apierr.CodeNotFound)
	check.Code(t, second(h.MetadataFor(server, "")), apierr.CodeNotFound)
	check.OK(t, h.MakeKey(t.Context(), server, ""))
	is := string(check.Must[[]byte](t)(h.MetadataFor("https://boot.example.net/", "urn:netboot")))
	check.Contains(t, is, `entityID="urn:netboot"`)
	check.Contains(t, is, `Location="https://boot.example.net/api/v1/sso/saml/callback"`)
	check.Code(t, second(h.Metadata()), apierr.CodeNotFound) // That is for when people sign in with it.
	check.Field(t, second(h.MetadataFor("boot.example.net", "")), "saml_root_url", "https://")
	check.Code(t, second(h.again("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", nil).MetadataFor(server, "")), apierr.CodeUnavailable)
}

func TestAServerThatCannotKeepAKeySaysSoAndStarts(t *testing.T) {
	h := start(t)
	check.OK(t, os.WriteFile(h.folder+"/auth-encryption.key", []byte("this is no key"), 0o600))
	h = h.again("", texts{"SAML_ENABLED": "true", "SAML_METADATA_URL": "http://127.0.0.1:1/metadata", "SAML_ROOT_URL": server})
	h.run()
	for !strings.Contains(h.said(), "could not make the key that this server signs with for SAML") {
		time.Sleep(time.Millisecond)
	}
	check.Code(t, second(h.Metadata()), apierr.CodeUnavailable)
	check.Code(t, second(h.BeginSAML(t.Context(), browser, home, wanted)), apierr.CodeUnavailable)
}
