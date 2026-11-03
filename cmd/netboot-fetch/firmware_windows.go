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
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// theVariables is what UEFI calls the variables that it goes by itself.
const theVariables = "{8BE4DF61-93CA-11D2-AA0D-00E098032B8C}"

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	getOne   = kernel32.NewProc("GetFirmwareEnvironmentVariableW")
	setOne   = kernel32.NewProc("SetFirmwareEnvironmentVariableW")
)

type nvram struct{}

// ofThisMachine lets this program at them. It may do that already, as Windows PE runs all there is
// as the system itself, but has to say that it wants to.
func ofThisMachine() (firmware, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return nil, err
	}
	defer func() { _ = token.Close() }()
	want := windows.Tokenprivileges{PrivilegeCount: 1}
	want.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeSystemEnvironmentPrivilege"), &want.Privileges[0].Luid); err != nil {
		return nil, err
	}
	return nvram{}, windows.AdjustTokenPrivileges(token, false, &want, 0, nil, nil)
}

func (nvram) read(name string) ([]byte, error) {
	value := make([]byte, 4096)
	called, of := windows.StringToUTF16Ptr(name), windows.StringToUTF16Ptr(theVariables)
	//nolint:gosec // Windows takes addresses, and Go keeps what they are of until it is back.
	length, _, err := getOne.Call(uintptr(unsafe.Pointer(called)), uintptr(unsafe.Pointer(of)), uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)))
	if length == 0 {
		return nil, fmt.Errorf("read %s of UEFI: %w", name, err)
	}
	return value[:length], nil
}

func (nvram) write(name string, value []byte) error {
	called, of := windows.StringToUTF16Ptr(name), windows.StringToUTF16Ptr(theVariables)
	//nolint:gosec // Windows takes addresses, and Go keeps what they are of until it is back.
	ok, _, err := setOne.Call(uintptr(unsafe.Pointer(called)), uintptr(unsafe.Pointer(of)), uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)))
	if ok == 0 {
		return fmt.Errorf("write %s of UEFI: %w", name, err)
	}
	return nil
}
