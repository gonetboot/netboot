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

package disc

import (
	"encoding/binary"
	"unicode/utf16"
)

// WindowsServer is what the install.wim of Windows Server 2025 says that it can install, down
// to what matters. Microsoft gives the two without a desktop the names that the edition has,
// and does not say in them that there is none.
const WindowsServer = `<WIM><TOTALBYTES>5189130240</TOTALBYTES>` +
	`<IMAGE INDEX="1"><WINDOWS><EDITIONID>ServerStandard</EDITIONID><INSTALLATIONTYPE>Server Core</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERSTANDARDCORE</NAME><FLAGS>ServerStandardCore</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Standard</DISPLAYNAME></IMAGE>` +
	`<IMAGE INDEX="2"><WINDOWS><EDITIONID>ServerStandard</EDITIONID><INSTALLATIONTYPE>Server</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERSTANDARD</NAME><FLAGS>ServerStandard</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Standard (Desktop Experience)</DISPLAYNAME></IMAGE>` +
	`<IMAGE INDEX="3"><WINDOWS><EDITIONID>ServerDatacenter</EDITIONID><INSTALLATIONTYPE>Server Core</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERDATACENTERCORE</NAME><FLAGS>ServerDataCenterCore</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Datacenter</DISPLAYNAME></IMAGE>` +
	`<IMAGE INDEX="4"><WINDOWS><EDITIONID>ServerDatacenter</EDITIONID><INSTALLATIONTYPE>Server</INSTALLATIONTYPE></WINDOWS>` +
	`<NAME>Windows Server 2025 SERVERDATACENTER</NAME><FLAGS>ServerDataCenter</FLAGS>` +
	`<DISPLAYNAME>Windows Server 2025 Datacenter (Desktop Experience)</DISPLAYNAME></IMAGE>` +
	`</WIM>`

// WIM is a file of Windows images with nothing in it but what describes them.
func WIM(description string) string {
	text := []byte{0xFF, 0xFE}
	for _, unit := range utf16.Encode([]rune(description)) {
		text = binary.LittleEndian.AppendUint16(text, unit)
	}
	const header = 208
	wim := make([]byte, header, header+len(text))
	copy(wim, "MSWIM\x00\x00\x00")
	binary.LittleEndian.PutUint64(wim[72:], uint64(len(text)))
	wim[79] = 2 // what it is, in the byte after the seven of the size
	binary.LittleEndian.PutUint64(wim[80:], header)
	return string(append(wim, text...))
}
