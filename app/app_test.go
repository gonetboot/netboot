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

package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gonetboot/netboot/app"
	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/credential"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// bare is a server that was built with nothing in it.
var bare = app.Built{Interface: fstest.MapFS{}, WindowsPE: fstest.MapFS{}}

func TestHealth(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	type health struct {
		Status, Version, Database string
		Interface                 bool
	}
	answer := server.Client().Get("/health").Is(http.StatusOK)
	got := apptest.Read[health](answer)
	check.Equal(t, "how it is", got, health{Status: "ok", Version: apptest.Version, Database: "ok", Interface: true})

	pool, err := server.DB.DB()
	check.OK(t, err)
	check.OK(t, pool.Close())
	got = apptest.Read[health](server.Client().Get("/health").Is(http.StatusServiceUnavailable))
	check.Equal(t, "without its database", got.Status+" "+got.Database, "degraded unreachable")
}

func TestMetrics(t *testing.T) {
	t.Parallel()
	open := apptest.Start(t)
	open.Client().Get("/api/v1/nothing").Is(http.StatusNotFound)
	open.Client().Get("/health")
	got := string(open.Client().Get("/metrics").Is(http.StatusOK).Body)
	for _, want := range []string{
		`netboot_build_info{goversion="go`, `version="` + apptest.Version + `"} 1`,
		`netboot_http_requests_total{method="GET",route="/health",status="200"} 1`,
		`netboot_http_requests_total{method="GET",route="none",status="404"} 1`,
		`netboot_http_requests_in_flight 1`,
	} {
		check.Contains(t, got, want)
	}

	closed := apptest.StartWith(t, map[string]string{"metrics_token": "sha256:" + credential.Digest("a token")}).Client()
	closed.Get("/metrics").Is(http.StatusUnauthorized)
	closed.With("Authorization", "Bearer another").Get("/metrics").Is(http.StatusUnauthorized)
	closed.With("Authorization", "Bearer a token").Get("/metrics").Is(http.StatusOK)
}

// What is counted once is kept for as long as the server runs, and whoever asks for something can
// make up a method for it, of any length.
func TestMethodsThatThereAreNotAreCountedAsOne(t *testing.T) {
	t.Parallel()
	client := apptest.Start(t).Client()
	for _, method := range []string{"BREW", "get", strings.Repeat("X", 10_000)} {
		client.Do(method, "/health", nil).Is(http.StatusMethodNotAllowed)
	}
	client.Do(http.MethodOptions, "/health", nil).Is(http.StatusMethodNotAllowed)
	got := string(client.Get("/metrics").Is(http.StatusOK).Body)
	check.Contains(t, got, `netboot_http_requests_total{method="other",route="none",status="405"} 3`)
	check.Contains(t, got, `netboot_http_request_duration_seconds_count{method="other",route="none"} 3`)
	check.Contains(t, got, `netboot_http_requests_total{method="OPTIONS",route="none",status="405"} 1`)
	check.Lacks(t, got, "BREW")
}

