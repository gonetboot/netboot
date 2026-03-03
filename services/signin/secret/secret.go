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

// Package secret keeps what this server has to know and nobody has to read again: a bind
// account's password, a client secret, a private key. Those are in the database, and the key
// they are sealed with is not, so that a copy of the database is no way into anything else.
package secret

import (
	"cmp"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
)

// The two places the key can be in.
const (
	envKey  = "AUTH_ENCRYPTION_KEY"
	keyFile = "auth-encryption.key"
)

// Box seals and opens. All that it seals opens with one key.
type Box struct {
	folder string // nothing when the key came from the environment
	log    *slog.Logger

	mu  sync.Mutex
	key cipher.AEAD // nothing until the one in the folder is needed
}

// New takes what AUTH_ENCRYPTION_KEY says. When that is nothing, the key is in a file in the
// data folder, which is not looked at before it is needed.
func New(key, folder string, log *slog.Logger) (*Box, error) {
	if key == "" {
		return &Box{folder: cmp.Or(folder, "."), log: log.With("part", "secret")}, nil
	}
	parsed, err := parseKey(key)
	if err != nil {
		return nil, fmt.Errorf("%s %w", envKey, err)
	}
	return &Box{key: parsed}, nil
}

// Where is where the key is, for whoever has to keep it safe.
func (b *Box) Where() string {
	if b.folder == "" {
		return envKey
	}
	return filepath.Join(b.folder, keyFile)
}

// Seal makes something unreadable to everybody but Open with the same label. The label says
// where it is kept, so that it is of no use anywhere else.
func (b *Box) Seal(label, plain string) (string, error) {
	key, err := b.theKey(true)
	if err != nil {
		return "", err
	}
	sealed := key.Seal(nil, nil, []byte(plain), []byte(label)) //nolint:gosec // it makes a nonce by itself
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}

// Open is what was sealed. The error does not say why it cannot be opened, because that cannot
// be told: with another key, for another label or changed, it all looks the same.
func (b *Box) Open(label, sealed string) (string, error) {
	key, err := b.theKey(false)
	if err != nil {
		return "", err
	}
	raw, err := base64.RawStdEncoding.DecodeString(sealed)
	if err == nil {
		raw, err = key.Open(nil, nil, raw, []byte(label))
	}
	if err != nil {
		return "", errors.New("this was not sealed with the key of " + b.Where() + ", or not for this place, or it has been changed")
	}
	return string(raw), nil
}

// theKey is made when there is something to seal and none yet. To open something a new one is
// no help, and would only hide that the old one is gone.
func (b *Box) theKey(orMake bool) (cipher.AEAD, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.key != nil {
		return b.key, nil
	}
	key, err := b.fromFile(orMake)
	if err != nil {
		return nil, fmt.Errorf("the key that secrets are sealed with: %w", err)
	}
	b.key = key
	return key, nil
}
