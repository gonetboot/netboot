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

package listeners

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"syscall"

	"github.com/gonetboot/netboot/apierr"
)

// inUseOnWindows is what Windows says of a port that is taken. Go gives its own number to the
// name that this has everywhere else.
const inUseOnWindows = syscall.Errno(10048)

// why is what whoever runs this server is told of a service that failed.
func why(err error) string {
	if apierr.CodeOf(err) != "" {
		return apierr.Message(err)
	}
	// Anything else can be taken or not allowed as well, such as a folder.
	if opening, ok := errors.AsType[*net.OpError](err); ok && opening.Op == "listen" && opening.Addr != nil {
		host, port, _ := net.SplitHostPort(opening.Addr.String())
		switch {
		case errors.Is(err, syscall.EADDRINUSE), errors.Is(err, inUseOnWindows):
			return fmt.Sprintf("Something else on this server already uses port %s. Stop the other program, or choose another port.", port)
		case errors.Is(err, fs.ErrPermission):
			return fmt.Sprintf("Netboot is not allowed to listen on port %s. Give it the capability CAP_NET_BIND_SERVICE, or run it as root.", port)
		case errors.Is(err, syscall.EADDRNOTAVAIL):
			return fmt.Sprintf("This server does not have the address %s. Choose one that it has, or none to listen on all of them.", host)
		}
	}
	return fmt.Sprintf("It could not start: %v.", err)
}
