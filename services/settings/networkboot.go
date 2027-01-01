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
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
)

// DHCPMode is how machines that ask for an address are answered.
type DHCPMode string

// The modes.
const (
	DHCPOff    DHCPMode = "off"    // not at all: the DHCP server of the network sends machines here
	DHCPProxy  DHCPMode = "proxy"  // it gives out the addresses, and Netboot says what to boot
	DHCPServer DHCPMode = "server" // Netboot does both, where there is no other
)

// NoPort is what is wrong with a number that is no port.
const NoPort = "A port is a number from 1 to 65535."

// NetworkBoot is how a machine finds this server when it asks to boot.
var NetworkBoot = Section{
	{
		"http_addr",
		func(v *Values, text string) (err error) { v.HTTPAddr, err = readListen(text); return err },
		func(v Values) string { return v.HTTPAddr },
	},
	{
		"pages_url",
		func(v *Values, text string) (err error) { v.PagesURL, err = readAddress(text); return err },
		func(v Values) string { return v.PagesURL },
	},
	{
		"tftp_enabled",
		func(v *Values, text string) (err error) { v.TFTP, err = readSwitch(text, true); return err },
		func(v Values) string { return strconv.FormatBool(v.TFTP) },
	},
	{
		"tftp_addr",
		func(v *Values, text string) (err error) { v.TFTPAddr, err = readListen(text); return err },
		func(v Values) string { return v.TFTPAddr },
	},
	{
		"dhcp_mode",
		func(v *Values, text string) (err error) { v.DHCP, err = readMode(text); return err },
		func(v Values) string { return string(v.DHCP) },
	},
	{
		"dhcp_addr",
		func(v *Values, text string) (err error) { v.DHCPAddr, err = readListen4(text); return err },
		func(v Values) string { return v.DHCPAddr },
	},
	{
		"dhcp_proxy_addr",
		func(v *Values, text string) (err error) { v.DHCPProxyAddr, err = readListen4(text); return err },
		func(v Values) string { return v.DHCPProxyAddr },
	},
	{
		"dhcp_server_ip",
		func(v *Values, text string) (err error) { v.ServerIP, err = readOwn(text); return err },
		func(v Values) string { return models.IP{Addr: v.ServerIP}.String() },
	},
	{
		"media_allowed_cidrs",
		func(v *Values, text string) (err error) { v.BootFrom, err = readNetworks(text); return err },
		func(v Values) string { return writeNetworks(v.BootFrom) },
	},
}

// MayBoot reports whether whoever is at an address can fetch what machines boot from.
func (v Values) MayBoot(from netip.Addr) bool {
	from = from.Unmap().WithZone("")
	return len(v.BootFrom) == 0 || slices.ContainsFunc(v.BootFrom, func(n netip.Prefix) bool { return n.Contains(from) })
}

func readSwitch(text string, otherwise bool) (bool, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return otherwise, nil
	}
	on, err := strconv.ParseBool(text)
	if err != nil {
		return false, apierr.Invalid("It is true or false.")
	}
	return on, nil
}

func readMode(text string) (DHCPMode, error) {
	switch mode := DHCPMode(strings.ToLower(strings.TrimSpace(text))); mode {
	case "":
		return DHCPOff, nil
	case DHCPOff, DHCPProxy, DHCPServer:
		return mode, nil
	default:
		return "", apierr.Invalid("It is one of off, proxy and server.")
	}
}

// readListen takes where to listen: a port, with an address of this server in front of it, or
// with none for all of them.
func readListen(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	if !strings.Contains(text, ":") {
		text = ":" + text
	}
	host, port, err := net.SplitHostPort(text)
	number, notNumber := strconv.ParseUint(port, 10, 16)
	if err == nil && host != "" {
		_, err = netip.ParseAddr(host)
	}
	switch {
	case errors.Is(notNumber, strconv.ErrRange):
		return "", apierr.Invalid(NoPort)
	case err != nil, notNumber != nil:
		return "", apierr.Invalid("Write a port, or an address and a port, such as 10.20.0.5:1069.")
	}
	return net.JoinHostPort(host, strconv.FormatUint(number, 10)), nil
}

func readListen4(text string) (string, error) {
	at, err := readListen(text)
	if strings.HasPrefix(at, "[") {
		return "", apierr.Invalid("DHCP is for IPv4 only. Write an address such as 10.20.0.5:1067.")
	}
	return at, err
}

func readOwn(text string) (netip.Addr, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return netip.Addr{}, nil
	}
	addr, err := netip.ParseAddr(text)
	if err != nil || !addr.Is4() || !addr.IsGlobalUnicast() {
		return netip.Addr{}, apierr.Invalid("This is not an address that machines can reach, such as 10.20.0.5.")
	}
	return addr, nil
}