func TestTheMetricsSayHowTheMachinesAreDoing(t *testing.T) {
	t.Parallel()
	server := apptest.StartWith(t, map[string]string{
		"tftp_addr": "127.0.0.1:0", "dhcp_mode": "server", "dhcp_addr": "192.0.2.1:0", "dhcp_server_ip": "10.20.0.5", "http_addr": "192.0.2.1:0",
	})
	client := server.Client()
	read := func() string { return string(client.Get("/metrics").Is(http.StatusOK).Body) }
	debian, ended := seed.Entry(t, server.DB, "Debian 13"), db.Now()
	seed.Install(t, server.DB, seed.Machine(t, server.DB, "web01"), debian, func(i *models.Install) { i.EndedAt, i.Outcome = &ended, models.OutcomeStopped })
	seed.Install(t, server.DB, seed.Machine(t, server.DB, "web02", func(m *models.Machine) { m.BootEntryID = &debian.ID }), debian)
	got := read()
	for _, want := range []string{
		`netboot_machines{state="nothing"} 1`, `netboot_machines{state="booting"} 1`, `netboot_machines{state="installed"} 0`,
		`netboot_installs_total{outcome="stopped"} 1`, `netboot_installs_total{outcome="finished"} 0`, `netboot_strangers 0`,
	} {
		check.Contains(t, got, want)
	}
	check.Lacks(t, got, "netboot_service_up{") // of what nobody has started

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.App.Run(ctx) }()
	up := []string{`netboot_service_up{service="tftp"} 1`, `netboot_service_up{service="dhcp"} 0`, `netboot_service_up{service="http"} 0`}
	missing := func(one string) bool { return !strings.Contains(got, one) }
	for began := time.Now(); slices.ContainsFunc(up, missing); got = read() {
		check.True(t, "it runs", time.Since(began) < 10*time.Second)
		time.Sleep(time.Millisecond)
	}

	pool, err := server.DB.DB()
	check.OK(t, err)
	check.OK(t, pool.Close())
	got = read()
	check.Contains(t, got, `netboot_service_up{service="tftp"} 1`)
	check.Contains(t, got, `netboot_http_requests_total{`)
	check.Lacks(t, got, "netboot_machines{")
	stop()
	check.OK(t, <-done)
}

func TestEveryAnswerSaysWhatABrowserMayDoWithIt(t *testing.T) {
	t.Parallel()
	client := apptest.Start(t).Client()
	for _, path := range []string{"/health", "/nothing.txt"} {
		header := client.Get(path).Header
		check.Contains(t, header.Get("Content-Security-Policy"), "default-src 'self'")
		check.Equal(t, "guessing what a file is", header.Get("X-Content-Type-Options"), "nosniff")
		check.Equal(t, "being put into another page", header.Get("X-Frame-Options"), "DENY")
		check.Equal(t, "being kept", header.Get("Cache-Control"), "no-store")
		check.True(t, "it has its number", header.Get("X-Request-ID") != "")
	}
}

// Every computer is at 127.0.0.1, so on a network around that there is the one of this test. The
// other is where machines are told that it is, which no computer has to have itself.
func TestNoMachineIsOfferedAnAddressOfTheServer(t *testing.T) {
	t.Parallel()
	server := apptest.StartWith(t, map[string]string{"dhcp_server_ip": "198.51.100.5"})
	viewer := server.As(models.RoleViewer)
	for subnet, own := range map[string]string{"127.0.0.0/24": "127.0.0.1", "198.51.100.0/24": "198.51.100.5"} {
		network := seed.Network(t, server.DB, subnet, subnet)
		free := viewer.Get(fmt.Sprintf("/api/v1/networks/%d/free?count=256", network.ID)).Is(http.StatusOK)
		check.True(t, own+" is not free", !slices.Contains(apptest.Read[response.List[string]](free).Items, own))
	}
}

func TestAWrongMethodIsRefused(t *testing.T) {
	t.Parallel()
	answer := apptest.Start(t).Client().Do(http.MethodPost, "/health", nil).Is(http.StatusMethodNotAllowed)
	check.Contains(t, string(answer.Body), "POST is not something that this address does.")
}

