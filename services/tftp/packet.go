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

package tftp

import (
	"encoding/binary"
	"errors"
	"strings"
)

// The kinds of packet, from RFC 1350 and, for the last, RFC 2347.
const (
	opRead    uint16 = 1
	opWrite   uint16 = 2
	opData    uint16 = 3
	opAck     uint16 = 4
	opError   uint16 = 5
	opOptions uint16 = 6
)

// What a client can be told went wrong, as RFC 1350 numbers it. This server never has to say
// anything else.
const (
	codeOther    uint16 = 0
	codeNotFound uint16 = 1
	codeAccess   uint16 = 2
	codeIllegal  uint16 = 4
)

// request is what a client asks for, as it wrote it.
type request struct {
	name    string
	mode    string
	options []option
}

type option struct{ name, value string }

// option is what the client wants for one of the options, if it said so.
func (r request) option(name string) (value string, asked bool) {
	for _, o := range r.options {
		if strings.EqualFold(o.name, name) {
			return o.value, true
		}
	}
	return "", false
}

var errCutOff = errors.New("the packet ended in the middle of a field")

// readRequest reads a request to read or to write: after two bytes that say which, the name,
// the mode and pairs of options, each with a zero byte behind it. One without its last zero
// byte is refused, because half a name is the name of something else.
func readRequest(packet []byte) (request, error) {
	if len(packet) < 4 || packet[len(packet)-1] != 0 {
		return request{}, errCutOff
	}
	fields := strings.Split(string(packet[2:len(packet)-1]), "\x00")
	if len(fields)%2 != 0 {
		return request{}, errCutOff
	}
	r := request{name: fields[0], mode: fields[1]}
	for i := 2; i < len(fields); i += 2 {
		r.options = append(r.options, option{fields[i], fields[i+1]})
	}
	return r, nil
}

// kind is what sort of packet it is, and none of them for one that is too short to say.
func kind(packet []byte) uint16 {
	if len(packet) < 2 {
		return 0
	}
	return binary.BigEndian.Uint16(packet)
}

// acknowledges reports whether a packet says that a block has arrived. Other kinds have two
// bytes in the same place that could be taken for its number.
func acknowledges(packet []byte, block uint16) bool {
	return kind(packet) == opAck && len(packet) >= 4 && binary.BigEndian.Uint16(packet[2:]) == block
}

// errorPacket tells a client why it does not get what it asked for.
func errorPacket(code uint16, words string) []byte {
	packet := binary.BigEndian.AppendUint16(nil, opError)
	packet = binary.BigEndian.AppendUint16(packet, code)
	return append(append(packet, words...), 0)
}

// optionsPacket confirms the options that a file is sent with.
func optionsPacket(options []option) []byte {
	packet := binary.BigEndian.AppendUint16(nil, opOptions)
	for _, o := range options {
		packet = append(append(packet, o.name...), 0)
		packet = append(append(packet, o.value...), 0)
	}
	return packet
}

// dataHeader is how many bytes of a packet come before the part of the file in it.
const dataHeader = 4

// numberBlock writes what comes before a part of a file.
func numberBlock(packet []byte, block uint16) {
	binary.BigEndian.PutUint16(packet, opData)
	binary.BigEndian.PutUint16(packet[2:], block)
}
