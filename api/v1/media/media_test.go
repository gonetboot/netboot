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

package media_test

import (
	"bytes"
	"fmt"
	"io"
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
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/disc"
	"github.com/gonetboot/netboot/testsupport/seed"
)

const at = "/api/v1/media"

type (
	body = map[string]any
	list = []any
)

// serving is a server whose catalogue has only what a mirror of the test has: a Debian, and the
// bootloaders. fetched has what machines can fetch from it.
func serving(t *testing.T) (server *apptest.Server, data string) {
	t.Helper()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/missing/") {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, strings.Repeat("a file ", 100))
	}))
	t.Cleanup(mirror.Close)
	data = t.TempDir()
	check.OK(t, os.WriteFile(filepath.Join(data, "catalogue.yaml"), []byte(strings.ReplaceAll(`
families:
  - {id: ipxe, releases: [{version: current, arches: [x86_64], mirror_url: MIRROR, sync_files: {undionly.kpxe: undionly.kpxe}}]}
  - id: debian
    releases:
      - version: "13"
        label: 13 (Trixie)
        arches: [x86_64]
        megabytes: {x86_64: 84}
        eol: 2099-12-31
        mirror_url: MIRROR/debian
        sync_files: {boot/vmlinuz: linux, boot/initrd.gz: initrd.gz}
      - version: "12"
        label: 12 (Bookworm)
        arches: [x86_64]
        eol: 2000-06-30
        mirror_url: MIRROR/missing
        sync_files: {boot/vmlinuz: linux, boot/initrd.gz: initrd.gz}
`, "MIRROR", mirror.URL)), 0o600))
	return apptest.Start(t, func(c *config.Config) { c.DataDir, c.FetchFromHere = data, true }), data
}

// ended is one of them once nothing more happens to it.
func ended(client *apptest.Client, address string) body {
	for {
		got := apptest.Read[body](client.Get(address).Is(200))
		one := got
		if last, ok := got["last"].(body); ok {
			one = last
		}
		if one["state"] != "coming" {
			return got
		}
		time.Sleep(time.Millisecond)
	}
}

// without is an answer without what is another one each time.
func without(answer body, names ...string) body {
	for _, name := range names {
		delete(answer, name)
	}
	return answer
}

