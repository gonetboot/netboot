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
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/go-ldap/ldap/v3"
)

// What can come of looking for somebody.
var (
	errNobody  = errors.New("nobody has that name")
	errSeveral = errors.New("more than one person has that name")
)

// conversation is what is said over one connection. It ends with its context: the library that
// speaks for us knows of none, and would wait for ever.
type conversation struct {
	*Directory

	ctx  context.Context
	ldap *ldap.Conn
}

// reach connects to the directory, and encrypts what is said if the settings want that. The
// connection is closed when the context ends.
func (d *Directory) reach(ctx context.Context) (*conversation, error) {
	conn, err := d.dial(ctx, "tcp", net.JoinHostPort(d.host, d.port))
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { _ = conn.Close() })

	c := &conversation{Directory: d, ctx: ctx}
	if d.startTLS {
		if err := startTLS(conn); err != nil {
			return nil, c.why(fmt.Errorf("begin with TLS: %w", err))
		}
	}
	said := conn
	if d.encrypted || d.startTLS {
		encrypted := tls.Client(conn, d.trust)
		if err := encrypted.HandshakeContext(ctx); err != nil {
			return nil, c.why(err)
		}
		said = encrypted
	}
	c.ldap = ldap.NewConn(&messages{Conn: said, left: largest}, d.encrypted || d.startTLS)
	c.ldap.Start()
	return c, nil
}

// end hangs up without a word: a directory that does not listen any more would keep us waiting.
func (c *conversation) end() { _ = c.ldap.Close() }

// why is what a request failed of. The library only knows that the connection was closed.
func (c *conversation) why(err error) error {
	if err != nil && c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	return err
}

// introduce has the bind account be let in, if there is one.
func (c *conversation) introduce() error {
	if c.account == "" {
		return nil
	}
	return c.bind(c.account, c.password)
}

// bind asks the directory to let somebody in.
func (c *conversation) bind(dn, password string) error {
	return c.why(c.ldap.Bind(dn, password))
}

// find looks for the one person that a name belongs to.
func (c *conversation) find(name string) (*ldap.Entry, error) {
	const most = 2 // One more than there should be, which is enough to see that there are.
	found, err := c.ldap.Search(ldap.NewSearchRequest(c.base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		most, int(c.wait.Seconds()), false, c.finds(name), c.reads(), nil))
	switch {
	case ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded):
		return nil, errSeveral
	case err != nil:
		return nil, c.why(err)
	case len(found.Entries) == 0:
		return nil, errNobody
	case len(found.Entries) > 1:
		return nil, errSeveral
	case strings.TrimSpace(found.Entries[0].DN) == "":
		// As nobody in particular, a directory lets anybody in with any password.
		return nil, errors.New("it does not say who it found")
	}
	return found.Entries[0], nil
}

// reads are the attributes that say who somebody is, none of them twice.
func (c *conversation) reads() []string {
	names := slices.Concat(c.username, c.email, c.fullName, lasting, []string{objectGUID, memberOf})
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return slices.CompactFunc(names, strings.EqualFold)
}
