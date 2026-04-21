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
	"context"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/settings"
)

// secretKind is the setting of a way that is only ever sent to its provider, or to nobody.
type secretKind struct {
	name    string
	section settings.Section // nothing for one that nobody types
	is      func(settings.Values) settings.Secret
	// goes says where it is sent, and is nothing when it is of no use.
	goes func(settings.Values) string
}

// longestSecret is more than any of them has.
const longestSecret = 1000

// label is what a secret is sealed with. It says where that goes, so that one that was typed for
// one address opens for no other: whoever changes the address has to know the secret as well.
func (k secretKind) label(v settings.Values) string { return k.name + " for " + k.goes(v) }

// seal makes a secret unreadable for anywhere but where some settings send it.
func (s *Service) seal(k secretKind, v settings.Values, typed string) (string, error) {
	sealed, err := s.box.Seal(k.label(v), typed)
	if err != nil {
		return "", apierr.Unavailable("Nothing can be encrypted here, so it was not saved. The key for that is meant to be in %s.", s.box.Where()).Because(err)
	}
	return settings.Sealed(sealed), nil
}

// reveal is a secret as it is sent, and nothing where there is none. It fails when it is not for
// where it would go now, or was sealed with a key that this server does not have.
func (s *Service) reveal(k secretKind, v settings.Values) (string, error) {
	known, err := k.is(v).Open(func(sealed string) (string, error) { return s.box.Open(k.label(v), sealed) })
	if err != nil {
		wrong := apierr.Fields{}
		wrong.Add(k.name, "What was saved can’t be used. It was typed for something else than what is here now, or encrypted with another key. Type it again.")
		return "", wrong.Err()
	}
	return known, nil
}

// EncryptedWith is where the key is that saved secrets are sealed with, and whether there is any.
func (s *Service) EncryptedWith() (where string, used bool) {
	v := s.settings.Now()
	for _, k := range kinds {
		used = used || k.secret.is(v).Saved()
	}
	return s.box.Where(), used
}

// Settings is what a way is set up with, each by its name, and by which variable of the
// environment it is said where that is so. Of a secret it only says whether there is one.
func (s *Service) Settings(source models.Source) (texts, fixed map[string]string, secrets map[string]bool) {
	k := kindOf(source)
	texts, fixed = s.settings.Texts(k.section)
	maps.Copy(fixed, s.settings.Fixed(k.secret.section))
	secrets = map[string]bool{}
	if len(k.secret.section) > 0 {
		secrets[k.secret.name] = k.secret.is(s.settings.Now()).There()
	}
	return texts, fixed, secrets
}

// Reached adds to some changes where a provider sends people back to, when nobody has said so
// yet: to this server at the address that whoever sets it up has reached it at. That is what a
// provider is given then, so it has to stay the same from there on.
func (s *Service) Reached(source models.Source, changes map[string]string, address string) map[string]string {
	k := kindOf(source)
	if k.back.name == "" || s.settings.Fixed(k.section)[k.back.name] != "" {
		return changes
	}
	is, typed := changes[k.back.name]
	if !typed {
		is = k.section.Texts(s.settings.Now())[k.back.name]
	}
	if strings.TrimSpace(is) != "" {
		return changes
	}
	changes = maps.Clone(changes)
	if changes == nil {
		changes = map[string]string{}
	}
	changes[k.back.name] = address + k.back.path
	return changes
}

// SentBackTo is the address of this server that a provider sends people back to, such as
// https://netboot.example.net, and nothing where it is one with more to it.
func (s *Service) SentBackTo(source models.Source) string {
	k := kindOf(source)
	at, _ := strings.CutSuffix(strings.TrimSuffix(k.section.Texts(s.settings.Now())[k.back.name], "/"), k.back.path)
	if is, err := url.Parse(at); err != nil || *is != (url.URL{Scheme: is.Scheme, Host: is.Host}) {
		return ""
	}
	return at
}

// Save changes settings of a way, by their names. What is not among them stays as it is, and so
// does its secret for as long as it goes to where it was typed for. An empty one is taken away.
// What this server signs with for SAML nobody has to deal with: it is made together with the
// first of those settings.
func (s *Service) Save(ctx context.Context, source models.Source, changes map[string]string) error {
	k := kindOf(source)
	to, err := s.with(k, changes)
	if err != nil {
		return err
	}
	section, changes := slices.Concat(k.section, k.secret.section), maps.Clone(changes)
	switch {
	case source == models.SourceSAML && !to.after.SAML.Key.There():
		key, err := s.newKey(to.after.SAML.Address)
		if err != nil {
			return err
		}
		section = slices.Concat(section, settings.SAMLKey)
		maps.Copy(changes, key)
	case to.typed != nil && *to.typed != "":
		if changes[k.secret.name], err = s.seal(k.secret, to.after, *to.typed); err != nil {
			return err
		}
	case to.typed == nil && k.secret.goes(to.after) == "" && k.secret.is(to.after).There():
		changes[k.secret.name] = "" // It is of no use to anybody any more.
	}
	return s.settings.Save(ctx, section, changes, s.fits(k))
}

// change is what some changes would come to, before any of them is made.
type change struct {
	after  settings.Values   // with all of them but the secret
	typed  *string           // the secret, if it is among them
	unread map[string]string // what is wrong with those that are none, which stay as they were
	known  string            // the secret as it would be sent, for whoever tries them
}

func (s *Service) with(k kind, changes map[string]string) (to change, err error) {
	changes = maps.Clone(changes)
	if text, is := changes[k.secret.name]; is && len(k.secret.section) > 0 {
		if utf8.RuneCountInString(text) > longestSecret {
			wrong := apierr.Fields{}
			wrong.Add(k.secret.name, "This may have %d characters at most.", longestSecret)
			return to, wrong.Err()
		}
		to.typed = &text
		delete(changes, k.secret.name)
	}
	to.after, err = s.settings.With(k.section, changes)
	if to.unread = apierr.FieldsOf(err); len(to.unread) > 0 {
		err = nil
	}
	return to, err
}

// fits says what would keep a way from working. While it is off, it can be unfinished.
func (s *Service) fits(k kind) func(settings.Values) apierr.Fields {
	return func(v settings.Values) apierr.Fields {
		known, unknown := s.reveal(k.secret, v)
		_, err := k.open(v, known, s.log)
		wrong := apierr.Fields{}
		maps.Copy(wrong, apierr.FieldsOf(err))
		if !k.on(v) {
			texts := k.section.Texts(v)
			maps.DeleteFunc(wrong, func(name, _ string) bool { return texts[name] == "" })
		}
		maps.Copy(wrong, apierr.FieldsOf(unknown))
		if known != "" && k.secret.goes(v) == "" {
			wrong.Add("directory_bind_dn", "The password below needs the account that it belongs to.")
		}
		return wrong
	}
}