func TestAnOperatorGetsASystemAndRemovesIt(t *testing.T) {
	t.Parallel()
	server, _ := serving(t)
	user := server.Somebody(models.RoleOperator, func(u *models.User) { u.Username = "alice" })
	operator := server.SignedIn(user)
	check.Equal(t, "what there is at first", string(operator.Get(at).Is(200).Body), `{"items":[]}`)

	added := apptest.Read[body](operator.Survive("POST", at, body{"system": "debian", "version": "13", "arch": "x86_64", "source": "mirror"}).Is(202))
	check.Equal(t, "what it says at once", []any{added["name"], added["state"], added["files"], added["ended_at"], added["seconds_left"]},
		[]any{"Debian 13", "coming", 0.0, nil, nil})
	one := fmt.Sprint(at, "/", added["id"])
	got := ended(operator, one)
	entry := got["boot_entry"].(body)["id"]
	check.Contains(t, got["from"].(string), "/debian")
	check.Equal(t, "what it says in the end", without(got, "id", "from", "started_at", "ended_at"), body{
		"name": "Debian 13", "slug": "debian-13-x86_64", "system": "debian", "version": "13", "arch": "x86_64", "icon": "debian", "end_of_life": "2099-12-31", "ended": false,
		"source": "mirror", "by": "alice", "files": 2.0, "bytes": 1400.0, "note": "A machine needs Secure Boot off to start it.",
		"state": "ready", "reason": "", "again": nil, "came": 1400.0, "all": 1400.0, "unpacking": false, "seconds_left": nil, "waiting_for": list{},
		"boot_entry": body{"id": entry, "name": "Debian 13"}, "boot_entries": list{body{"id": entry, "name": "Debian 13"}},
		"machine_count": 0.0, "machines": list{}, "groups": list{},
	})
	operator.Post(at, body{"system": "debian", "version": "13", "arch": "x86_64", "source": "mirror"}).Is(409)
	operator.Get("/media/debian-13-x86_64/boot/vmlinuz").Is(200)

	web := seed.Group(t, server.DB, "Web servers", func(g *models.Group) { g.BootEntryID = new(uint64(entry.(float64))) })
	seed.Machine(t, server.DB, "web01", func(m *models.Machine) { m.GroupID = &web.ID })
	got = apptest.Read[body](operator.Survive("GET", one, nil).Is(200))
	check.Equal(t, "who boots it", []any{got["machine_count"], got["groups"], got["machines"].(list)[0].(body)["name"]},
		[]any{1.0, list{body{"id": float64(web.ID), "name": "Web servers"}}, "web01"})
	listed := apptest.Read[response.List[body]](operator.Survive("GET", at, nil).Is(200)).Items
	check.Equal(t, "what a list says of it", listed, []body{without(got, "machines", "groups", "boot_entries")})
	refused := apptest.Read[response.ErrorBody](operator.Survive("DELETE", one, nil).Is(409))
	check.Equal(t, "why it stays", []any{refused.Code, refused.Details["groups"]}, []any{response.ErrorBody{Code: "in_use"}.Code, any(list{"Web servers"})})

	again := apptest.Read[body](operator.Survive("POST", one+"/again", body{}).Is(202))
	check.Equal(t, "it stays here meanwhile", []any{again["state"], again["files"], again["again"].(body)["by"]}, []any{"coming", 2.0, "alice"})
	check.Equal(t, "how it is after that", ended(operator, one)["state"], any("ready"))

	check.OK(t, server.DB.Model(web).Update("boot_entry_id", nil).Error)
	operator.Survive("DELETE", one, nil).Is(204)
	operator.Get("/media/debian-13-x86_64/boot/vmlinuz").Is(404)
	check.Equal(t, "what machines can boot then", string(operator.Get("/api/v1/boot-entries").Is(200).Body), `{"items":[]}`)
	for _, answer := range []*apptest.Answer{operator.Get(one), operator.Delete(one), operator.Post(one+"/again", body{}), operator.Post(one+"/cancel", nil)} {
		answer.Is(404)
	}
}

func TestWhyOneDidNotGetHereIsSaid(t *testing.T) {
	t.Parallel()
	server, _ := serving(t)
	operator := server.As(models.RoleOperator)
	added := apptest.Read[body](operator.Post(at, body{"system": "debian", "version": "12", "arch": "x86_64", "source": "mirror"}).Is(202))
	one := fmt.Sprint(at, "/", added["id"])
	got := ended(server.As(models.RoleViewer), one)
	check.Equal(t, "why it is not here", []any{got["state"], got["reason"], got["files"]}, []any{"failed", "127.0.0.1 does not have this file: /missing/initrd.gz", 0.0})
	operator.Survive("POST", one+"/cancel", nil).Is(204)
	operator.Get(one).Is(404)
}

func TestWhatCannotBeGotIsSaidAtItsField(t *testing.T) {
	t.Parallel()
	server, _ := serving(t)
	operator := server.As(models.RoleOperator)
	wrong := apptest.Read[response.ErrorBody](operator.Post(at, body{
		"system": "other", "name": "", "version": "", "arch": "x86_64", "icon": "other", "source": "address", "from": "ftp://files",
	}).Is(422)).Fields
	check.Equal(t, "how much is wrong", len(wrong), 3)
	check.Contains(t, wrong["name"], "It needs a name.")
	check.Contains(t, wrong["from"], "Write the whole address")
	for _, answer := range []*apptest.Answer{
		operator.Post(at, "nonsense"), operator.Post(at, body{"url": "x"}), operator.Get(at + "/x"), operator.Delete(at + "/x"), operator.Do("PUT", at+"/x/image", "x"),
		operator.Post(at+"/x/again", body{}), operator.Post(at+"/1/again", "nonsense"), operator.Post(at+"/x/cancel", nil),
	} {
		answer.Is(400)
	}
}

