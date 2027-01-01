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

// Package oidcissuer is an OpenID Connect issuer for tests. It writes and signs its tokens by
// hand, so that they can be wrong in every way, and so that it does not share the mistakes of
// the library that it is there to test.
package oidcissuer

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Config is what an issuer is like, and who comes to it.
type Config struct {
	ClientID string
	Secret   string // nothing for a public client
	Redirect string // where it sends people back to
	InBody   bool   // whether it takes the secret only with the rest of what is posted
	RSA      bool   // whether it signs with an RSA key, which takes a while to make

	Encrypted bool
	Host      string // what it calls itself in place of 127.0.0.1

	// Claims are what it says of whoever signs in, on top of what every token has.
	Claims map[string]any
	// UserInfo is what it says of them to whoever shows the access token that came with that.
	// Without any it names no address to ask at.
	UserInfo map[string]any

	// Says changes what the issuer says of itself.
	Says func(document map[string]any)
	// Token changes a token before it is signed.
	Token func(header, claims map[string]any)
	// Sign signs in its place.
	Sign func(signed []byte) []byte
	// Instead answers a request in its place, if it says so.
	Instead func(w http.ResponseWriter, r *http.Request) bool
}

// Issuer is one on 127.0.0.1.
type Issuer struct {
	URL string

	config Config
	server *httptest.Server

	mu    sync.Mutex
	key   key
	codes map[string]url.Values // what each was asked for with
	given []string              // access tokens
	asked []string
}

// Start has an issuer answer until the test is over.
func Start(t testing.TB, config Config) *Issuer {
	t.Helper()
	i := &Issuer{config: config, key: newKey(t, config.RSA), codes: map[string]url.Values{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", i.discover)
	mux.HandleFunc("GET /authorize", i.authorize)
	mux.HandleFunc("POST /token", i.token)
	mux.HandleFunc("GET /keys", i.keys)
	mux.HandleFunc("GET /userinfo", i.userinfo)
	i.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i.mu.Lock()
		i.asked = append(i.asked, r.Method+" "+r.URL.Path)
		i.mu.Unlock()
		if config.Instead == nil || !config.Instead(w, r) {
			mux.ServeHTTP(w, r)
		}
	}))
	i.server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	if config.Encrypted {
		i.server.StartTLS()
	} else {
		i.server.Start()
	}
	t.Cleanup(i.server.Close)
	i.URL = strings.Replace(i.server.URL, "127.0.0.1", cmp.Or(config.Host, "127.0.0.1"), 1)
	return i
}

// Authority is the certificate that vouches for the issuer, in PEM.
func (i *Issuer) Authority() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: i.server.Certificate().Raw}))
}

// Asked is what the issuer was asked so far, such as "POST /token".
func (i *Issuer) Asked() []string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return slices.Clone(i.asked)
}

// NewKey has the issuer sign with another key from now on, and forget the one before.
func (i *Issuer) NewKey(t testing.TB) {
	t.Helper()
	i.mu.Lock()
	defer i.mu.Unlock()
	i.key = newKey(t, i.config.RSA)
}

// Visit is a browser that goes where it was sent, and signs in there. It says what it comes
// back with.
func (i *Issuer) Visit(t testing.TB, address string) url.Values {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatalf("go to the issuer: %v", err)
	}
	client := *i.server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	answer, err := client.Do(request)
	if err != nil {
		t.Fatalf("go to the issuer: %v", err)
	}
	defer func() { _ = answer.Body.Close() }()
	back, err := answer.Location()
	if err != nil {
		t.Fatalf("the issuer answers %s and does not send anybody back", answer.Status)
	}
	if to := back.Scheme + "://" + back.Host + back.Path; to != i.config.Redirect {
		t.Fatalf("the issuer sends people back to %s", to)
	}
	return back.Query()
}

func (i *Issuer) discover(w http.ResponseWriter, _ *http.Request) {
	says := map[string]any{
		"issuer":                                i.URL,
		"authorization_endpoint":                i.URL + "/authorize",
		"token_endpoint":                        i.URL + "/token",
		"jwks_uri":                              i.URL + "/keys",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{i.key.algorithm, "HS256"},
	}
	if i.config.UserInfo != nil {
		says["userinfo_endpoint"] = i.URL + "/userinfo"
	}
	if i.config.Says != nil {
		i.config.Says(says)
	}
	answer(w, http.StatusOK, says)
}

