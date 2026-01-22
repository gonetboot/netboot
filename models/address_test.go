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

package models_test

import (
	"encoding/json"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestAMACIsTheSameHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"52:54:00:4a:10:0b", "52-54-00-4A-10-0B", "5254.004a.100b", "5254004A100B", " 52:54:00:4a:10:0b\n",
	} {
		check.Equal(t, text, check.Must[models.MAC](t)(models.ParseMAC(text)), models.MAC("52:54:00:4a:10:0b"))
	}
	for _, text := range []string{
		"", "52:54:00:4a:10", "52:54:00:4a:10:0g", "web01", "5254004a100", "5254:004a100b", "…5254004a10",
		"02:00:5e:10:00:00:00:01", // One that is longer, of a card that nothing boots from.
	} {
		_, err := models.ParseMAC(text)
		check.Fails(t, err, "six pairs")
	}
}

func TestAnAddressIsTheSameHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"10.20.0.21": "10.20.0.21", " 10.20.0.21 ": "10.20.0.21", "::ffff:10.20.0.21": "10.20.0.21",
		"2001:0DB8:0:0::1": "2001:db8::1",
	} {
		check.Equal(t, text, check.Must[models.IP](t)(models.ParseIP(text)).String(), want)
	}
	for _, text := range []string{"", "10.20.0", "10.20.0.256", "10.20.0.021", "fe80::1%eno1", "web01"} {
		_, err := models.ParseIP(text)
		check.Fails(t, err, "four numbers")
	}
}

func TestAddressesInJSON(t *testing.T) {
	t.Parallel()
	type row struct {
		Own, None models.IP
	}
	text := check.Must[[]byte](t)(json.Marshal(row{Own: check.Must[models.IP](t)(models.ParseIP("10.20.0.21"))}))
	check.Equal(t, "as it is sent", string(text), `{"Own":"10.20.0.21","None":""}`)
	var read row
	check.OK(t, json.Unmarshal(text, &read))
	check.True(t, "none is none again", !read.None.IsValid())
	check.Equal(t, "none in words", read.None.String(), "")
}

func TestWhatADriverCannotHaveRead(t *testing.T) {
	t.Parallel()
	check.Fails(t, new(models.MAC).Scan(7), "int is no text")
	check.Fails(t, new(models.IP).Scan(7), "int is no text")
	check.Fails(t, new(models.IP).Scan("web01"), "web01")
	check.Fails(t, new(models.Subnet).Scan("10.20.0.0"), "10.20.0.0")
}