func TestTheStoreSaysWhatThereIs(t *testing.T) {
	t.Parallel()
	server, data := serving(t)
	viewer := server.As(models.RoleViewer)
	preseed := seed.Template(t, server.DB, "debian-preseed")
	offers := apptest.Read[response.List[body]](viewer.Survive("GET", at+"/store", nil).Is(200)).Items
	debian := offers[0]
	check.Equal(t, "the newest Debian", debian["releases"].(list)[0], any(body{
		"version": "13", "name": "Debian 13", "codename": "Trixie", "end_of_life": "2099-12-31", "ended": false, "template": body{"id": float64(preseed.ID), "name": "debian-preseed"},
		"arches": list{body{"arch": "x86_64", "host": "127.0.0.1", "bytes": 84_000_000.0}},
	}))
	older := debian["releases"].(list)[1].(body)
	rolling := offers[slices.IndexFunc(offers, func(o body) bool { return o["id"] == "arch" })]["releases"].(list)[0].(body)
	check.Equal(t, "one that has ended, and one that nobody has said it of", []any{older["end_of_life"], older["ended"], rolling["end_of_life"], rolling["ended"]},
		[]any{"2000-06-30", true, nil, false})
	check.Equal(t, "Debian", without(debian, "releases"), body{"id": "debian", "label": "Debian", "icon": "debian", "mirror": true})
	check.Equal(t, "what it does not know", offers[len(offers)-1], body{"id": "other", "label": "Something else", "icon": "other", "mirror": false, "releases": list{}})

	folder := filepath.Join(data, "iso")
	check.Equal(t, "images on this server", apptest.Read[body](viewer.Get(at+"/images").Is(200)), body{"folder": folder, "items": list{}})
	image := filepath.Join(folder, "memtest.iso")
	check.OK(t, os.WriteFile(image, []byte("an image"), 0o600))
	check.OK(t, os.Chtimes(image, time.Time{}, time.Date(2000, 11, 11, 8, 0, 0, 0, time.UTC)))
	got := apptest.Read[response.List[struct {
		Name  string
		Bytes int
		At    time.Time
	}]](viewer.Get(at + "/images").Is(200)).Items
	check.Equal(t, "how many there are then", len(got), 1)
	check.Equal(t, "the one", []any{got[0].Name, got[0].Bytes, got[0].At.UTC()}, []any{"memtest.iso", 8, time.Date(2000, 11, 11, 8, 0, 0, 0, time.UTC)})

	check.OK(t, os.RemoveAll(folder))
	check.OK(t, os.WriteFile(folder, nil, 0o600)) // which is no folder
	viewer.Get(at + "/images").Is(500)
}

func TestAnOperatorGetsTheNewestList(t *testing.T) {
	t.Parallel()
	published := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `
updated: 2099-02-03
families:
  - {id: ipxe, name: iPXE, kind: bootloader, directory: ipxe, releases: [{version: current, arches: [x86_64]}]}
  - {id: oracle, name: Oracle Linux, releases: [{version: "10", arches: [x86_64]}]}
`)
	}))
	t.Cleanup(published.Close)
	server := apptest.Start(t, func(c *config.Config) { c.NewestList, c.FetchFromHere = published.URL, true })
	operator := server.As(models.RoleOperator)

	newest := body{"updated": "2099-02-03", "new": list{"Oracle Linux 10"}}
	check.Equal(t, "what is new", apptest.Read[body](operator.Survive("POST", at+"/store", nil).Is(200)), newest)
	after := apptest.Read[body](operator.Get(at + "/store").Is(200))
	check.Equal(t, "the day of the newest", after["updated"], any("2099-02-03"))
	check.Equal(t, "how much there is to get", len(after["items"].(list)), 2)
	check.Equal(t, "the first of it", after["items"].(list)[0].(body)["label"], any("Oracle Linux"))

	published.Close()
	check.Equal(t, "what is wrong", apptest.Read[body](operator.Post(at+"/store", nil).Is(503))["error"], any("127.0.0.1 refused the connection."))
}

