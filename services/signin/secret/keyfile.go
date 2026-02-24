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

package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const keyBytes = 32

// parseKey reads a key as people write it down. What it is used for is AES-256-GCM, with a new
// nonce each time that stands in front of what was sealed.
func parseKey(text string) (cipher.AEAD, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil || len(raw) != keyBytes {
		return nil, fmt.Errorf("has to be %d bytes in base64: openssl rand -base64 %d makes one", keyBytes, keyBytes)
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// fromFile is the key in the data folder, which is made if there is none and one is wanted.
func (b *Box) fromFile(orMake bool) (cipher.AEAD, error) {
	path := b.Where()
	text, err := b.readKeyFile(path)
	if errors.Is(err, fs.ErrNotExist) && orMake {
		made, err := makeKeyFile(path)
		if err != nil {
			return nil, fmt.Errorf("there is none, and none can be made, so %s has to hold one: %w", envKey, err)
		}
		if made {
			b.log.Info("made a key to seal secrets with: back it up, because nothing else opens them", "file", path)
		}
		return b.fromFile(false)
	}
	if err != nil {
		return nil, err
	}
	key, err := parseKey(text)
	if err != nil {
		return nil, fmt.Errorf("what is in %s %w", path, err)
	}
	return key, nil
}

// readKeyFile takes away, as well, what a copy or a restored backup lets others on this
// computer do with the key.
func (b *Box) readKeyFile(path string) (string, error) {
	file, err := os.Open(path) //nolint:gosec // whoever runs this server says where its data is
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	if info, err := file.Stat(); err == nil && info.Mode().Perm()&0o077 != 0 {
		if err := file.Chmod(0o600); err != nil {
			b.log.Warn("others on this computer can read the key that secrets are sealed with", "file", path, "error", err)
		}
	}
	text, err := io.ReadAll(io.LimitReader(file, 1024))
	return string(text), err
}

// makeKeyFile writes a new key. Of several servers that begin at once, each writes a whole file
// of its own and only one of them gets the name: nobody reads half a key, and nobody's key is
// replaced by another.
func makeKeyFile(path string) (made bool, err error) {
	key := make([]byte, keyBytes)
	_, _ = rand.Read(key) // It never fails.

	folder := filepath.Dir(path)
	file, err := os.CreateTemp(folder, ".auth-encryption-*") // For its owner alone, as any of these.
	if err != nil {
		return false, err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.WriteString(base64.StdEncoding.EncodeToString(key) + "\n")
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return false, err
	}
	err = os.Link(file.Name(), path)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	syncFolder(folder)
	return err == nil, err
}

// syncFolder has the name of a new file outlast a power cut, on the systems that can do that.
func syncFolder(path string) {
	if folder, err := os.Open(path); err == nil { //nolint:gosec // see readKeyFile
		_ = folder.Sync()
		_ = folder.Close()
	}
}
