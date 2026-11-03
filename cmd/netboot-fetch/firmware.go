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
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// firmware is what UEFI remembers, by name.
type firmware interface {
	read(name string) ([]byte, error)
	write(name string, value []byte) error
}

// networkFirst has UEFI start this machine again from what it was started from for this install,
// and only after that from what has just been installed. The snippet of this name does the same for
// every other system, and says what it is for.
//
// Windows puts itself first once more when it first starts, and by then it is what the machine was
// started from. So this says which one it is now, and can be told that later.
func networkFirst(uefi firmware, told ...string) (string, error) {
	first, err := numbers(uefi, "BootCurrent")
	if len(told) > 0 {
		var one uint64
		if one, err = strconv.ParseUint(told[0], 16, 16); err == nil {
			_, err = uefi.read("Boot" + nameOf(uint16(one)))
		}
		first = []uint16{uint16(one)}
	}
	if err != nil {
		return "", err
	}
	order, err := numbers(uefi, "BootOrder")
	if err != nil {
		return "", err
	}
	if len(first) != 1 {
		return "", errors.New("UEFI does not say what this machine was started from")
	}
	order = append(first, slices.DeleteFunc(order, func(one uint16) bool { return one == first[0] })...)
	value, err := binary.Append(nil, binary.LittleEndian, order)
	if err != nil {
		return "", err
	}
	return nameOf(first[0]), uefi.write("BootOrder", value)
}

// numbers is what UEFI has as one or more numbers of two bytes, each of something to start from.
func numbers(uefi firmware, name string) ([]uint16, error) {
	value, err := uefi.read(name)
	if err != nil {
		return nil, err
	}
	all := make([]uint16, len(value)/2)
	if _, err := binary.Decode(value, binary.LittleEndian, all); err != nil || len(value)%2 != 0 {
		return nil, fmt.Errorf("%s of UEFI has %d bytes, which makes no sense", name, len(value))
	}
	return all, nil
}

// nameOf is how UEFI writes such a number, as in Boot000A.
func nameOf(one uint16) string { return fmt.Sprintf("%04X", one) }
