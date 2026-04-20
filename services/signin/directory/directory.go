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

// Package directory signs people in with the password that they have in an LDAP directory or in
// Active Directory. An account of its own looks for them, and then the directory is asked to
// let them in with what they typed: it says whether a password is right, and nobody else.
package directory

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/signin"
	"github.com/gonetboot/netboot/services/signin/internal/ask"
)

// Settings say where a directory is and what it is like. Only Address and Base have to be
// given. What is wrong with them is said under address, certificate_authority, base,
// bind_password, filter and wait.
type Settings struct {
	Address   string // ldaps://dc.example.net, or ldap:// for one that does not encrypt
	StartTLS  bool   // whether to begin encrypting at an address with ldap://
	Authority string // whoever vouches for its certificate, in PEM
	Unchecked bool   // whether to take any certificate

	// Base is where people are looked for, such as ou=people,dc=example,dc=net.
	Base string
	// BindAccount looks for them. It is empty where anybody may.
	BindAccount, BindPassword string
	// Filter finds a person. Each %s in it is the name that they typed.
	Filter string

	// The attributes to read instead of the usual ones.
	Username, Email, FullName string

	// Wait is how long signing somebody in can take.
	Wait time.Duration
}

const (
	anyName    = "%s"
	usualFind  = "(&(objectClass=person)(|(sAMAccountName=%s)(userPrincipalName=%s)(uid=%s)))"
	usualWait  = 10 * time.Second
	shortest   = 2 * time.Second
	longest    = time.Minute
	longestTry = 1024 // bytes of a name or a password
)

// Directory is one to ask. Nothing is asked of it before somebody signs in.
type Directory struct {
	dial       func(ctx context.Context, network, address string) (net.Conn, error)
	host, port string
	encrypted  bool // from the beginning
	startTLS   bool
	trust      *tls.Config

	base, account, password, filter string
	username, email, fullName       []string
	wait                            time.Duration
}

// New checks settings, without asking the directory.
func New(s Settings) (*Directory, error) {
	wrong := apierr.Fields{}
	address, err := url.Parse(strings.TrimSpace(s.Address))
	if err != nil || (address.Scheme != "ldaps" && address.Scheme != "ldap") || address.Hostname() == "" ||
		address.User != nil || strings.Trim(address.Path, "/") != "" {
		wrong.Add("address", "This has to look like ldaps://dc.example.com.")
		address = &url.URL{}
	}
	d := &Directory{
		dial:      (&net.Dialer{}).DialContext,
		host:      address.Hostname(),
		port:      address.Port(),
		encrypted: address.Scheme == "ldaps",
		startTLS:  s.StartTLS && address.Scheme == "ldap",
		trust:     ask.Trust(wrong, s.Authority, s.Unchecked),
		base:      strings.TrimSpace(s.Base),
		account:   strings.TrimSpace(s.BindAccount),
		password:  s.BindPassword,
		filter:    cmp.Or(strings.TrimSpace(s.Filter), usualFind),
		username:  attributes(s.Username, "sAMAccountName", "uid"),
		email:     attributes(s.Email, "mail"),
		fullName:  attributes(s.FullName, "displayName", "cn"),
		wait:      cmp.Or(s.Wait, usualWait),
	}
	d.trust.ServerName = d.host
	if d.port == "" {
		d.port = "389"
		if d.encrypted {
			d.port = "636"
		}
	}

	if _, err := ldap.ParseDN(d.base); err != nil || d.base == "" {
		wrong.Add("base", "This has to look like ou=people,dc=example,dc=com.")
	}
	if d.account != "" && d.password == "" {
		wrong.Add("bind_password", "The bind account needs its password. Without one, a directory lets it in as nobody.")
	}
	if !strings.Contains(d.filter, anyName) {
		wrong.Add("filter", "Somewhere in this has to be %s, for the name that somebody types.", anyName)
	} else if _, err := ldap.CompileFilter(d.finds("somebody")); err != nil {
		wrong.Add("filter", "This is not a filter that a directory understands: %s.", d.answered(err))
	}
	if d.wait < shortest || d.wait > longest {
		wrong.Add("wait", "This has to be between %.0f and %.0f seconds.", shortest.Seconds(), longest.Seconds())
	}
	return d, wrong.Err()
}

