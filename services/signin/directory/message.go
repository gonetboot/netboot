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

package directory

import (
	"encoding/binary"
	"errors"
	"io"
	"net"

	"github.com/go-ldap/ldap/v3"
)

// What a directory can say to sign somebody in. The library copies what is in a message once
// for each level that it is nested in, and goes down a thousand of them, so both are limited
// before it sees any. An entry takes six levels, and a thousand groups a quarter of the bytes.
const (
	largest = 512 << 10
	deepest = 10
)

const sequence = 0x30 // what each message begins with

var (
	errNotLDAP = errors.New("what it says is not LDAP")
	errTooLong = errors.New("it says more than there is to say about one person")
)

// messages has a connection hand on what the directory says one whole message at a time.
type messages struct {
	net.Conn

	left    int    // bytes that it can still say
	message []byte // what of the last message has not been read
}

func (m *messages) Read(p []byte) (int, error) {
	if len(m.message) == 0 {
		message, err := readMessage(m.Conn, m.left)
		if err != nil {
			_ = m.Close() // Nothing more can be understood, so nothing more is said either.
			return 0, err
		}
		m.message, m.left = message, m.left-len(message)
	}
	n := copy(p, m.message)
	m.message = m.message[n:]
	return n, nil
}

// readMessage reads one message and not a byte further, where encryption can begin.
func readMessage(from io.Reader, most int) ([]byte, error) {
	message := make([]byte, 2, 512)
	if _, err := io.ReadFull(from, message); err != nil {
		return nil, err
	}
	if message[0] != sequence {
		return nil, errNotLDAP
	}
	message = message[:2+more(message[1])]
	if _, err := io.ReadFull(from, message[2:]); err != nil {
		return nil, err
	}
	length, ok := lengthOf(message[1:])
	if !ok {
		return nil, errNotLDAP
	}
	if length > int64(most-len(message)) {
		return nil, errTooLong
	}
	content, err := io.ReadAll(io.LimitReader(from, length))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) < length {
		return nil, io.ErrUnexpectedEOF
	}
	message = append(message, content...)
	if !readable(message, deepest) {
		return nil, errNotLDAP
	}
	return message, nil
}

// more is how many bytes a length takes besides its first.
func more(first byte) int {
	if first < 0x80 {
		return 0
	}
	return int(first & 0x7f)
}

// lengthOf reads a length, which is written in up to five bytes (RFC 4511, 5.1).
func lengthOf(b []byte) (int64, bool) {
	switch n := more(b[0]); {
	case b[0] < 0x80:
		return int64(b[0]), true
	case n == 0 || n > 4 || n >= len(b):
		return 0, false
	default:
		return int64(binary.BigEndian.Uint32(append(make([]byte, 4-n, 4), b[1:1+n]...))), true
	}
}

// element takes the first element off a message: what kind it is and what is in it.
func element(b []byte) (tag byte, content, rest []byte, ok bool) {
	if len(b) < 2 || b[0]&0x1f == 0x1f { // LDAP needs no tag that is longer than a byte.
		return 0, nil, nil, false
	}
	length, ok := lengthOf(b[1:])
	start := 2 + more(b[1])
	if !ok || length > int64(len(b)-start) {
		return 0, nil, nil, false
	}
	end := start + int(length)
	return b[0], b[start:end], b[end:], true
}

// readable reports whether something is made up of whole elements, none of them deeper down
// than so many levels.
func readable(b []byte, levels int) bool {
	for len(b) > 0 {
		tag, content, rest, ok := element(b)
		if !ok {
			return false
		}
		if made := tag&0x20 != 0; made && (levels == 0 || !readable(content, levels-1)) {
			return false
		}
		b = rest
	}
	return true
}

// startTLS asks a directory to encrypt what is said from here on (RFC 4511, 4.14). What it
// answers is not encrypted yet, so nothing is taken from it but a yes.
func startTLS(conn net.Conn) error {
	if _, err := io.WriteString(conn, "\x30\x1d\x02\x01\x01\x77\x18\x80\x161.3.6.1.4.1.1466.20037"); err != nil {
		return err
	}
	answer, err := readMessage(conn, 4<<10)
	if err != nil {
		return err
	}
	_, answer, _, _ = element(answer)
	_, _, answer, _ = element(answer) // the number of the message
	_, result, _, _ := element(answer)
	_, code, result, ok := element(result)
	if !ok || len(code) != 1 {
		return errNotLDAP
	}
	if code[0] == 0 {
		return nil
	}
	_, _, result, _ = element(result) // a distinguished name
	_, said, _, _ := element(result)
	return &ldap.Error{ResultCode: uint16(code[0]), Err: errors.New(string(said))}
}
