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
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/initializers"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/services/inventoryfile"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// These change the folder and the environment, so they run one after another.

// nowhere puts a test into a folder with nothing in it, on a computer without any server.
func nowhere(t *testing.T) (folder string) {
	t.Helper()
	was := asService
	t.Cleanup(func() { asService = was })
	folder = check.Must[string](t)(filepath.EvalSymlinks(t.TempDir()))
	asService.settings, asService.folder = filepath.Join(folder, "none"), filepath.Join(folder, "none")
	t.Chdir(folder)
	unset(t)
	return folder
}

// unset has the environment say nothing about a database.
func unset(t *testing.T) {
	t.Helper()
	for _, name := range []string{"DB_DRIVER", "DB_NAME", "DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD"} {
		t.Setenv(name, "") // so that it is put back afterwards
		check.OK(t, os.Unsetenv(name))
	}
}

// started is the folder of a server that has been started there once, with the test in it.
func started(t *testing.T) (folder string) {
	t.Helper()
	folder = nowhere(t)
	database(t, filepath.Join(folder, "netboot.db"))
	return folder
}

func database(t *testing.T, name string) { t.Helper(); databaseWith(t, name, nil) }

// databaseWith is that of a server that somebody has set something on.
func databaseWith(t *testing.T, name string, saved map[string]string) {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	gdb, err := initializers.InitDatabase(t.Context(), config.Database{Engine: "sqlite", Name: name}, log)
	check.OK(t, err)
	check.OK(t, migrations.Up(t.Context(), gdb, log))
	seed.Settings(t, gdb, saved)
	initializers.CloseDatabase(gdb)
}

// ran is what came of a command.
type ran struct {
	code           int
	stdout, stderr string
}

func given(piped string, args ...string) ran {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(piped), &stdout, &stderr)
	return ran{code, stdout.String(), stderr.String()}
}

const anInventory = `version: 1
install_defaults: {password: a-secret}
templates: [{name: Ours, format: preseed, body: "d-i mirror/country string manual\n"}]
boot_entries: [{name: Debian, arch: x86_64, method: linux, kernel: "http://boot.example.net/linux", template: Ours}]
machines: [{name: web01, boot_entry: Debian, interfaces: [{mac: "52:54:00:12:34:56"}]}]
`

func TestAnInventoryGoesFromOneServerToAnother(t *testing.T) {
	folder := started(t)
	r := given(anInventory, "apply", "-")
	check.Equal(t, "exit", r.code, 0)
	check.Contains(t, r.stdout, "added machine web01\n")
	check.Contains(t, r.stderr, "The inventory is in "+filepath.Join(folder, "netboot.db")+".\n")
	check.Contains(t, r.stderr, `msg="an inventory file was applied" added=3 changed=1 removed=0 by="netboot apply"`)

	// What it prints is the file and nothing else, because that is what somebody pipes on.
	printed := given("", "export")
	check.Equal(t, "exit and what else it says", ran{printed.code, "", printed.stderr}, ran{})
	check.Must[*inventoryfile.File](t)(inventoryfile.Read(strings.NewReader(printed.stdout)))
	check.Contains(t, printed.stdout, "a-secret")

	file := filepath.Join(t.TempDir(), "inventory.yaml")
	check.Equal(t, "a file that is written", given("", "export", "--output", file), ran{})
	started(t)
	check.Equal(t, "exit", given("", "apply", file).code, 0)
	check.Equal(t, "what is on the other server", given("", "export").stdout, printed.stdout)
	check.Contains(t, given("", "apply", file).stdout, "Nothing to change. ")
}

// There can be passwords in it, and there is one that was good before.
func TestAFileIsForWhoeverMadeItAndNeverHalfOfOne(t *testing.T) {
	folder := started(t)
	check.OK(t, os.WriteFile("inventory.yaml", []byte(strings.Repeat("longer than what comes\n", 100)), 0o600))
	check.OK(t, os.Chmod("inventory.yaml", 0o644))
	check.Equal(t, "a file that is written", given("", "export", "--output", "inventory.yaml"), ran{})
	info, err := os.Stat("inventory.yaml")
	check.OK(t, err)
	check.Equal(t, "who can read it", info.Mode().Perm(), os.FileMode(0o600))
	text, err := os.ReadFile("inventory.yaml")
	check.OK(t, err)
	check.Equal(t, "what is in it", string(text), given("", "export").stdout)

	// As root, this could be /dev/null.
	check.OK(t, os.Symlink("inventory.yaml", "link"))
	check.OK(t, os.Mkdir("folder", 0o700))
	for name, want := range map[string]string{
		"link": folder + "/link is not a file, so it stays what it is", "folder": "folder is not a file", "none/inventory.yaml": "no such file",
	} {
		r := given("", "export", "--output", name)
		check.Equal(t, "exit", r.code, exitFailed)
		check.Contains(t, r.stderr, want)
	}
	left, err := filepath.Glob(".netboot-*")
	check.OK(t, err)
	check.Equal(t, "what is left behind", len(left), 0)
}

