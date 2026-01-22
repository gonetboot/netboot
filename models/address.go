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

package models

import (
	"database/sql/driver"
	"encoding"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// Addresses are kept as text, written one way: the database can then be read by eye, and
// two that are the same are the same text on every engine. One that is not there is kept as
// NULL, of which a unique index takes as many as there are.

// MAC is the address that a network card was made with, such as 52:54:00:4a:10:0b. It is all
// there is to know a machine by before anything is installed on it.
type MAC string

// ParseMAC reads a MAC however it was written: with colons, hyphens or dots, or with nothing
// between.
func ParseMAC(text string) (MAC, error) {
	text = strings.TrimSpace(text)
	if len(text) == 12 && !strings.ContainsAny(text, ":-.") {
		text = text[:4] + "." + text[4:8] + "." + text[8:]
	}
	// The longer addresses that this also reads are of cards that nothing boots from.
	mac, err := net.ParseMAC(text)
	if err != nil || len(mac) != 6 {
		return "", errors.New("a MAC is six pairs of digits and letters from a to f, such as 52:54:00:4a:10:0b")
	}
	return MAC(mac.String()), nil
}

// GormDataType is the kind of column it is kept in.
func (MAC) GormDataType() string { return "string" }

// Value is what is kept of it.
func (m MAC) Value() (driver.Value, error) {
	if m == "" {
		return nil, nil //nolint:nilnil // this is how a driver is given NULL
	}
	return string(m), nil
}

// Scan reads what was kept.
func (m *MAC) Scan(from any) error {
	text, err := textOf(from)
	*m = MAC(text)
	return err
}

// IP is an address of a machine or of what it talks to. The zero one is none.
type IP struct{ netip.Addr }

// ParseIP reads an address.
func ParseIP(text string) (IP, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(text))
	// A zone is a card of the computer that the address was written on.
	if err != nil || addr.Zone() != "" {
		return IP{}, errors.New("an address is four numbers up to 255, such as 10.20.0.21, or one of IPv6")
	}
	return IP{addr.Unmap()}, nil
}

// GormDataType is the kind of column it is kept in.
func (IP) GormDataType() string { return "string" }

// Value is what is kept of it.
func (a IP) Value() (driver.Value, error) {
	if !a.IsValid() {
		return nil, nil //nolint:nilnil // this is how a driver is given NULL
	}
	return a.String(), nil
}

// String is how it is written, and nothing for none.
func (a IP) String() string {
	if !a.IsValid() {
		return ""
	}
	return a.Addr.String()
}

// Scan reads what was kept.
func (a *IP) Scan(from any) error { return scanInto(from, &a.Addr) }

// Subnet is all the addresses of a network, such as 10.20.0.0/24.
type Subnet struct{ netip.Prefix }

// GormDataType is the kind of column it is kept in.
func (Subnet) GormDataType() string { return "string" }

// Value is what is kept of it.
func (s Subnet) Value() (driver.Value, error) { return s.String(), nil }

// Scan reads what was kept.
func (s *Subnet) Scan(from any) error { return scanInto(from, &s.Prefix) }

func scanInto(from any, into encoding.TextUnmarshaler) error {
	text, err := textOf(from)
	if err != nil {
		return err
	}
	return into.UnmarshalText([]byte(text))
}

// textOf is what a driver read, which each of them hands over in its own way.
func textOf(from any) (string, error) {
	switch from := from.(type) {
	case nil:
		return "", nil
	case string:
		return from, nil
	case []byte:
		return string(from), nil
	default:
		return "", fmt.Errorf("%T is no text", from)
	}
}
