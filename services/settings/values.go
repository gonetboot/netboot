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

package settings

import (
	"log/slog"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/services/logbook"
)

// Values is what the server goes by.
type Values struct {
	// PublicURL is what machines are told to come back to. Without one it is the address that
	// each of them reached this server at.
	PublicURL string

	// TrustedProxies are believed about who they pass a request on for.
	TrustedProxies []netip.Prefix

	// LogLevel is how bad something has to be to be logged, and LogRequests whether requests
	// are at all. What machines do while they boot is logged in any case.
	LogLevel    slog.Level
	LogRequests bool

	// HTTPAddr is a place that machines have for themselves to fetch things over HTTP. Without
	// one they do where the web interface is.
	HTTPAddr string

	// PagesURL is where a browser is sent that comes for a page to where machines have HTTP for
	// themselves. Without one it is told that there are none.
	PagesURL string

	// TFTP is whether that is answered, which the firmware of a machine fetches its first
	// program by. TFTPAddr is where, and nothing is the port that firmware asks on.
	TFTP     bool
	TFTPAddr string

	// DHCP is how that is answered, and DHCPAddr where. A machine that has an address from
	// another server may ask what to boot once more, at DHCPProxyAddr.
	DHCP          DHCPMode
	DHCPAddr      string
	DHCPProxyAddr string

	// ServerIP is the address that machines are told to find this server at. Without one it is
	// for services/networkboot to find out.
	ServerIP netip.Addr

	// BootFrom is who can fetch what machines boot from. Without any, that is everybody.
	BootFrom []netip.Prefix

	// HTTPS is for the pages.
	HTTPS HTTPSValues

	// The ways to sign in with an account from elsewhere, one of each kind.
	Directory DirectoryWay
	OIDC      OIDCWay
	SAML      SAMLWay

	// metrics is the digest of the token that is asked for on /metrics, if one is.
	metrics string
}

// setting is one of them.
type setting struct {
	name string // in the database and in the API

	// read puts a text where it belongs, or says why it cannot be that, in a sentence for the
	// page. Nothing is what it is when nobody has said anything, and can always be read.
	read func(v *Values, text string) error

	// write is the text again, the way everybody would write it.
	write func(v Values) string
}

// Section is the settings of one page.
type Section []setting

// Texts is what they say in some values, each by its name and as it would be written by hand.
func (s Section) Texts(v Values) map[string]string {
	texts := map[string]string{}
	for _, one := range s {
		texts[one.name] = one.write(v)
	}
	return texts
}

// General is how the server is reached and what it writes down.
var General = Section{
	{
		"public_url",
		func(v *Values, text string) (err error) { v.PublicURL, err = readAddress(text); return err },
		func(v Values) string { return v.PublicURL },
	},
	{
		"trusted_proxies",
		func(v *Values, text string) (err error) { v.TrustedProxies, err = readNetworks(text); return err },
		func(v Values) string { return writeNetworks(v.TrustedProxies) },
	},
	{
		"log_level",
		func(v *Values, text string) (err error) { v.LogLevel, err = readLevel(text); return err },
		func(v Values) string { return logbook.LevelName(v.LogLevel) },
	},
	{
		"log_requests",
		func(v *Values, text string) (err error) { v.LogRequests, err = readSwitch(text, true); return err },
		func(v Values) string { return strconv.FormatBool(v.LogRequests) },
	},
}

// all is every setting there is.
var all = slices.Concat(General, NetworkBoot, HTTPS, HTTPSKey, Directory, DirectoryPassword, OIDC, OIDCSecret, SAML, SAMLKey, Section{metricsToken})

// readAddress takes what a web browser would be given to reach this server.
func readAddress(text string) (string, error) {
	text = strings.TrimSuffix(strings.TrimSpace(text), "/")
	if text == "" {
		return "", nil
	}
	at, err := url.Parse(text)
	if err != nil || (at.Scheme != "http" && at.Scheme != "https") || at.Hostname() == "" {
		return "", apierr.Invalid("Write the whole address, such as http://10.20.0.5:8080.")
	}
	if *at != (url.URL{Scheme: at.Scheme, Host: at.Host}) {
		return "", apierr.Invalid("Only the address, with nothing after it.")
	}
	return at.String(), nil
}

// readNetworks takes a list of networks and of single addresses, with commas or spaces
// between them.
func readNetworks(text string) ([]netip.Prefix, error) {
	var networks []netip.Prefix
	for _, item := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		network, err := netip.ParsePrefix(item)
		if address, only := netip.ParseAddr(item); only == nil {
			network, err = netip.PrefixFrom(address.Unmap(), address.Unmap().BitLen()), nil
		}
		if err != nil {
			return nil, apierr.Invalid("%s is neither an address nor a network, such as 10.20.0.2 or 10.20.0.0/16.", item)
		}
		networks = append(networks, network.Masked())
	}
	return networks, nil
}

func writeNetworks(networks []netip.Prefix) string {
	items := make([]string, len(networks))
	for i, network := range networks {
		items[i] = network.String()
		if network.IsSingleIP() {
			items[i] = network.Addr().String()
		}
	}
	return strings.Join(items, ", ")
}

func readLevel(text string) (slog.Level, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return slog.LevelInfo, nil
	}
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		if text == logbook.LevelName(level) {
			return level, nil
		}
	}
	return 0, apierr.Invalid("It is one of debug, info, warn and error.")
}