func TestTheFileInTheDocsCanBeApplied(t *testing.T) {
	text, err := os.ReadFile("docs/inventory.md")
	check.OK(t, err)
	_, file, found := strings.Cut(string(text), "```yaml\nversion: 1\n")
	check.True(t, "there is one", found)
	file, _, _ = strings.Cut(file, "```")
	started(t)
	check.Equal(t, "exit", given("version: 1\nboot_entries: [{name: Debian 13, arch: x86_64, method: iso}]\n", "apply", "-").code, 0)
	check.Contains(t, given("version: 1\n"+file, "apply", "-").stdout, "added network Lab\nadded machine web01\n\n2 added.")
}

func TestApplyDoesWhatItIsAsked(t *testing.T) {
	started(t)
	was := given("", "export")
	// The flags can be behind the file as well, which is where somebody adds one.
	for _, args := range [][]string{{"--dry-run", "-"}, {"-", "--dry-run"}, {"-prune", "-", "-dry-run"}} {
		r := given(anInventory, append([]string{"apply"}, args...)...)
		check.Equal(t, "exit", r.code, 0)
		check.Contains(t, r.stdout, "add machine web01\n")
		check.Lacks(t, r.stderr, "was applied")
	}
	check.Equal(t, "what is here", given("", "export"), was)

	const none = "version: 1\nmachines: []\n"
	check.Contains(t, given(anInventory, "apply", "-").stdout, "so that none of them installs anything: web01.")
	check.Contains(t, given(none, "apply", "-").stdout, "With --prune they are removed:\n  machine: web01\n")
	check.Contains(t, given(none, "apply", "-", "--prune").stdout, "removed machine web01\n")
	check.Contains(t, given(anInventory, "apply", "-", "--install").stdout, "which wipes their disks: web01.")
}

func TestAFileThatIsRefused(t *testing.T) {
	started(t)
	was := given("", "export")
	check.OK(t, os.WriteFile("bad.yaml", []byte("version: 1\nmachines: [{name: a, group: x}, {name: b, group: x}]\n"), 0o600))
	r := given("", "apply", "bad.yaml")
	_, why, _ := strings.Cut(r.stderr, "\n") // The first line says where the inventory is.
	check.Equal(t, "what is said", ran{r.code, r.stdout, why}, ran{exitFailed, "", `netboot: bad.yaml cannot be applied, and nothing has been changed:
  machine a, group: There is no group called x.
  machine b, group: There is no group called x.
`})
	check.Equal(t, "what is here", given("", "export"), was)

	r = given("version: 1\nracks: []\n", "apply", "-")
	check.Contains(t, r.stderr, "netboot: what was piped in cannot be applied, and nothing has been changed:\n  line 2: ")
	r = given("", "apply", "none.yaml")
	check.Equal(t, "exit", r.code, exitFailed)
	check.Contains(t, r.stderr, "none.yaml: no such file")

	// Refused with what it comes from, and with how to have it.
	check.Equal(t, "exit", given(anInventory, "apply", "-", "--install").code, 0)
	r = given(strings.Replace(anInventory, "12:34:56", "12:34:57", 1), "apply", "-")
	check.Equal(t, "exit", r.code, exitFailed)
	check.Contains(t, r.stdout, "change machine web01: interfaces.eth0.mac\n")
	check.Contains(t, r.stderr, "\n  web01 would install the next time it boots, which wipes its disk\nIf that is what the file is for, add --install.\n")
}

func TestACommandThatIsGivenWrong(t *testing.T) {
	folder := nowhere(t)
	for want, args := range map[string][]string{
		"apply takes one file, or - for what is piped in":                          {"apply", "--dry-run"},
		"apply takes one file, or":                                                 {"apply", "a", "--prune", "b"},
		"apply: flag provided but not defined: -force":                             {"apply", "a", "--force"},
		"export takes the name of a file only after --output":                      {"export", "a"},
		"export: flag needs an argument: -output":                                  {"export", "--output"},
		"export: invalid value \"\" for flag -output: it takes the name of a file": {"export", "--output="},
	} {
		r := given("", args...)
		check.Equal(t, "exit and output", ran{r.code, r.stdout, ""}, ran{exitUsage, "", ""})
		check.Contains(t, r.stderr, "netboot: "+want)
		check.Contains(t, r.stderr, "\n\n"+usage)
	}
	for _, args := range [][]string{{"apply", "--help"}, {"apply", "a", "-h"}, {"export", "-h"}} {
		check.Equal(t, "help", given("", args...), ran{0, usage, ""})
	}
	left, err := os.ReadDir(folder)
	check.OK(t, err)
	check.Equal(t, "what is in the folder", len(left), 0)
}

