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
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

// These are out of the paper that says how it is done. Every system agrees with them.
func TestAPasswordIsHashedAsSystemsDoIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		password, salt string
		rounds         int
		want           string
	}{
		{"Hello world!", "saltstring", 5000, "$6$saltstring$svn8UoSVapNtMuq1ukKS4tPQd8iKwSMHWjl/O817G3uBnIFNjnQJuesI68u4OTLiBFdcbYEdFCoEOfaS35inz1"},
		{"Hello world!", "saltstringsaltst", 10000, "$6$rounds=10000$saltstringsaltst$OW1/O6BYHV6BcXZu8QVeXbDWra3Oeqh0sbHbbMCVNSnCM/UrjmM0Dp8vOuZeHBy/YTBmSK6H9qs/y3RnOaw5v."},
		{"a very much longer text to encrypt.  This one even stretches over morethan one line.", "anotherlongsalts", 1400, "$6$rounds=1400$anotherlongsalts$POfYwTEok97VWcjxIiSOjiykti.o/pQs.wPvMxQ6Fm7I6IoYN3CmLs66x9t0oSwbtEW7o7UmJEiDwGqd8p4ur1"},
		{"we have a short salt string but not a short password", "short", 77777, "$6$rounds=77777$short$WuQyW2YR.hBNpjjRhpYD/ifIw05xdfeEyQoMxIXbkvr0gge1a1x3yRULJ5CCaUeOxFmtlcGZelFl5CxtgfiAc0"},
	} {
		check.Equal(t, c.password, sha512Crypt([]byte(c.password), []byte(c.salt), c.rounds), c.want)
	}
}

func TestOnlyTheHashOfAPasswordIsKept(t *testing.T) {
	t.Parallel()
	const password = "correct horse"
	first, why := hash(password)
	check.Equal(t, "what is wrong with it", why, "")
	again, _ := hash(password)
	check.True(t, "two hashes of one password differ", first != again)

	salt := strings.Split(first, "$")[3]
	check.Equal(t, "the hash, made again with its salt", sha512Crypt([]byte(password), []byte(salt), rounds), first)
	kept, why := hash(first)
	check.Equal(t, "a hash stays as it is", kept+why, first)

	for given, want := range map[string]string{
		"$6$":                          "is not a whole one",
		"*":                            "Leave it empty",
		"!!":                           "Leave it empty",
		"a\nword":                      "on one line",
		strings.Repeat("x", longest+1): "255 characters at most",
	} {
		_, why := hash(given)
		check.Contains(t, why, want)
	}
}