// Whoever has the token of a machine is given its answer file, and the log is read by many.
func TestTheTokenOfAMachineIsNotInTheLog(t *testing.T) {
	t.Parallel()
	const token = "T0KEN"
	var log bytes.Buffer
	gdb := testsupport.OpenDB(t)
	server := check.Must[*app.App](t)(app.New(t.Context(), config.Config{DataDir: t.TempDir()}, bare, gdb, slog.New(slog.NewTextHandler(&log, nil)), &logbook.Book{}))
	seed.Machine(t, gdb, "web01", seed.On("eno1", "52:54:00:4a:10:0b", ""), func(m *models.Machine) { m.Token = token })
	ask := func(method, path string) {
		t.Helper()
		log.Reset()
		server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), method, strings.ReplaceAll(path, ":token", token), http.NoBody))
		check.Lacks(t, log.String(), token)
		path, _, _ = strings.Cut(path, "?")
		check.Contains(t, log.String(), "path="+strings.ReplaceAll(path, ":token", "…")+" ")
	}
	asked := 0
	for _, route := range server.Routes() {
		if strings.Contains(route.Path, ":token") {
			ask(route.Method, route.Path)
			check.Contains(t, log.String(), "machine=web01")
			asked++
		}
	}
	check.True(t, "there are such addresses", asked > 10)
	ask(http.MethodGet, "/autoinstall/:token/what-nobody-serves")
	ask(http.MethodDelete, "/install/:token/done")
	ask(http.MethodGet, "/boot.ipxe?mac=52:54:00:4a:10:0b")
	check.Contains(t, log.String(), "machine=web01")
}

// Somebody who wants to know why a machine did not boot has the log, and not what it would have
// said with other settings.
func TestAMachineThatBootsIsInTheLogOfAServerThatLogsNearlyNothing(t *testing.T) {
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	seed.Settings(t, gdb, map[string]string{"log_level": "error", "log_requests": "false"})
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: &book.Level})))
	server := check.Must[*app.App](t)(app.New(t.Context(), config.Config{DataDir: t.TempDir()}, bare, gdb, log, book))
	ask := func(path string) {
		t.Helper()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
		request.Header.Set("User-Agent", "iPXE/2.0.0")
		server.ServeHTTP(httptest.NewRecorder(), request)
	}
	for _, path := range []string{"/machines", "/api/v1/machines", "/api/nothing", "/health", "/boot.ipxe?mac=52:54:00:4a:10:0b", "/media/debian/linux"} {
		ask(path)
	}
	lines, bad := book.Lines(logbook.Look{Level: slog.LevelDebug, Limit: 9})
	said := make([]string, len(lines))
	for i, line := range lines {
		said[i] = line.Message
	}
	check.Equal(t, "what it says, the last thing first", said, []string{"not served", "served", "a machine that nobody has added asked to boot"})
	lines, _ = book.Lines(logbook.Look{Level: slog.LevelDebug, Search: "52:54:00:4a:10:0b", Limit: 9})
	check.Equal(t, "how much of it there is by the MAC of the machine", len(lines), 2)
	check.Equal(t, "how much of that is bad", bad, 1)
}

// Whoever sends a request can make any part of it as long as they like, before anybody has asked
// who they are.
func TestALongRequestIsAShortLineInTheLog(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	server := check.Must[*app.App](t)(app.New(t.Context(), config.Config{DataDir: t.TempDir()}, bare, testsupport.OpenDB(t), slog.New(slog.NewTextHandler(&log, nil)), &logbook.Book{}))
	long := strings.Repeat("A", 200_000)
	ask := func(method, path, body string) *http.Request {
		return httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	}
	with := ask(http.MethodGet, "/api/nothing", "")
	with.Host = long
	for _, header := range []string{"User-Agent", "X-Request-ID", "X-Forwarded-For", "Authorization", "Cookie"} {
		with.Header.Set(header, long)
	}
	for what, c := range map[string]struct {
		request *http.Request
		status  int
	}{
		"its method":         {ask(long, "/health", ""), http.StatusMethodNotAllowed},
		"its address":        {ask(http.MethodGet, "/api/"+long, ""), http.StatusNotFound},
		"a file it wants":    {ask(http.MethodGet, "/media/"+long, ""), http.StatusNotFound},
		"what it asks about": {ask(http.MethodGet, "/boot.ipxe?mac="+long, ""), http.StatusOK},
		"a field it has":     {ask(http.MethodPost, "/api/v1/auth/sign-in", `{"`+long+`":1}`), http.StatusBadRequest},
		"what is around it":  {with, http.StatusNotFound},
	} {
		log.Reset()
		answer := httptest.NewRecorder()
		server.ServeHTTP(answer, c.request)
		check.Equal(t, what+": how it is answered", answer.Code, c.status)
		check.True(t, what+": it has a line", strings.Contains(log.String(), "msg=request") || strings.Contains(log.String(), "msg=served"))
		check.True(t, fmt.Sprintf("%s: that is short, and not of %d letters", what, log.Len()), log.Len() < 2000)
	}
}