// In the wrong folder, a new database would be a server with nothing on it, to which a file
// could be applied without anybody noticing.
func TestACommandMakesNoDatabase(t *testing.T) {
	folder := nowhere(t)
	both := func(want string) {
		t.Helper()
		for _, args := range [][]string{{"export"}, {"apply", "-"}} {
			r := given(anInventory, args...)
			check.Equal(t, "exit and output", ran{r.code, r.stdout, ""}, ran{exitFailed, "", ""})
			check.Contains(t, r.stderr, want)
		}
	}
	both("there is no database at " + filepath.Join(folder, "netboot.db") + ". Run this where the server runs")
	left, err := os.ReadDir(folder)
	check.OK(t, err)
	check.Equal(t, "what is in the folder", len(left), 0)

	// Nor does it change one that a server of another version may be running on.
	check.OK(t, os.WriteFile("netboot.db", nil, 0o600))
	both(filepath.Join(folder, "netboot.db") + ": this database is not up to date with this version of Netboot")

	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DB_PORT", "1")
	t.Setenv("DB_USER", "netboot")
	both("the database at 127.0.0.1:1 does not answer")
	t.Setenv("DB_USER", "")
	both("DB_USER has to be set")
}

func TestACommandThatCannotReadWhatTheServerHas(t *testing.T) {
	started(t)
	check.OK(t, os.Mkdir("data", 0o700))
	check.OK(t, os.WriteFile("data/catalogue.yaml", []byte("nothing: of the kind\n"), 0o600))
	check.Contains(t, given("", "export").stderr, "netboot: read which systems there are: ")
}

func TestACommandThatIsInterrupted(t *testing.T) {
	started(t)
	ctx, cancel := context.WithCancel(t.Context())
	check.Fails(t, withInventory(ctx, io.Discard, func(inventory *inventoryfile.Service, _ string) error {
		cancel()
		_, err := inventory.Export(ctx)
		return err
	}), "it was interrupted")
	check.Fails(t, export(ctx, nil, io.Discard, io.Discard), "it was interrupted")
}

func TestWhichServerItIs(t *testing.T) {
	folder := nowhere(t)
	in := func() string {
		t.Helper()
		where := ""
		check.OK(t, withInventory(t.Context(), io.Discard, func(_ *inventoryfile.Service, at string) error { where = at; return nil }))
		return where
	}

	// A service has its settings from systemd, and its files in a folder of its own.
	asService.settings, asService.folder = filepath.Join(folder, "netboot.env"), filepath.Join(folder, "service")
	database(t, filepath.Join(asService.folder, "netboot.db"))
	check.Equal(t, "that of a service without settings", in(), filepath.Join(asService.folder, "netboot.db"))
	t.Chdir(folder)
	database(t, filepath.Join(folder, "elsewhere", "of-the-service.db"))
	check.OK(t, os.WriteFile(asService.settings, []byte("DB_NAME="+filepath.Join(folder, "elsewhere", "of-the-service.db")+"\n"), 0o600))
	check.Equal(t, "that of a service", in(), filepath.Join(folder, "elsewhere", "of-the-service.db"))

	// What is in the folder comes before that, and what the environment says before either.
	unset(t)
	t.Chdir(folder)
	database(t, filepath.Join(folder, "netboot.db"))
	check.Equal(t, "that in the folder", in(), filepath.Join(folder, "netboot.db"))
	database(t, filepath.Join(folder, "other.db"))
	check.OK(t, os.WriteFile(".env", []byte("DB_NAME=other.db\n"), 0o600))
	check.Equal(t, "that of the .env in the folder", in(), filepath.Join(folder, "other.db"))
	t.Setenv("DB_NAME", "netboot.db")
	check.Equal(t, "that of the environment", in(), filepath.Join(folder, "netboot.db"))

	// Not everybody may have what the server has.
	if os.Geteuid() == 0 {
		return
	}
	const advice = "permission denied. Run this as root, or as the user that the server runs as\n"
	check.OK(t, os.Chmod("netboot.db", 0o400))
	check.Contains(t, given("", "export").stderr, advice)
	nowhere(t)
	asService.settings = filepath.Join(folder, "netboot.env")
	check.OK(t, os.Chmod(asService.settings, 0))
	check.Contains(t, given("", "export").stderr, asService.settings+": "+advice)
	nowhere(t)
	asService.folder = filepath.Join(folder, "service")
	check.OK(t, os.Chmod(asService.folder, 0))
	t.Cleanup(func() { _ = os.Chmod(asService.folder, 0o700) }) //nolint:gosec // a folder has to be entered
	check.Contains(t, given("", "export").stderr, advice)
}
