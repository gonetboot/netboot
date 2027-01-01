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

package conformance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// server is Netboot as somebody runs it: a program, in a folder of its own.
type server struct {
	url  string
	port string
	dir  string

	process *exec.Cmd
	exited  chan struct{}
	said    output
	client  http.Client

	systems sync.Map // those that it gets, by what they are, each with a way to get it once
}

// program is the server on this computer, which answers TFTP and DHCP to nobody else: a virtual
// machine comes over HTTP, through QEMU's own network, and no other machine is ever to boot from
// a test. The server of a release is tried in the rig, where there is nobody else.
var program = sync.OnceValues(func() (string, error) {
	file := filepath.Join(scratch, "netboot")
	return file, build(file, runtime.GOOS, runtime.GOARCH, "./testsupport/server")
})

// forWindows is what Windows PE is given, which goes into the server when that is compiled.
var forWindows = sync.OnceValue(func() error { return inProject(nil, "make", "winpe") })

// withOnePage has the compiler take a single page for the web interface, whatever has been built
// here. No machine sees any of it, and with it the server would be another one after each change of
// a page.
var withOnePage = sync.OnceValues(func() (string, error) {
	instead := map[string]string{}
	err := filepath.WalkDir(filepath.Join("..", "build", "spa"), func(name string, is fs.DirEntry, err error) error {
		if err != nil || is.IsDir() || is.Name() == ".gitkeep" {
			return err
		}
		name, err = filepath.Abs(name)
		instead[name] = ""
		return err
	})
	at, wrong := filepath.Abs(filepath.Join("..", "build", "spa", "index.html"))
	instead[at] = filepath.Join(scratch, "index.html")
	text, _ := json.Marshal(map[string]any{"Replace": instead})
	file := filepath.Join(scratch, "one-page.json")
	return file, errors.Join(err, wrong, os.WriteFile(instead[at], []byte(aPage), 0o600), os.WriteFile(file, text, 0o600))
})

const aPage = "<!doctype html><title>Netboot</title>"

// build compiles a program for a sort of computer. The one at the top of the project is the server.
func build(file, system, arch, folder string) error {
	page, err := withOnePage()
	if err = errors.Join(err, forWindows()); err != nil {
		return err
	}
	return inProject([]string{"CGO_ENABLED=0", "GOOS=" + system, "GOARCH=" + arch},
		"go", "build", "-tags", "conformance", "-trimpath", "-buildvcs=false", "-overlay", page, "-o", file, folder)
}

func inProject(env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = "..", append(os.Environ(), env...)
	if said, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", cmd, err, said)
	}
	return nil
}

var running struct {
	sync.Mutex
	servers []*server
}

func stopAll() {
	running.Lock()
	defer running.Unlock()
	for _, s := range running.servers {
		s.stop()
	}
}

// start runs a server in a folder, which is a new one or that of a server that has stopped.
func start(dir string) (*server, error) {
	file, err := program()
	if err != nil {
		return nil, err
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	s := &server{
		url: "http://127.0.0.1:" + port, port: port, dir: dir, exited: make(chan struct{}),
		client: http.Client{Jar: jar, Timeout: time.Minute},
	}

	// All that it is told is here, so nothing in the environment of whoever runs this has a say.
	s.process = exec.Command(file)
	s.process.Dir = dir
	s.process.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + os.TempDir(),
		"ADDR=127.0.0.1:" + port, "DATA_DIR=" + filepath.Join(dir, "data"), "DB_NAME=" + filepath.Join(dir, "netboot.db"),
	}
	s.process.Stdout, s.process.Stderr = &s.said, &s.said
	if err := s.process.Start(); err != nil {
		return nil, err
	}
	go func() { _ = s.process.Wait(); close(s.exited) }()
	running.Lock()
	running.servers = append(running.servers, s)
	running.Unlock()

	if err := s.answers(); err != nil {
		return nil, err
	}
	return s, s.signIn()
}

// freePort is one that nothing listens on.
func freePort() (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer func() { _ = listener.Close() }()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	return port, err
}