// attributes are the usual ones, unless there is one to take instead.
func attributes(instead string, usual ...string) []string {
	if instead = strings.TrimSpace(instead); instead != "" {
		return []string{instead}
	}
	return usual
}

// finds is the filter for a name. What means something in a filter means nothing in the name,
// so that nobody can type their way to somebody else.
func (d *Directory) finds(name string) string {
	return strings.ReplaceAll(d.filter, anyName, ldap.EscapeFilter(name))
}

// SignIn is whoever has a name and a password in the directory.
func (d *Directory) SignIn(ctx context.Context, name, password string) (signin.Person, error) {
	if err := typed(name, password); err != nil {
		return signin.Person{}, signin.WrongPassword(err)
	}
	return d.withEntry(ctx, name, func(conn *conversation, entry *ldap.Entry, err error) error {
		if err != nil {
			// The directory is asked to let in nobody at all, because with a name that somebody has it
			// is asked once more. Without that, a quicker no would tell who is there.
			_ = conn.bind("cn="+rand.Text()+","+d.base, rand.Text())
			return signin.WrongPassword(err)
		}
		if err := conn.bind(entry.DN, password); err != nil {
			return turnedAway(err, password)
		}
		return nil
	})
}

// Find is whoever has a name in the directory, for somebody else than them.
func (d *Directory) Find(ctx context.Context, name string) (signin.Person, error) {
	nobody := func(err error) error {
		return apierr.NotFound("The directory knows nobody by that name.").Because(err)
	}
	if err := typed(name, "none"); err != nil {
		return signin.Person{}, nobody(err)
	}
	return d.withEntry(ctx, name, func(_ *conversation, _ *ldap.Entry, err error) error {
		if err != nil {
			return nobody(err)
		}
		return nil
	})
}

// withEntry looks for the one person with a name, and has them or errNobody looked at further.
func (d *Directory) withEntry(ctx context.Context, name string, look func(*conversation, *ldap.Entry, error) error) (signin.Person, error) {
	ctx, cancel := context.WithTimeout(ctx, d.wait)
	defer cancel()

	conn, err := d.reach(ctx)
	if err != nil {
		return signin.Person{}, unavailable("reach the directory", err)
	}
	defer conn.end()
	if err := conn.introduce(); err != nil {
		return signin.Person{}, unavailable("sign in with the bind account", ask.Without(err, d.password))
	}
	entry, err := conn.find(name)
	switch {
	case errors.Is(err, errSeveral):
		return signin.Person{}, apierr.Unavailable("The directory knows more than one person by that name.").Because(err)
	case err != nil && !errors.Is(err, errNobody):
		return signin.Person{}, unavailable("look for them", ask.Without(err, name))
	}
	if err := look(conn, entry, err); err != nil {
		return signin.Person{}, err
	}
	return d.person(entry, name), nil
}

// typed refuses what nobody has as a name or a password, before the directory sees it. Without
// a password it would let anybody in as nobody, and call that a success (RFC 4513, 5.1.2). A
// zero byte is where some programs think that a text is over.
func typed(name, password string) error {
	for _, text := range []string{name, password} {
		if text == "" || len(text) > longestTry || strings.ContainsRune(text, 0) {
			return errors.New("the name or the password is empty, or cannot be one")
		}
	}
	return nil
}

// turnedAway is what somebody is told whom the directory did not let in.
func turnedAway(err error, password string) error {
	why := activeDirectory[subCode(err)].toThem
	switch cause := ask.Without(err, password); {
	case !ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials):
		// It is busy, or unwilling, or gone, which is not to say that the password is wrong.
		return unavailable("sign them in", cause)
	case why != "":
		return signin.KeptOut(why, cause)
	default:
		return signin.WrongPassword(cause)
	}
}

func unavailable(what string, err error) error {
	return signin.Unavailable("The directory", fmt.Errorf("%s: %w", what, err))
}
