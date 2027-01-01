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

//go:build conformance

// Command card has the network card of a virtual machine pass for a real one. What asks for
// something to boot on a real card is a program of its maker. The cards of QEMU have iPXE on them,
// which would be sent its script at once, and the bootloader for a BIOS would never be tried.
//
// QEMU hands it every frame that the machine sends, and takes back what it makes of that, see
// rig.sh. All that it changes is the first conversation with a DHCP server: iPXE says who it is in
// two options, and they are taken out. The next one is that of the iPXE which the machine was sent.
package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"log"
	"net"
	"os"
	"time"
)

func main() {
	from, to := dial(os.Args[1]), dial(os.Args[2])
	var first []byte
	for {
		var size [4]byte
		if _, err := io.ReadFull(from, size[:]); err != nil {
			log.Fatal(err)
		}
		frame := make([]byte, binary.BigEndian.Uint32(size[:]))
		if _, err := io.ReadFull(from, frame); err != nil {
			log.Fatal(err)
		}
		if asks := dhcp(frame); asks != nil {
			number := asks[4:8]
			if first == nil {
				first = bytes.Clone(number)
			}
			if bytes.Equal(number, first) {
				silence(asks[240:])
			}
		}
		if _, err := to.Write(append(size[:], frame...)); err != nil {
			log.Fatal(err)
		}
	}
}

// dial waits for QEMU, which is started after this.
func dial(socket string) net.Conn {
	for {
		if conn, err := net.Dial("unix", socket); err == nil { //nolint:gosec // rig.sh says which
			return conn
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// dhcp is what a frame asks a DHCP server, if it does. It is sent without a checksum, which UDP
// allows, because that would be wrong afterwards.
func dhcp(frame []byte) []byte {
	const ethernet, udp = 14, 8
	if len(frame) < ethernet+20 || binary.BigEndian.Uint16(frame[12:]) != 0x0800 || frame[ethernet+9] != 17 {
		return nil
	}
	datagram := frame[ethernet+int(frame[ethernet]&0xf)*4:]
	if len(datagram) < udp+241 {
		return nil
	}
	if port := binary.BigEndian.Uint16(datagram[2:]); port != 67 && port != 4011 {
		return nil
	}
	datagram[6], datagram[7] = 0, 0
	return datagram[udp:]
}

// silence puts nothing in the place of the options that only iPXE has.
func silence(options []byte) {
	const nothing, class, own, end = 0, 77, 175, 255
	for len(options) > 1 && options[0] != end {
		if options[0] == nothing {
			options = options[1:]
			continue
		}
		size := min(2+int(options[1]), len(options))
		if options[0] == class || options[0] == own {
			clear(options[:size])
		}
		options = options[size:]
	}
}