func TestTheProxiesItIsToldOfAreBelieved(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	gdb := testsupport.OpenDB(t)
	seed.Settings(t, gdb, map[string]string{"trusted_proxies": "10.0.0.0/8"})
	server, err := app.New(t.Context(), config.Config{DataDir: t.TempDir()}, bare, gdb, slog.New(slog.NewTextHandler(&log, nil)), &logbook.Book{})
	check.OK(t, err)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nothing.txt", http.NoBody)
	request.RemoteAddr = "10.0.0.1:5000"
	request.Header.Set("X-Forwarded-For", "198.51.100.7")
	server.ServeHTTP(httptest.NewRecorder(), request)
	check.Contains(t, log.String(), "client=198.51.100.7 proxy=10.0.0.1")
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	check.OK(t, err)
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

func TestRunServesUntilItIsToldToStop(t *testing.T) {
	t.Parallel()
	addr := freeAddress(t)
	server, err := app.New(t.Context(), config.Config{Addr: addr, DataDir: t.TempDir()}, bare, testsupport.OpenDB(t), testsupport.Logger(), &logbook.Book{})
	check.OK(t, err)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()

	check.OK(t, answers(t, addr))
	stop()
	select {
	case err := <-done:
		check.OK(t, err)
	case <-time.After(time.Minute):
		t.Fatal("it did not stop")
	}
}

// It can be open to a whole network, where the pages are only to be reached some other way.
func TestAPortForMachinesHasNothingElse(t *testing.T) {
	t.Parallel()
	at := freeAddress(t)
	server := apptest.StartWith(t, map[string]string{"http_addr": at, "tftp_enabled": "false"})
	check.OK(t, os.WriteFile(filepath.Join(server.Data, "media", "linux"), []byte("a kernel"), 0o600))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.App.Run(ctx) }()
	viewer := server.As(models.RoleViewer)
	ports := func() string {
		status := apptest.Read[struct{ HTTP struct{ Ports []int } }](viewer.Get("/api/v1/status").Is(http.StatusOK))
		return fmt.Sprint(status.HTTP.Ports)
	}
	_, port, _ := net.SplitHostPort(at)
	for began := time.Now(); ports() != "["+port+"]"; time.Sleep(time.Millisecond) {
		check.True(t, "it runs, and the menu can say where", time.Since(began) < 10*time.Second)
	}

	ask := func(method, path string) (status int, body string) {
		t.Helper()
		request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), method, "http://"+at+path, http.NoBody))
		answer, err := http.DefaultClient.Do(request)
		check.OK(t, err)
		defer func() { _ = answer.Body.Close() }()
		return answer.StatusCode, string(check.Must[[]byte](t)(io.ReadAll(answer.Body)))
	}
	status, script := ask(http.MethodGet, "/boot.ipxe?mac=52:54:00:4a:10:0b")
	check.Equal(t, "how a machine is answered", status, http.StatusOK)
	check.Contains(t, script, "#!ipxe")
	_, file := ask(http.MethodGet, "/media/linux")
	check.Equal(t, "what it fetches", file, "a kernel")
	for _, path := range []string{"/", "/machines", "/sign-in", "/health", "/metrics", "/api/v1/auth", "/api/v1/machines", "/api/v1/status"} {
		status, body := ask(http.MethodGet, path)
		check.Equal(t, "how anybody is who wants "+path, status, http.StatusNotFound)
		check.Contains(t, body, "none of the pages of Netboot")
	}
	status, _ = ask(http.MethodPost, "/api/v1/auth/setup")
	check.Equal(t, "how somebody is who wants to make the first account", status, http.StatusNotFound)
	stop()
	check.OK(t, <-done)
}