func (i *Issuer) keys(w http.ResponseWriter, _ *http.Request) {
	i.mu.Lock()
	defer i.mu.Unlock()
	answer(w, http.StatusOK, map[string]any{"keys": []any{i.key.public}})
}

// authorize is where a page to sign in would be. Whoever comes here is signed in at once.
func (i *Issuer) authorize(w http.ResponseWriter, r *http.Request) {
	asked := r.URL.Query()
	switch {
	case asked.Get("client_id") != i.config.ClientID, asked.Get("redirect_uri") != i.config.Redirect:
		http.Error(w, "this is nobody I know", http.StatusBadRequest)
		return
	case asked.Get("response_type") != "code", asked.Get("code_challenge_method") != "S256", len(asked.Get("code_challenge")) != 43,
		!slices.Contains(strings.Fields(asked.Get("scope")), "openid"):
		http.Error(w, "this is not how to ask", http.StatusBadRequest)
		return
	}
	code := rand.Text()
	i.mu.Lock()
	i.codes[code] = asked
	i.mu.Unlock()
	http.Redirect(w, r, i.config.Redirect+"?"+url.Values{"code": {code}, "state": {asked.Get("state")}}.Encode(), http.StatusFound)
}

func (i *Issuer) token(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, code string) {
		answer(w, status, map[string]any{"error": code, "error_description": "a test refuses this"})
	}
	if !i.knows(r) {
		refuse(http.StatusUnauthorized, "invalid_client")
		return
	}
	i.mu.Lock()
	asked, known := i.codes[r.PostFormValue("code")]
	delete(i.codes, r.PostFormValue("code")) // each is good for one token
	i.mu.Unlock()
	verifier := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !known || r.PostFormValue("grant_type") != "authorization_code" ||
		r.PostFormValue("redirect_uri") != asked.Get("redirect_uri") ||
		base64.RawURLEncoding.EncodeToString(verifier[:]) != asked.Get("code_challenge") {
		refuse(http.StatusBadRequest, "invalid_grant")
		return
	}
	access := rand.Text()
	i.mu.Lock()
	i.given = append(i.given, access)
	i.mu.Unlock()
	tokens := map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 300}
	if token := i.write(asked.Get("nonce")); token != "" {
		tokens["id_token"] = token
	}
	answer(w, http.StatusOK, tokens)
}

// userinfo is only for whoever shows an access token that was given here.
func (i *Issuer) userinfo(w http.ResponseWriter, r *http.Request) {
	access, shown := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	i.mu.Lock()
	given := slices.Contains(i.given, access)
	i.mu.Unlock()
	if !shown || !given {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		http.Error(w, "this is not for you", http.StatusUnauthorized)
		return
	}
	answer(w, http.StatusOK, i.config.UserInfo)
}

// knows reports whether a request shows the client secret where the issuer wants it.
func (i *Issuer) knows(r *http.Request) bool {
	id, secret, inHeader := r.BasicAuth()
	id, _ = url.QueryUnescape(id)
	secret, _ = url.QueryUnescape(secret)
	switch {
	case i.config.Secret == "":
		return !inHeader && r.PostFormValue("client_id") == i.config.ClientID && !r.PostForm.Has("client_secret")
	case i.config.InBody == inHeader:
		return false
	case i.config.InBody:
		id, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	return id == i.config.ClientID && subtle.ConstantTimeCompare([]byte(secret), []byte(i.config.Secret)) == 1
}

// write is a token about whoever signed in, or nothing if the test took all of it away.
func (i *Issuer) write(nonce string) string {
	i.mu.Lock()
	key := i.key
	i.mu.Unlock()
	header := map[string]any{"alg": key.algorithm, "kid": key.public["kid"], "typ": "JWT"}
	claims := map[string]any{
		"iss": i.URL, "aud": i.config.ClientID, "azp": i.config.ClientID, "nonce": nonce,
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	}
	maps.Copy(claims, i.config.Claims)
	if i.config.Token != nil {
		i.config.Token(header, claims)
	}
	if len(claims) == 0 {
		return ""
	}
	signed := part(header) + "." + part(claims)
	signature := i.config.Sign
	if signature == nil {
		signature = key.sign
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature([]byte(signed)))
}

func part(says map[string]any) string {
	raw, _ := json.Marshal(says) // Nothing in there cannot be written.
	return base64.RawURLEncoding.EncodeToString(raw)
}

func answer(w http.ResponseWriter, status int, says map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(says)
}
