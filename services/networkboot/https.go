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

package networkboot

import (
	"cmp"
	"context"
	"crypto/tls"
	"maps"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/certificate"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/settings"
)

// httpsPlan is the web interface over HTTPS. Plain HTTP goes on where it is, for machines.
type httpsPlan struct {
	addr        string
	certificate string
	key         settings.Secret
}

func (p httpsPlan) open(ctx context.Context, s *Service) (listeners.Service, error) {
	key, err := s.keyOf(p.key)
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair([]byte(p.certificate), []byte(key))
	if err != nil {
		return nil, err
	}
	server := s.o.HTTPS()
	server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	return serve(ctx, server, p.addr, httpsName)
}

// sealedFor is what its key is sealed for, which opens as nothing else.
const sealedFor = "the private key for HTTPS"

func (s *Service) keyOf(key settings.Secret) (string, error) {
	opened, err := key.Open(func(sealed string) (string, error) { return s.o.Box.Open(sealedFor, sealed) })
	if err != nil {
		return "", apierr.Unavailable("Its private key was saved with another encryption key than there is in %s now. Bring the certificate and its key once more.", s.o.Box.Where()).Because(err)
	}
	return opened, nil
}

// Visit is how somebody has come here who changes this.
type Visit struct {
	Host   string // that they have reached this server at, with a port or without
	Secure bool   // over this HTTPS
}

// SaveHTTPS changes how the pages come over HTTPS, and what goes by that. A certificate and its
// key can be brought in one piece or two. Where there is none, or it is taken away, this server
// makes one, for all that it can be reached at.
//
// Browsers can only be sent there by somebody who has come there, and are not any more once it
// is somewhere else. Otherwise a port that no browser gets to would keep everybody out of the
// pages where that could be put right.
func (s *Service) SaveHTTPS(ctx context.Context, changes map[string]string, by Visit) error {
	now := s.o.Settings.Now().HTTPS
	changes = maps.Clone(changes)
	pair, err := s.brought(now, changes)
	if err != nil {
		return err
	}
	delete(changes, certificate.CertificateField)
	delete(changes, certificate.KeyField)
	to, err := s.o.Settings.With(settings.HTTPS, changes, func(now settings.Values) apierr.Fields { return s.wrong(ctx, now) })
	if err != nil {
		return err
	}

	moved := to.HTTPS.On != now.On || cmp.Or(to.HTTPS.Addr, s.o.HTTPSAddr) != cmp.Or(now.Addr, s.o.HTTPSAddr)
	if to.HTTPS.Redirect && !now.Redirect && (moved || !by.Secure) {
		wrong := apierr.Fields{}
		wrong.Add("https_redirect", "Open this page over HTTPS first, and turn it on there. That shows that browsers get there.")
		return wrong.Err()
	}
	if moved && to.HTTPS.Redirect {
		changes["https_redirect"] = "false"
	}

	if pair == nil && to.HTTPS.On && now.Certificate == "" || pair != nil && *pair == (certificate.Pair{}) {
		made, err := certificate.Make(s.names(by.Host))
		if err != nil {
			return err
		}
		pair = &made
	}
	if pair != nil {
		sealed, err := s.o.Box.Seal(sealedFor, pair.Key)
		if err != nil {
			return apierr.Unavailable("Nothing can be encrypted here, so the certificate was not saved. The key for that is meant to be in %s.", s.o.Box.Where()).Because(err)
		}
		changes[certificate.CertificateField], changes[certificate.KeyField] = pair.Certificate, settings.Sealed(sealed)
	}
	return s.o.Settings.Save(ctx, slices.Concat(settings.HTTPS, settings.HTTPSKey), changes)
}

// brought is the certificate and the key that some changes have in them, put in order. It is nil
// where they have none, and empty where the one that there is is taken away. One that is of the
// same key as before can be brought without it.
func (s *Service) brought(now settings.HTTPSValues, changes map[string]string) (*certificate.Pair, error) {
	is, some := changes[certificate.CertificateField]
	key, someKey := changes[certificate.KeyField]
	switch {
	case !some && !someKey:
		return nil, nil
	case strings.TrimSpace(is) == "" && strings.TrimSpace(key) == "":
		return new(certificate.Pair), nil
	case !some:
		is = now.Certificate
	}
	pair, err := certificate.Sort(is, key)
	if err != nil && strings.TrimSpace(key) == "" && now.Key.There() {
		if saved, openErr := s.keyOf(now.Key); openErr == nil {
			if again, sortErr := certificate.Sort(is, saved); sortErr == nil {
				return &again, nil
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return &pair, nil
}

// names is all that somebody can call this server: how they do, its own name, and the addresses
// that others can reach.
func (s *Service) names(host string) []string {
	names := []string{withoutPort(host)}
	if own, err := os.Hostname(); err == nil {
		names = append(names, own)
	}
	for _, addr := range s.o.Own() {
		if addr.IsGlobalUnicast() {
			names = append(names, addr.String())
		}
	}
	return names
}

func withoutPort(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return strings.Trim(host, "[]")
}

// HTTPSAt is where a browser is sent that has come for a page at some host over plain HTTP, such
// as https://netboot.example.net, and nothing where it gets the page as it came.
func (s *Service) HTTPSAt(host string) string {
	is := s.listeners.State(httpsName)
	if !s.o.Settings.Now().HTTPS.Redirect || is.Status != listeners.Listening {
		return ""
	}
	return secured(host, is.Addrs[0].Port())
}

func secured(host string, port uint16) string {
	return "https://" + strings.TrimSuffix(net.JoinHostPort(withoutPort(host), strconv.Itoa(int(port))), ":443")
}

// Certificate is what the one that there is says, and nil for none.
func (s *Service) Certificate() (*certificate.About, error) {
	is := s.o.Settings.Now().HTTPS.Certificate
	if is == "" {
		return nil, nil
	}
	about, err := certificate.Read(is)
	return &about, err
}
