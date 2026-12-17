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

// Package conformance has real machines boot and install from the real server, and people sign in
// to it through the servers that companies have for that.
//
// The other tests look at the answers that Netboot gives. Whether a machine can do anything with
// them, only a machine knows: an installer reads its answer file when half of its work is done,
// and firmware drops what it does not like without a word. So an operating system is supported
// when its install in here goes through.
//
//	install_test.go   whole installs in virtual machines, and what is there afterwards
//	something_test.go what Netboot has no answers for, up to where its installer asks
//	passed_test.go    what has passed, so that only what is new is installed again
//	images_test.go    the images that anybody may have, and where their makers keep them
//	windows_test.go   what is asked of Windows, of which somebody has to have the image
//	firmware_test.go  what firmware makes of DHCP and TFTP, on a network that nobody else is on
//	mirrors_test.go   whether all that is to be fetched is still where the catalogue says
//	signin_test.go    people whose password OpenLDAP, Active Directory or Keycloak has
//	examples_test.go  the proxies that there is an example for in .deploy, in front of the server
//
// They need QEMU, Docker and the internet, and most of them take minutes. So they are only run
// by make conformance. What they can be told is in the environment:
//
//	CONFORMANCE_AGAIN     1 to install what has passed as well, when nothing of it is new
//	CONFORMANCE_EMULATED  1 to have the machines with another CPU than this computer as well,
//	                      which are done in software and take hours
//	CONFORMANCE_ARCH      x86_64 or aarch64, for the installs that can be on either. Without it
//	                      they are on the one that this computer has.
//	CONFORMANCE_IMAGES    a folder of installation images, for the installs that need one
//	CONFORMANCE_FETCH     1 to have those fetched into it that anybody may have
//	CONFORMANCE_KEEP      a folder for what each machine said, which can be read while it runs
//	CONFORMANCE_CMDLINE   more for the kernel of every installer, to see why one stops: with
//	                      log_host=10.0.2.2 log_port=5514 that of Debian says all it does to
//	                      whoever listens for syslog at that port of this computer
package conformance

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
)

// scratch is the folder of this run. All that the tests make is in it, and goes with it.
var scratch string

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	var err error
	if scratch, err = os.MkdirTemp("", "netboot-conformance-"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	defer stopAll()
	return m.Run()
}

// output is what a program says, which can be read while it goes on.
type output struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.String()
}

// last is the end of a long text, without the lines that say nothing.
func last(lines int, text string) string {
	var some []string
	for line := range strings.Lines(strings.ReplaceAll(text, "\r", "\n")) {
		if strings.TrimSpace(line) != "" {
			some = append(some, strings.TrimRight(line, "\n"))
		}
	}
	return strings.Join(some[max(0, len(some)-lines):], "\n")
}

// has fails a test when something is not in a text, and shows the end of that.
func has(t *testing.T, what, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("%s: %q is not in\n%s", what, want, last(40, text))
	}
}
