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

package files_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/api/files"
	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport/check"
)

const kernel = "/media/debian-13-x86_64/boot/vmlinuz"

// put writes a file below a folder.
func put(t *testing.T, folder, name, body string) {
	t.Helper()
	path := filepath.Join(folder, name)
	check.OK(t, os.MkdirAll(filepath.Dir(path), 0o750))
	check.OK(t, os.WriteFile(path, []byte(body), 0o600))
}

// serving is a server that has a kernel, and its folder.
func serving(t *testing.T) (*apptest.Client, string) {
	t.Helper()
	data := t.TempDir()
	client := apptest.Start(t, func(c *config.Config) { c.DataDir = data }).Client()
	put(t, data, kernel, "0123456789")
	return client, data
}

func TestAMachineFetchesWhatItBoots(t *testing.T) {
	t.Parallel()
	machine, _ := serving(t)
	answer := machine.Get(kernel).Is(http.StatusOK)
	check.Equal(t, "what it gets", string(answer.Body), "0123456789")
	check.Equal(t, "what a browser takes it for", []string{answer.Header.Get("Content-Type"), answer.Header.Get("X-Content-Type-Options")},
		[]string{"application/octet-stream", "nosniff"})

	answer = machine.With("Range", "bytes=2-5").Get(kernel).Is(http.StatusPartialContent)
	check.Equal(t, "a part of it", string(answer.Body), "2345")
	answer = machine.With("Range", "bytes=0-1,8-9").Get(kernel).Is(http.StatusPartialContent)
	check.Contains(t, string(answer.Body), "\r\n01\r\n")
	machine.With("Range", "bytes=10-").Get(kernel).Is(http.StatusRequestedRangeNotSatisfiable)
	answer = machine.Do(http.MethodHead, kernel, nil).Is(http.StatusOK)
	check.Equal(t, "how large it is, without it", []string{answer.Header.Get("Content-Length"), string(answer.Body)}, []string{"10", ""})

	// Something between a machine and here may keep it, and has to ask whether it still is that.
	check.Equal(t, "how long it may be kept", answer.Header.Get("Cache-Control"), "no-cache")
	machine.With("If-Modified-Since", answer.Header.Get("Last-Modified")).Get(kernel).Is(http.StatusNotModified)
}

func TestNothingButTheseFilesIsFetched(t *testing.T) {
	t.Parallel()
	machine, data := serving(t)
	put(t, data, "netboot.db", "the database")
	put(t, data, "incoming/1/came/image", "half an image")
	for _, path := range []string{
		"/media/", "/media/debian-13-x86_64", "/media/debian-13-x86_64/", "/media/debian-13-x86_64/boot", "/media/none", kernel + "/more",
		"/media/../netboot.db", "/media/%2e%2e/netboot.db", "/media/..%2fnetboot.db", `/media/..\netboot.db`, "/media/%2fnetboot.db",
		"/media/debian-13-x86_64/../../netboot.db", "/media/debian-13-x86_64/..%2f..%2fnetboot.db", "/media/..%2fincoming/1/came/image",
	} {
		answer := machine.Get(path).Is(http.StatusNotFound)
		check.Equal(t, path, string(answer.Body), "There is no such file on this server.\n")
		check.Contains(t, answer.Header.Get("Content-Type"), "text/plain")
	}
	machine.Post(kernel, "x").Is(http.StatusMethodNotAllowed)
}

func TestThePageAboutThemIsNotTheirFolder(t *testing.T) {
	t.Parallel()
	browser, _ := serving(t)
	page, another := browser.Get("/media"), browser.Get("/machines")
	check.Equal(t, "it is answered like every other page", []any{page.Status, page.Header.Get("Content-Type")}, []any{another.Status, another.Header.Get("Content-Type")})
}

func TestAFileThatCannotBeReadIsNoneThatIsMissing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("nothing can be forbidden there")
	}
	t.Parallel()
	machine, data := serving(t)
	check.OK(t, os.Chmod(filepath.Join(data, kernel), 0))
	answer := machine.Get(kernel).Is(http.StatusInternalServerError)
	check.Contains(t, string(answer.Body), "The log of this server says why.")
	check.Lacks(t, string(answer.Body), data)
}

// The time that an answer has is over before the first of the file is sent, so what comes
// through has been given more.
func TestALargeFileTakesAsLongAsItTakes(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	store := check.Must[*media.Store](t)(media.OpenStore(data))
	image := bytes.Repeat([]byte("an image "), 1_200_000) // which is more than two parts of it
	put(t, data, "media/image.iso", string(image))

	var log bytes.Buffer
	engine := gin.New()
	engine.Use(middlewares.Begin(slog.New(slog.NewTextHandler(&log, nil))), middlewares.Log(func() bool { return true }))
	files.RegisterRoutes(engine.Group(""), files.NewHandler(store))
	server := httptest.NewUnstartedServer(engine)
	server.Config.WriteTimeout = time.Nanosecond
	server.Start()
	fetch := func(part string) []byte {
		t.Helper()
		request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/media/image.iso", http.NoBody))
		request.Header.Set("Range", part)
		answer, err := server.Client().Do(request)
		check.OK(t, err)
		defer func() { _ = answer.Body.Close() }()
		return check.Must[[]byte](t)(io.ReadAll(answer.Body))
	}
	check.True(t, "all of it came", bytes.Equal(fetch(""), image))
	check.True(t, "and so did the end of it", bytes.Equal(fetch("bytes=9000000-"), image[9_000_000:]))
	server.Close() // which waits for the last line of the log
	check.Contains(t, log.String(), "bytes="+strconv.Itoa(len(image)))
	check.Contains(t, log.String(), "bytes="+strconv.Itoa(len(image)-9_000_000))
}
