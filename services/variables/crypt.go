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

package variables

import (
	"bytes"
	"crypto/rand"
	"crypto/sha512"
	"fmt"
	"regexp"
	"strings"
)

// asHash is how the hashes begin that systems know, and whole is one that has all its parts.
var (
	asHash = regexp.MustCompile(`^\$(?:[1567y]|2[abxy]?|gy|md5|sha1)\$`)
	whole  = regexp.MustCompile(`^[^\s:]+\$[^\s:$]+$`)
)

// hash is what is kept of a password. Whoever has made one of it already gives that, and it stays
// as it is. The password itself is kept nowhere, because an answer file goes over the network in
// the clear.
func hash(value string) (kept, why string) {
	switch {
	case asHash.MatchString(value) && whole.MatchString(value):
		return value, ""
	case asHash.MatchString(value):
		return value, "begins like the hash of a password, and is not a whole one."
	case strings.Contains(value, "\n"):
		return value, "is one password, on one line."
	case len(value) > longest:
		return value, fmt.Sprintf("is a password of %d characters at most.", longest)
	case strings.Trim(value, "*!") == "":
		return value, "has nothing but * or ! in it, which stands for no password. Leave it empty instead."
	}
	salt := make([]byte, 0, saltLength)
	for _, b := range random(saltLength) {
		salt = append(salt, digits[b&63])
	}
	return sha512Crypt([]byte(value), salt, rounds), ""
}

func random(length int) []byte {
	all := make([]byte, length)
	_, _ = rand.Read(all) // which never fails
	return all
}

// How a password is hashed: as every system that Netboot installs can read it, down to the oldest,
// and twenty times as often as they do by themselves. Whoever gets hold of an answer file has that
// much more to do for each word that they try. A slow machine takes about half a second for it.
const (
	rounds     = 100_000
	usual      = 5000 // is not said in a hash
	saltLength = 16
	longest    = 255 // is as much as Alpine reads
	digits     = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// sha512Crypt is the hash that begins with $6$ in /etc/shadow, made step by step as
// https://www.akkadia.org/drepper/SHA-crypt.txt has it.
func sha512Crypt(password, salt []byte, rounds int) string {
	other := sum(password, salt, password)
	first := sha512.New()
	first.Write(password)
	first.Write(salt)
	first.Write(as(other, len(password)))
	for n := len(password); n > 0; n >>= 1 {
		if n&1 == 1 {
			first.Write(other)
		} else {
			first.Write(password)
		}
	}
	last := first.Sum(nil)

	p := as(sum(bytes.Repeat(password, len(password))), len(password))
	s := as(sum(bytes.Repeat(salt, 16+int(last[0]))), len(salt))
	for n := range rounds {
		parts := make([][]byte, 0, 4)
		if n%2 == 1 {
			parts = append(parts, p)
		} else {
			parts = append(parts, last)
		}
		if n%3 != 0 {
			parts = append(parts, s)
		}
		if n%7 != 0 {
			parts = append(parts, p)
		}
		if n%2 == 1 {
			parts = append(parts, last)
		} else {
			parts = append(parts, p)
		}
		last = sum(parts...)
	}

	how := ""
	if rounds != usual {
		how = fmt.Sprintf("rounds=%d$", rounds)
	}
	return "$6$" + how + string(salt) + "$" + inDigits(last)
}

func sum(parts ...[]byte) []byte {
	h := sha512.New()
	for _, part := range parts {
		h.Write(part)
	}
	return h.Sum(nil)
}

// as is a sum over and over, for as long as it is to be.
func as(sum []byte, length int) []byte {
	return bytes.Repeat(sum, length/len(sum)+1)[:length]
}

// inDigits writes a sum with six bits to a digit, and its bytes in the order that this has.
func inDigits(sum []byte) string {
	var out strings.Builder
	write := func(a, b, c byte, count int) {
		for v := uint(a)<<16 | uint(b)<<8 | uint(c); count > 0; count-- {
			out.WriteByte(digits[v&63])
			v >>= 6
		}
	}
	for n := range 21 {
		at := [3]int{n, n + 21, n + 42}
		write(sum[at[n%3]], sum[at[(n+1)%3]], sum[at[(n+2)%3]], 4)
	}
	write(0, 0, sum[63], 2)
	return out.String()
}