func TestTheBootloadersAreGot(t *testing.T) {
	t.Parallel()
	server, _ := serving(t)
	operator := server.As(models.RoleOperator)
	here := func(answer body) (files []string) {
		for _, file := range answer["files"].(list) {
			if file := file.(body); file["here"] == true {
				files = append(files, file["file"].(string))
			}
		}
		return files
	}
	none := apptest.Read[body](operator.Survive("GET", at+"/bootloaders", nil).Is(200))
	check.Equal(t, "what is here at first", []any{len(none["files"].(list)), len(here(none)), none["last"]}, []any{9, 0, nil})
	check.Equal(t, "who publishes them", none["hosts"], any(list{"127.0.0.1"}))
	check.Equal(t, "the first of them", none["files"].(list)[0], any(body{"file": "ipxe/undionly.kpxe", "for": "BIOS", "windows": false, "here": false}))
	begun := apptest.Read[body](operator.Survive("POST", at+"/bootloaders", nil).Is(202))
	check.Equal(t, "what it says at once", begun["last"].(body)["state"], any("coming"))
	got := ended(operator, at+"/bootloaders")
	check.Equal(t, "what is here then", here(got), []string{"ipxe/undionly.kpxe"})
	check.Equal(t, "how it went", got["last"].(body)["state"], any("ready"))
}

// uploading sends images over a real connection, as a script. Whatever time the server gives a
// request is over by the time that one has begun. An image takes as long as it takes, and so
// does what is said in the end.
func uploading(t *testing.T, server *apptest.Server, operator *apptest.Client) func(one string, from io.Reader, length int) (int, string) {
	t.Helper()
	key := apptest.Read[struct{ Token string }](operator.Post("/api/v1/tokens", body{"name": "a script", "role": "operator"}).Is(201)).Token
	real := httptest.NewUnstartedServer(server.App)
	real.Config.ReadHeaderTimeout, real.Config.ReadTimeout, real.Config.WriteTimeout = time.Minute, time.Nanosecond, time.Nanosecond
	real.Start()
	t.Cleanup(real.Close)
	return func(one string, from io.Reader, length int) (int, string) {
		t.Helper()
		request := check.Must[*http.Request](t)(http.NewRequestWithContext(t.Context(), http.MethodPut, real.URL+one+"/image", from))
		request.ContentLength = int64(length)
		request.Header.Set("Authorization", "Bearer "+key)
		answer, err := real.Client().Do(request)
		check.OK(t, err)
		defer func() { _ = answer.Body.Close() }()
		return answer.StatusCode, string(check.Must[[]byte](t)(io.ReadAll(answer.Body)))
	}
}

func TestAnImageIsUploaded(t *testing.T) {
	t.Parallel()
	server, _ := serving(t)
	operator := server.As(models.RoleOperator)
	image := disc.Linux.Image(map[string]string{"memtest": strings.Repeat("a tool ", 100_000)})
	want := body{"system": "other", "name": "Memtest86+", "version": "7", "arch": "x86_64", "icon": "memory", "source": "upload", "from": "memtest.iso", "bytes": len(image)}
	added := apptest.Read[body](operator.Post(at, want).Is(202))
	one := fmt.Sprint(at, "/", added["id"])

	status, said := uploading(t, server, operator)(one, bytes.NewReader(image), len(image))
	check.Equal(t, "what it says to all of it", []any{status, said}, []any{204, ""})
	got := ended(operator, one)
	check.Equal(t, "how it is then", []any{got["state"], got["reason"], got["bytes"], got["from"]}, []any{"ready", "", float64(len(image)), "memtest.iso"})
	check.True(t, "machines get what was sent", bytes.Equal(operator.Get("/media/memtest86-7-x86_64/image.iso").Is(200).Body, image))

	operator.Do("PUT", one+"/image", "once more").Is(409)
}

