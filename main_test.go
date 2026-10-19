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
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/testsupport/check"
)

func command(args ...string) (code int, stdout, stderr string) {
	var out, failed bytes.Buffer
	code = run(args, strings.NewReader(""), &out, &failed)
	return code, out.String(), failed.String()
}

func TestWhatTheProgramSaysOfItself(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"--version", "-v", "version"} {
		code, stdout, _ := command(arg)
		check.Equal(t, arg, code, 0)
		check.Contains(t, stdout, "netboot dev (go")
	}
	for _, arg := range []string{"--help", "-h", "help"} {
		code, stdout, _ := command(arg)
		check.Equal(t, arg, code, 0)
		check.Contains(t, stdout, "netboot healthcheck")
	}
	code, stdout, stderr := command("dance")
	check.Equal(t, "a command there is not", code, exitUsage)
	check.Equal(t, "what goes to the output", stdout, "")
	check.Contains(t, stderr, `there is no command "dance"`)
}

// These change the folder and the environment, so they run one after another.

func TestAServerThatCannotStartSaysWhy(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ADDR", "nowhere")
	for _, args := range [][]string{nil, {"healthcheck"}} {
		code, _, stderr := command(args...)
		check.Equal(t, "exit", code, exitFailed)
		check.Contains(t, stderr, `ADDR is "nowhere"`)
	}
	// This computer has no such address, so one that did start would end by itself.
	t.Setenv("ADDR", "192.0.2.1:8080")
	check.OK(t, os.Mkdir("netboot.db", 0o750))
	code, _, stderr := command()
	check.Equal(t, "exit", code, exitFailed)
	check.Contains(t, stderr, "open the database in netboot.db")

	check.OK(t, os.Mkdir(".env", 0o750))
	code, _, stderr = command()
	check.Equal(t, "exit", code, exitFailed)
	check.Contains(t, stderr, "read .env")
}

func TestServeAndHealthcheck(t *testing.T) {
	// Machines ask at port 69, and those on the network of this computer are not ours to answer.
	databaseWith(t, filepath.Join(nowhere(t), "netboot.db"), map[string]string{"tftp_addr": "127.0.0.1:0"})
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	check.OK(t, err)
	addr := listener.Addr().String()
	check.OK(t, listener.Close())
	// The file is what both read, so the check finds the server where the file puts it.
	check.OK(t, os.WriteFile(".env", []byte("ADDR="+addr+"\n"), 0o600))
	t.Setenv("ADDR", "") // so that what the file sets is taken back afterwards
	check.OK(t, os.Unsetenv("ADDR"))

	code, _, stderr := command("healthcheck")
	check.Equal(t, "nobody there", code, exitFailed)
	check.Contains(t, stderr, "refused")

	done := make(chan string, 1)
	go func() {
		code, _, stderr := command()
		done <- strings.Repeat("failed: ", code) + stderr
	}()
	// Both are done in no time, unless the computer has much else to do.
	for by := time.Now().Add(time.Minute); time.Now().Before(by); time.Sleep(20 * time.Millisecond) {
		if code, _, stderr = command("healthcheck"); code == 0 {
			break
		}
	}
	check.Equal(t, "the check of a server that is well: "+stderr, code, 0)

	// As a service manager would stop it.
	process, err := os.FindProcess(os.Getpid())
	check.OK(t, err)
	check.OK(t, process.Signal(os.Interrupt))
	select {
	case failed := <-done:
		check.Equal(t, "how it ended", failed, "")
	case <-time.After(time.Minute):
		t.Fatal("it did not stop")
	}
}

func TestReachable(t *testing.T) {
	t.Parallel()
	for addr, want := range map[string]string{
		":8080": "127.0.0.1:8080", "0.0.0.0:8080": "127.0.0.1:8080", "[::]:8080": "127.0.0.1:8080",
		"10.0.0.5:8080": "10.0.0.5:8080", "[2001:db8::5]:8080": "[2001:db8::5]:8080", "nonsense": "nonsense",
	} {
		check.Equal(t, addr, reachable(addr), want)
	}
}
