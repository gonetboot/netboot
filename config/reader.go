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

package config

import (
	"cmp"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// reader reads variables, and keeps what is wrong with each one that cannot be read.
//
// One that is set to nothing counts as not set: that is how a compose file or a Kubernetes
// manifest passes along a value nobody filled in.
type reader struct {
	lookup   func(string) (string, bool)
	problems []string
}

func (r *reader) refuse(name, value, want string) {
	r.problems = append(r.problems, fmt.Sprintf("%s is %q, which is not %s", name, value, want))
}

func (r *reader) text(name string) string {
	value, _ := r.lookup(name)
	return value
}

// word is text where the space around it cannot be meant.
func (r *reader) word(name, otherwise string) string {
	return cmp.Or(strings.TrimSpace(r.text(name)), otherwise)
}

func (r *reader) number(name string, otherwise, least int) int {
	value := r.word(name, "")
	if value == "" {
		return otherwise
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < least {
		r.refuse(name, value, fmt.Sprintf("a number of at least %d", least))
		return otherwise
	}
	return n
}

// oneOf takes one of the choices in any case, the first when nothing is said.
func (r *reader) oneOf(name string, choices ...string) string {
	value := strings.ToLower(r.word(name, choices[0]))
	if !slices.Contains(choices, value) {
		r.refuse(name, value, strings.Join(choices, " or "))
		return choices[0]
	}
	return value
}

func (r *reader) level(name string, otherwise slog.Level) slog.Level {
	value := r.word(name, "")
	if value == "" {
		return otherwise
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		r.refuse(name, value, "debug, info, warn or error")
		return otherwise
	}
	return level
}

// address takes a host and a port. An empty host is every address this machine has.
func (r *reader) address(name, otherwise string) string {
	value := r.word(name, otherwise)
	if _, port, err := net.SplitHostPort(value); err != nil || port == "" {
		r.refuse(name, value, "a host and a port, such as "+otherwise)
		return otherwise
	}
	return value
}

// networks takes a list with commas between, of networks and of single addresses.
func (r *reader) networks(name string) []netip.Prefix {
	var out []netip.Prefix
	for item := range strings.SplitSeq(r.text(name), ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		prefix, err := ParseNetwork(item)
		if err != nil {
			r.refuse(name, item, "an address or a network, such as 10.0.0.0/8")
			continue
		}
		out = append(out, prefix)
	}
	return out
}

// ParseNetwork reads a network, or a single address as the network of only that one.
func ParseNetwork(text string) (netip.Prefix, error) {
	if !strings.Contains(text, "/") {
		addr, err := netip.ParseAddr(text)
		if err != nil {
			return netip.Prefix{}, err
		}
		return netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()), nil
	}
	prefix, err := netip.ParsePrefix(text)
	if err != nil {
		return netip.Prefix{}, err
	}
	return prefix.Masked(), nil
}
