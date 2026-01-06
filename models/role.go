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

// Role is what somebody may do. Each may do all that the one before it may, so what is asked
// of one is whether it is at least another.
type Role int

// The roles.
const (
	RoleViewer   Role = 10 // looks at everything, and changes nothing
	RoleOperator Role = 20 // machines, groups, networks and what they boot
	RoleAdmin    Role = 30 // the settings and who can sign in as well
)

var roles = map[Role]string{RoleViewer: "viewer", RoleOperator: "operator", RoleAdmin: "admin"}

func (r Role) String() string { return roles[r] }

// Valid reports whether this is one of the roles.
func (r Role) Valid() bool { return roles[r] != "" }

// AtLeast reports whether this role may do what the other may. What is no role may do
// nothing.
func (r Role) AtLeast(other Role) bool { return r.Valid() && r >= other }

// MarshalText writes a role as its name.
func (r Role) MarshalText() ([]byte, error) { return []byte(r.String()), nil }

// UnmarshalText reads a role by its name. A word that names none is no role, which Valid
// says, so that it can be refused together with whatever else is wrong.
func (r *Role) UnmarshalText(text []byte) error {
	*r = 0
	for role, name := range roles {
		if name == string(text) {
			*r = role
		}
	}
	return nil
}