func TestTheNextImageWaitsForWhoStillInstallsFromThisOne(t *testing.T) {
	t.Parallel()
	server, data := serving(t)
	operator := server.As(models.RoleOperator)
	image := filepath.Join(data, "iso", "tool.iso")
	check.OK(t, os.WriteFile(image, []byte("the first"), 0o600))
	want := body{"system": "other", "name": "A tool", "version": "1", "arch": "x86_64", "icon": "memory", "source": "server", "from": "tool.iso"}
	one := fmt.Sprint(at, "/", apptest.Read[body](operator.Post(at, want).Is(202))["id"])
	got := ended(operator, one)
	check.Equal(t, "whom it waits for", got["waiting_for"], any(list{}))
	entry := &models.BootEntry{ID: uint64(got["boot_entry"].(body)["id"].(float64)), Name: "A tool 1"}
	for _, name := range []string{"web10", "web9"} {
		seed.Install(t, server.DB, seed.Machine(t, server.DB, name), entry)
	}

	check.OK(t, os.WriteFile(image, []byte("the second one"), 0o600))
	got = apptest.Read[body](operator.Post(one+"/again", body{}).Is(202))
	for got["state"] == "coming" && len(got["waiting_for"].(list)) == 0 {
		time.Sleep(time.Millisecond)
		got = apptest.Read[body](operator.Get(one).Is(200))
	}
	check.Equal(t, "what it says meanwhile", []any{got["state"], got["came"], got["all"], got["seconds_left"], got["waiting_for"]},
		[]any{"coming", 14.0, 14.0, nil, list{"web9", "web10"}})
	check.Equal(t, "what machines get", string(operator.Get("/media/a-tool-1-x86_64/image.iso").Is(200).Body), "the first")
	operator.Delete(one).Is(409)
	operator.Post(one+"/cancel", nil).Is(204)
	got = apptest.Read[body](operator.Get(one).Is(200))
	check.Equal(t, "how it is after that", []any{got["state"], got["bytes"], got["waiting_for"]}, []any{"ready", 9.0, list{}})
}

func TestAnUploadSaysHowLargeItIs(t *testing.T) {
	t.Parallel()
	server, _ := serving(t)
	operator := server.As(models.RoleOperator)
	added := apptest.Read[body](operator.Post(at, body{
		"system": "windows", "version": "11", "arch": "x86_64", "source": "upload", "from": "windows.iso", "bytes": 5000,
	}).Is(202))
	one := fmt.Sprint(at, "/", added["id"])
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPut, one+"/image", struct{ io.Reader }{strings.NewReader("of some length")})
	key := apptest.Read[struct{ Token string }](operator.Post("/api/v1/tokens", body{"name": "a script", "role": "operator"}).Is(201)).Token
	request.Header.Set("Authorization", "Bearer "+key)
	answer := httptest.NewRecorder()
	server.App.ServeHTTP(answer, request)
	check.Equal(t, "without that", answer.Code, 400)

	operator.Do("PUT", one+"/image", "nine byte").Is(422)
	got := ended(operator, one)
	check.Equal(t, "what became of it", []any{got["state"], got["reason"]}, []any{"failed", "This is not the image that was announced: it has 9 bytes, and not 5 KB."})
	operator.Survive("DELETE", one, nil).Is(204)
}

func TestAnImageIsNotTakenFromWhoWasStoppedMeanwhile(t *testing.T) {
	t.Parallel()
	server, _ := serving(t)
	admin, user := server.As(models.RoleAdmin), server.Somebody(models.RoleOperator)
	image := strings.Repeat("a tool ", 100_000)
	want := body{"system": "other", "name": "Memtest86+", "version": "7", "arch": "x86_64", "icon": "memory", "source": "upload", "from": "memtest.iso", "bytes": len(image)}
	added := apptest.Read[body](admin.Post(at, want).Is(202))
	one := fmt.Sprint(at, "/", added["id"])

	status, said := uploading(t, server, server.SignedIn(user))(one, apptest.Slowly(image, func() {
		for apptest.Read[body](admin.Get(one).Is(200))["came"] == 0.0 { // They have to be let in first.
			time.Sleep(time.Millisecond)
		}
		admin.Patch(fmt.Sprint("/api/v1/users/", user.ID), body{"disabled": true}).Is(200)
	}), len(image))
	check.Equal(t, "the answer to the last of it", status, 401)
	check.Contains(t, said, "This API token is not valid.")
	got := ended(admin, one)
	check.Equal(t, "what became of it", []any{got["state"], got["reason"]}, []any{"failed", "Whoever uploaded this image may not do that any more, so it was not taken."})
	admin.Get("/media/memtest86-7-x86_64/image.iso").Is(404)
}