// answers waits until it does. A Mac looks through a new program before it runs that, which takes a
// while when there is much else to do.
func (s *server) answers() error {
	for range 1800 {
		if res, err := s.client.Get(s.url + "/health"); err == nil {
			_ = res.Body.Close()
			return nil
		}
		select {
		case <-s.exited:
			return fmt.Errorf("the server did not start:\n%s", &s.said)
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("the server does not answer:\n%s", &s.said)
}

func (s *server) signIn() error {
	who := map[string]string{"username": "conformance", "password": "correct horse battery"}
	if err := s.do("POST", "/auth/setup", who, nil); err == nil {
		return nil
	}
	return s.do("POST", "/auth/sign-in", who, nil)
}

// stop has it end as it does when somebody stops it.
func (s *server) stop() {
	_ = s.process.Process.Signal(syscall.SIGTERM)
	select {
	case <-s.exited:
	case <-time.After(20 * time.Second):
		_ = s.process.Process.Kill()
		<-s.exited
	}
}

// do asks the API for something that has to go well, and reads the answer into out.
func (s *server) do(method, path string, in, out any) error {
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, s.url+"/api/v1"+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%s %s: %s: %s", method, path, res.Status, answer)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(answer, out)
}

// send uploads a file as a browser does from a form.
func (s *server) send(path, file string) error {
	from, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	body, into := io.Pipe()
	form := multipart.NewWriter(into)
	go func() {
		part, err := form.CreateFormFile("file", filepath.Base(file))
		if err == nil {
			_, err = io.Copy(part, from)
		}
		_ = into.CloseWithError(errors.Join(err, form.Close()))
	}()
	res, err := s.client.Post(s.url+"/api/v1"+path, form.FormDataContentType(), body)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if answer, _ := io.ReadAll(res.Body); res.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%s: %s: %s", path, res.Status, answer)
	}
	return nil
}

func (s *server) ask(t *testing.T, method, path string, in, out any) {
	t.Helper()
	if err := s.do(method, path, in, out); err != nil {
		t.Fatal(err)
	}
}

// file has something that machines are sent put into a file.
func (s *server) file(path, into string) error {
	res, err := s.client.Get(s.url + path)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", path, res.Status)
	}
	file, err := os.Create(into)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, res.Body)
	return errors.Join(err, file.Close())
}

// system is one that is here, or on its way.
type system struct {
	ID        uint64 `json:"id"`
	State     string `json:"state"`
	Reason    string `json:"reason"`
	BootEntry *struct {
		ID uint64 `json:"id"`
	} `json:"boot_entry"`
}

// bootloaders has it get what machines load before anything else.
func (s *server) bootloaders() error {
	once, _ := s.systems.LoadOrStore("bootloaders", sync.OnceValue(func() error {
		var all struct{ Last *system }
		if err := s.do("POST", "/media/bootloaders", nil, &all); err != nil {
			return err
		}
		_, err := arrived(all.Last, func() (*system, error) {
			err := s.do("GET", "/media/bootloaders", nil, &all)
			return all.Last, err
		})
		return err
	}))
	return once.(func() error)()
}

// fetched has it get an operating system, and says which boot entry came with that. An image is
// one in the folder that the server has them from, and without one it goes to who makes the
// system. All that install a system share it.
func (s *server) fetched(name, version, arch, image string) (uint64, error) {
	once, _ := s.systems.LoadOrStore(name+" "+version+" "+arch, sync.OnceValues(func() (uint64, error) {
		want := map[string]any{"system": name, "version": version, "arch": arch, "source": "mirror"}
		if image != "" {
			want["source"], want["from"] = "server", image
		}
		one, err := s.gets(want)
		if err != nil {
			return 0, fmt.Errorf("%s %s: %w", name, version, err)
		}
		return one.BootEntry.ID, nil
	}))
	return once.(func() (uint64, error))()
}

// isSigned says whether firmware with Secure Boot on starts what a boot entry has. Windows is signed
// by Microsoft itself.
func (s *server) isSigned(t *testing.T, entry uint64) bool {
	t.Helper()
	var has struct{ Method, Shim string }
	s.ask(t, "GET", fmt.Sprintf("/boot-entries/%d", entry), nil, &has)
	return has.Shim != "" || has.Method == "wimboot"
}

// gets has it get a system, and waits until that is here with its boot entry.
func (s *server) gets(want map[string]any) (*system, error) {
	one := &system{}
	if err := s.do("POST", "/media", want, one); err != nil {
		return nil, err
	}
	id := one.ID
	one, err := arrived(one, func() (*system, error) {
		now := &system{}
		return now, s.do("GET", fmt.Sprintf("/media/%d", id), nil, now)
	})
	if err == nil && one.BootEntry == nil {
		err = errors.New("it came without a boot entry")
	}
	return one, err
}

// arrived waits until one is here.
func arrived(one *system, look func() (*system, error)) (*system, error) {
	for by := time.Now().Add(time.Hour); time.Now().Before(by); time.Sleep(time.Second) {
		switch one.State {
		case "ready":
			return one, nil
		case "failed":
			return nil, errors.New(one.Reason)
		}
		now, err := look()
		if err != nil {
			return nil, err
		}
		one = now
	}
	return nil, errors.New("it is not here after an hour")
}

// machine is one of a server, as that says it is.
type machine struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
	NextBoot string `json:"next_boot"`
}

func (s *server) machine(t *testing.T, id uint64) machine {
	t.Helper()
	var now machine
	s.ask(t, "GET", fmt.Sprintf("/machines/%d", id), nil, &now)
	return now
}

// event is something that happened to a machine.
type event struct {
	Kind   string `json:"kind"`
	System string `json:"system"`
	Detail string `json:"detail"`
}

// history is all that happened to a machine, and what came first is first.
func (s *server) history(t *testing.T, id uint64) []event {
	t.Helper()
	var part struct{ Items []event }
	s.ask(t, "GET", fmt.Sprintf("/events?limit=100&machine_id=%d", id), nil, &part)
	slices.Reverse(part.Items)
	return part.Items
}

// kinds is what happened in one line, such as "added to_install booted started finished".
func kinds(events []event) string {
	all := make([]string, len(events))
	for i, e := range events {
		all[i] = e.Kind
	}
	return strings.Join(all, " ")
}
