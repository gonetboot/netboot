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

package main

import (
	"errors"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

// remembered is a UEFI that has these.
type remembered map[string][]byte

func (r remembered) read(name string) ([]byte, error) {
	if value, has := r[name]; has {
		return value, nil
	}
	return nil, errors.New("read " + name + " of UEFI: there is none")
}

func (r remembered) write(name string, value []byte) error {
	r[name] = value
	return nil
}

func TestWhatAMachineWasStartedFromGoesFirstAgain(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		from, before, after []byte
		first               string
	}{
		"behind Windows":             {[]byte{3, 0}, []byte{0, 0, 1, 0, 3, 0, 2, 0}, []byte{3, 0, 0, 0, 1, 0, 2, 0}, "0003"},
		"with a number of two bytes": {[]byte{0x0A, 0x20}, []byte{3, 0, 0x0A, 0x20}, []byte{0x0A, 0x20, 3, 0}, "200A"},
		"first already":              {[]byte{3, 0}, []byte{3, 0, 0, 0}, []byte{3, 0, 0, 0}, "0003"},
		"nowhere":                    {[]byte{3, 0}, []byte{0, 0}, []byte{3, 0, 0, 0}, "0003"},
	} {
		uefi := remembered{"BootCurrent": c.from, "BootOrder": c.before}
		check.Equal(t, "which it says that is, "+name, check.Must[string](t)(networkFirst(uefi)), c.first)
		check.Equal(t, name, uefi["BootOrder"], c.after)
	}
}

func TestWindowsDoesNotStayFirst(t *testing.T) {
	t.Parallel()
	uefi := remembered{"BootCurrent": {9, 0}, "BootOrder": {9, 0, 3, 0, 1, 0}, "Boot0003": []byte("the network")}
	check.Equal(t, "what is first", check.Must[string](t)(networkFirst(uefi, "0003")), "0003")
	check.Equal(t, "the list", uefi["BootOrder"], []byte{3, 0, 9, 0, 1, 0})
}

func TestAListThatCannotBeReadStaysAsItIs(t *testing.T) {
	t.Parallel()
	for want, c := range map[string]struct {
		uefi remembered
		told []string
	}{
		"read BootCurrent of UEFI":                        {remembered{"BootOrder": {0, 0}}, nil},
		"read BootOrder of UEFI":                          {remembered{"BootCurrent": {3, 0}}, nil},
		"BootOrder of UEFI has 3 bytes":                   {remembered{"BootCurrent": {3, 0}, "BootOrder": {0, 0, 1}}, nil},
		"does not say what this machine was started from": {remembered{"BootCurrent": {}, "BootOrder": {0, 0}}, nil},
		"read Boot0004 of UEFI":                           {remembered{"BootCurrent": {3, 0}, "BootOrder": {3, 0}}, []string{"0004"}},
		"invalid syntax":                                  {remembered{"BootCurrent": {3, 0}, "BootOrder": {3, 0}}, []string{"network"}},
	} {
		before := c.uefi["BootOrder"]
		_, err := networkFirst(c.uefi, c.told...)
		check.Fails(t, err, want)
		check.Equal(t, "the list", c.uefi["BootOrder"], before)
	}
}
