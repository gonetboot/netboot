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

package oidc

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/gonetboot/netboot/services/signin"
)

// exchange has the issuer give two tokens for the code that a browser came back with: one that
// says who it is, and one to ask more about them with.
func (i *Issuer) exchange(ctx context.Context, oauth oauth2.Config, code, verifier string) (token, access string, err error) {
	// A client secret goes where the standard has it. Some issuers want it with the rest, and
	// some only that, which they say by not taking it.
	places := []oauth2.AuthStyle{oauth2.AuthStyleInHeader, oauth2.AuthStyleInParams}
	if oauth.ClientSecret == "" {
		places = places[1:]
	}
	var refused error
	for _, place := range places {
		oauth.Endpoint.AuthStyle = place
		tokens, err := oauth.Exchange(oidc.ClientContext(ctx, i.client), code, oauth2.VerifierOption(verifier))
		if secretRefused(err) {
			refused = errors.Join(refused, err)
			continue
		}
		if err != nil {
			return "", "", err
		}
		token, _ := tokens.Extra("id_token").(string)
		if token == "" {
			return "", "", errors.New("it sent no ID token")
		}
		return token, tokens.AccessToken, nil
	}
	return "", "", refused
}

func secretRefused(err error) bool {
	said, _ := errors.AsType[*oauth2.RetrieveError](err)
	return said != nil && (said.ErrorCode == "invalid_client" || said.Response.StatusCode == http.StatusUnauthorized)
}

// inHeader is the client secret as it is sent to the issuer in a header, which anybody can read
// it from.
func (i *Issuer) inHeader() string {
	pair := url.QueryEscape(i.oauth.ClientID) + ":" + url.QueryEscape(i.oauth.ClientSecret)
	return base64.StdEncoding.EncodeToString([]byte(pair))
}

// errNoKeys is a token that could not be checked, which is not the fault of whoever signs in.
var errNoKeys = errors.New("it does not give its keys")

// keySet remembers why the keys could not be had. The library says no more than that a
// signature could not be checked.
type keySet struct {
	oidc.KeySet

	missing error
}

func (k *keySet) VerifySignature(ctx context.Context, token string) ([]byte, error) {
	payload, err := k.KeySet.VerifySignature(ctx, token)
	if err != nil && strings.HasPrefix(err.Error(), "fetching keys") {
		k.missing = fmt.Errorf("%w: %w", errNoKeys, err)
	}
	return payload, err
}

// claims are what a token says of somebody.
type claims map[string]any

// verify is what a token says, if it is the issuer's, for this server, from now, and for the
// sign-in that this browser began.
func (d *discovery) verify(ctx context.Context, raw, nonce string) (claims, error) {
	keys := &keySet{KeySet: d.keys}
	config := &oidc.Config{ClientID: d.oauth.ClientID, SupportedSigningAlgs: d.algorithms}
	token, err := oidc.NewVerifier(d.issuer, keys, config).Verify(ctx, raw)
	if keys.missing != nil {
		return nil, keys.missing
	}
	if err != nil {
		return nil, err
	}
	said := claims{}
	if err := token.Claims(&said); err != nil {
		return nil, err
	}
	switch party := said["azp"]; {
	case !same(token.Nonce, nonce):
		return nil, errors.New("the token is for another sign-in")
	case party != nil && party != d.oauth.ClientID:
		return nil, fmt.Errorf("the token was given to %q", party)
	case said.text("sub") == "":
		return nil, errors.New("the token does not say whom it is about")
	}
	return said, nil
}

// has reports whether a claim says anything. That there are no groups is something. The standard
// has an issuer leave out what it does not say, and some write a blank or null instead.
func (c claims) has(name string) bool {
	_, isText := c[name].(string)
	return c[name] != nil && (!isText || c.text(name) != "")
}

// text is a claim that is one, just as it is, or nothing if there is nothing to be seen of it.
func (c claims) text(name string) string {
	text, _ := c[name].(string)
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return text
}

// list is a claim that is a list, or one that would be if it had more than one thing in it.
func (c claims) list(name string) (list []string) {
	if one := c.text(name); one != "" {
		return []string{one}
	}
	all, _ := c[name].([]any)
	for _, one := range all {
		if text, ok := one.(string); ok && text != "" {
			list = append(list, text)
		}
	}
	return list
}

// person is who the claims say somebody is. An email address stands in for a username only if
// the issuer has made sure that it is theirs: otherwise anybody could write down another's.
func (i *Issuer) person(said claims) signin.Person {
	username, email := said.text(i.username), said.text("email")
	proven := ""
	if so := said["email_verified"]; so == true || so == "true" {
		proven = email
	}
	return signin.Person{
		Subject:  said.text("sub"),
		Username: cmp.Or(username, proven, said.text("sub")),
		StandIn:  username == "",
		FullName: said.text("name"),
		Email:    email,
		Groups:   said.list(i.groups),
	}
}