// Where that is port 80, it is what somebody gets who types only the name of the server.
func TestABrowserIsSentFromThePortForMachinesToThePages(t *testing.T) {
	t.Parallel()
	at := freeAddress(t)
	server := apptest.StartWith(t, map[string]string{
		"http_addr": at, "tftp_enabled": "false", "pages_url": "https://netboot.example.com", "trusted_proxies": "127.0.0.1",
	})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.App.Run(ctx) }()
	t.Cleanup(func() { stop(); check.OK(t, <-done) })

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	const browser = "text/html,application/xhtml+xml,*/*;q=0.8"
	ask := func(path, accept, behind string) (status int, to string) {
		t.Helper()
		request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+at+path, http.NoBody))
		request.Header.Set("Accept", accept)
		if behind != "" {
			request.Header.Set("X-Forwarded-For", behind)
		}
		answer, err := client.Do(request)
		for began := time.Now(); err != nil && time.Since(began) < 10*time.Second; answer, err = client.Do(request) { // The server may only be starting.
			time.Sleep(time.Millisecond)
		}
		check.OK(t, err)
		defer func() { _ = answer.Body.Close() }()
		check.True(t, "it asks here again the next time", answer.StatusCode != http.StatusTemporaryRedirect || answer.Header.Get("Cache-Control") == "no-store")
		return answer.StatusCode, answer.Header.Get("Location")
	}
	for path, to := range map[string]string{"/": "https://netboot.example.com/", "/machines/web01?tab=log": "https://netboot.example.com/machines/web01?tab=log"} {
		status, sent := ask(path, browser, "")
		check.Equal(t, "where a browser gets that opens "+path, []any{status, sent}, []any{http.StatusTemporaryRedirect, to})
	}
	for what, one := range map[string]struct {
		path, accept, behind string
		status               int
	}{
		"what machines fetch":                {"/boot.ipxe?mac=52:54:00:4a:10:0b", browser, "", http.StatusOK},
		"a file that there is not":           {"/preseed.cfg", browser, "", http.StatusNotFound},
		"the API":                            {"/api/v1/auth", browser, "", http.StatusNotFound},
		"a page, for a machine":              {"/", "*/*", "", http.StatusNotFound},
		"a page, through a proxy sent wrong": {"/", browser, "10.20.0.9", http.StatusNotFound},
	} {
		status, sent := ask(one.path, one.accept, one.behind)
		check.Equal(t, what, []any{status, sent}, []any{one.status, ""})
	}

	server.As(models.RoleAdmin).Patch("/api/v1/settings/network-boot", map[string]string{"pages_url": "http://" + at}).Is(http.StatusOK)
	status, _ := ask("/", browser, "")
	check.Equal(t, "one that would be sent to where it is", status, http.StatusNotFound)
}

func TestAMachineThatStillFetchesDoesNotKeepItFromStopping(t *testing.T) {
	t.Parallel()
	addr, data := freeAddress(t), t.TempDir()
	server, err := app.New(t.Context(), config.Config{Addr: addr, DataDir: data}, bare, testsupport.OpenDB(t), testsupport.Logger(), &logbook.Book{})
	check.OK(t, err)
	server.StopFor(time.Millisecond)
	image, err := os.Create(filepath.Join(data, "media", "image.iso"))
	check.OK(t, err)
	check.OK(t, errors.Join(image.Truncate(1<<30), image.Close()))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()
	check.OK(t, answers(t, addr))

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/media/image.iso", http.NoBody)
	check.OK(t, err)
	answer, err := http.DefaultClient.Do(request)
	check.OK(t, err)
	defer func() { _ = answer.Body.Close() }()
	check.Equal(t, "how large it is", answer.ContentLength, int64(1<<30)) // which nobody reads on here
	stop()
	check.OK(t, <-done)
}

