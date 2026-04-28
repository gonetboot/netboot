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
	"cmp"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/go-ldap/ldap/v3"

	"github.com/gonetboot/netboot/services/signin"
)

// memberOf has the groups that somebody is in themself. Groups in groups are left out, and so
// is the one that Active Directory puts everybody in, which is mostly Domain Users.
const memberOf = "memberOf"

// What directories know somebody by for good. 389 Directory Server has come to have both of the
// first two, and only the first was there from the beginning. Active Directory has the last,
// which is bytes and not text.
var lasting = []string{"nsUniqueId", "entryUUID"}

const objectGUID = "objectGUID"

// person is who an entry says somebody is.
func (d *Directory) person(entry *ldap.Entry, typed string) signin.Person {
	username := first(entry, d.username)
	return signin.Person{
		Subject:  subject(entry),
		Username: cmp.Or(username, typed),
		StandIn:  username == "",
		FullName: first(entry, d.fullName),
		Email:    first(entry, d.email),
		Groups:   entry.GetEqualFoldAttributeValues(memberOf),
	}
}

// first is the first of some attributes that an entry has. A directory writes their names as it
// likes, and not as they were asked for.
func first(entry *ldap.Entry, names []string) string {
	for _, name := range names {
		if value := entry.GetEqualFoldAttributeValue(name); value != "" {
			return value
		}
	}
	return ""
}

// subject is what stays the same when somebody marries or moves to another department. Their
// distinguished name does not, and is taken only from a directory that has nothing better.
func subject(entry *ldap.Entry) string {
	if id := first(entry, lasting); id != "" {
		return strings.ToLower(id)
	}
	if id := entry.GetEqualFoldRawAttributeValue(objectGUID); len(id) == 16 {
		return fmt.Sprintf("%08x-%04x-%04x-%x-%x", binary.LittleEndian.Uint32(id),
			binary.LittleEndian.Uint16(id[4:]), binary.LittleEndian.Uint16(id[6:]), id[8:10], id[10:])
	}
	if name, err := ldap.ParseDN(entry.DN); err == nil {
		return strings.ToLower(name.String())
	}
	return strings.ToLower(entry.DN)
}
