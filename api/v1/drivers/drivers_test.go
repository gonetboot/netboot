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

package drivers_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

type (
	body = map[string]any
	list = []any
)

const at = "/api/v1/drivers"

// disk is a driver as its maker writes it.
const disk = `[Version]
Signature="$Windows NT$"
ClassGuid={4d36e97b-e325-11ce-bfc1-08002be10318}
Provider="Disks"
CatalogFile=disk.cat
DriverVer=07/22/2000,1.2.3.4
[Manufacturer]
"Disks"=Disks,NTamd64.10.0
[Disks.NTamd64.10.0]
"A disk"=disk,PCI\VEN_1AF4
[SourceDisksFiles]
disk.sys=1
`

var driver = map[string]string{"disk.inf": disk, "disk.cat": "signed", "disk.sys": "a program"}

// form is what a browser sends for some files, and as what.
func form(files map[string]string) (kind string, sent *bytes.Buffer) {
	sent = &bytes.Buffer{}
	to := multipart.NewWriter(sent)
	_ = to.WriteField("note", "which is no file")
	for _, name := range slices.Sorted(maps.Keys(files)) {
		part, _ := to.CreateFormFile("file", name)
		_, _ = io.WriteString(part, files[name])
	}
	_ = to.Close()
	return to.FormDataContentType(), sent
}

func post(client *apptest.Client, files map[string]string) *apptest.Answer {
	kind, sent := form(files)
	return client.With("Content-Type", kind).Post(at, sent)
}

func TestDriversAreAddedAndRemoved(t *testing.T) {
	t.Parallel()
	var data string
	server := apptest.Start(t, func(c *config.Config) { data = c.DataDir })
	operator, viewer := server.As(models.RoleOperator), server.As(models.RoleViewer)
	check.Equal(t, "what there is at first", apptest.Read[body](viewer.Get(at).Is(200)), body{"items": list{}})

	var archive bytes.Buffer
	to := zip.NewWriter(&archive)
	for name, text := range map[string]string{"a/disk.inf": disk, "a/disk.cat": "signed", "a/disk.sys": "a program", "b/lost.inf": disk} {
		file, _ := to.Create(name)
		_, _ = io.WriteString(file, text)
	}
	check.OK(t, to.Close())
	size := float64(len(disk) + len("signed") + len("a program"))
	one := body{
		"id": "disks-disk", "name": "A disk", "file": "disk.inf", "maker": "Disks", "kind": "storage", "bytes": size,
		"variants": list{body{"since": 10240.0, "arches": list{"x86_64"}, "version": "1.2.3.4", "date": "2000-07-22", "bytes": size}},
	}
	check.Equal(t, "what it says to a file with two", apptest.Read[body](post(operator, map[string]string{"drivers.zip": archive.String()}).Is(201)), body{
		"added": list{one}, "left_out": list{body{"name": "lost.inf", "why": "It needs disk.cat, which is not beside it."}},
	})
	undated := maps.Clone(driver)
	undated["disk.inf"] = strings.Replace(disk, "DriverVer=07/22/2000,1.2.3.4\n", "", 1)
	got := apptest.Read[struct {
		Added []struct{ Variants []struct{ Date *string } }
		Left  list `json:"left_out"`
	}](post(operator, undated).Is(201))
	check.True(t, "one that has no day is of none", got.Added[0].Variants[0].Date == nil && len(got.Left) == 0)
	check.Equal(t, "how many there are", len(apptest.Read[struct{ Items list }](viewer.Get(at).Is(200)).Items), 1)

	operator.Delete(at + "/disks-disk").Is(204)
	operator.Delete(at + "/disks-disk").Is(404)

	check.OK(t, os.RemoveAll(filepath.Join(data, "drivers")))
	check.OK(t, os.WriteFile(filepath.Join(data, "drivers"), nil, 0o600))
	viewer.Get(at).Is(500)
	operator.Delete(at + "/disks-disk").Is(500)
	post(operator, driver).Is(500)
}

func TestWhatCannotBeAdded(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	check.Contains(t, string(post(operator, nil).Is(422).Body), "There is no driver in this.")
	check.Contains(t, string(operator.Post(at, body{}).Is(400).Body), "multipart/form-data")
	kind, sent := form(driver)
	half := sent.String()[:sent.Len()/2]
	check.Contains(t, string(operator.With("Content-Type", kind).Post(at, half).Is(400).Body), "This is no form that can be read")
}

// Whatever time the server gives a request is over by the time that one has begun. Files take as
// long as they take, and so does what is said in the end.
func TestDriversComeOverARealConnection(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	key := apptest.Read[struct{ Token string }](server.As(models.RoleOperator).Post("/api/v1/tokens", body{"name": "a script", "role": "operator"}).Is(201)).Token
	real := httptest.NewUnstartedServer(server.App)
	real.Config.ReadHeaderTimeout, real.Config.ReadTimeout, real.Config.WriteTimeout = time.Minute, time.Nanosecond, time.Nanosecond
	real.Start()
	t.Cleanup(real.Close)
	kind, sent := form(driver)
	request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), http.MethodPost, real.URL+at, sent))
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Content-Type", kind)
	answer, err := real.Client().Do(request)
	check.OK(t, err)
	check.Equal(t, "what it says", answer.StatusCode, http.StatusCreated)
	check.OK(t, answer.Body.Close())

	request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, at, strings.NewReader("a part of it"))
	request.ContentLength = 1 << 60
	request.Header.Set("Authorization", "Bearer "+key)
	recorder := httptest.NewRecorder()
	server.App.ServeHTTP(recorder, request)
	check.Equal(t, "what it says to more than there is room for", recorder.Code, http.StatusUnprocessableEntity)
	check.Contains(t, recorder.Body.String(), "There is not enough room on this server’s disk.")
}

// broken is a connection that ends in the middle of something.
type broken struct{ io.Reader }

func (b broken) Read(buffer []byte) (int, error) {
	n, err := b.Reader.Read(buffer)
	if err != nil {
		err = errors.New("the line is dead")
	}
	return n, err
}

func TestAnUploadThatBreaksOff(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	kind, sent := form(driver)
	for _, length := range []int64{10, int64(sent.Len()) / 2} { // before the first file, and in one
		check.Contains(t, string(operator.With("Content-Type", kind).Post(at, broken{io.LimitReader(bytes.NewReader(sent.Bytes()), length)}).Is(503).Body), "The upload broke off.")
	}
}