func TestANewServerHasWhatItCanInstallWith(t *testing.T) {
	t.Parallel()
	gdb, addr := testsupport.OpenDB(t), freeAddress(t)
	server, err := app.New(t.Context(), config.Config{Addr: addr, DataDir: t.TempDir()}, bare, gdb, testsupport.Logger(), &logbook.Book{})
	check.OK(t, err)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()
	check.OK(t, answers(t, addr))
	stop()
	check.OK(t, <-done)
	var starters []string
	check.OK(t, gdb.Model(&models.Template{}).Order("name").Pluck("name", &starters).Error)
	check.Equal(t, "the answer files it comes with", starters,
		[]string{"alpine-install", "arch-install", "debian-preseed", "opensuse-agama", "rhel-kickstart", "ubuntu-autoinstall", "windows-unattend"})

	check.OK(t, gdb.Model(&models.Setting{}).Where("name = ?", "library.given").Update("value", "?").Error)
	check.Fails(t, server.Run(t.Context()), "put in the starter files")
}

func TestARunningServerForgetsWhatHappenedLongAgo(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	cfg := config.Config{Addr: freeAddress(t), DataDir: t.TempDir()}
	server, err := app.New(t.Context(), cfg, bare, gdb, testsupport.Logger(), &logbook.Book{})
	check.OK(t, err)
	long := db.Now().Add(-2 * history.KeptFor)
	check.OK(t, gdb.Create(&models.Event{At: long, Kind: models.EventStranger}).Error)
	lab := seed.Network(t, gdb, "Lab", "10.20.0.0/24")
	seed.Lease(t, gdb, lab, "10.20.0.150", "52:54:00:4a:20:01", func(l *models.Lease) { l.ExpiresAt = long })
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()

	var events, leases int64
	for range 100 {
		check.OK(t, gdb.Model(&models.Event{}).Count(&events).Error)
		if check.OK(t, gdb.Model(&models.Lease{}).Count(&leases).Error); events+leases == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	check.Equal(t, "what is left of it", []int64{events, leases}, []int64{0, 0})
	stop()
	check.OK(t, <-done)
}

func answers(t *testing.T, addr string) error {
	t.Helper()
	var last error
	for by := time.Now().Add(time.Minute); time.Now().Before(by); time.Sleep(20 * time.Millisecond) {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/health", http.NoBody)
		if err != nil {
			return err
		}
		answer, err := http.DefaultClient.Do(request)
		if err == nil {
			defer func() { _ = answer.Body.Close() }()
			if answer.StatusCode != http.StatusOK {
				return fmt.Errorf("the server answered %s", answer.Status)
			}
			return nil
		}
		last = err
	}
	return last
}

func TestAKeyToEncryptWithThatIsNoneIsSaidAtTheStart(t *testing.T) {
	t.Parallel()
	cfg := config.Config{DataDir: t.TempDir(), EncryptionKey: "short"}
	_, err := app.New(t.Context(), cfg, bare, testsupport.OpenDB(t), testsupport.Logger(), &logbook.Book{})
	check.Fails(t, err, "AUTH_ENCRYPTION_KEY")
}

func TestRunSaysWhenItsAddressIsTaken(t *testing.T) {
	t.Parallel()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	check.OK(t, err)
	defer func() { _ = listener.Close() }()
	server, err := app.New(t.Context(), config.Config{Addr: listener.Addr().String(), DataDir: t.TempDir()}, bare, testsupport.OpenDB(t), testsupport.Logger(), &logbook.Book{})
	check.OK(t, err)
	check.Fails(t, server.Run(t.Context()), "in use")
}
