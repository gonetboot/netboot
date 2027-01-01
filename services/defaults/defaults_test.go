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

package defaults_test

import (
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

type changes = map[string]*string

func start(t *testing.T) (*defaults.Service, *gorm.DB) {
	t.Helper()
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	return defaults.New(gdb, testsupport.Logger()), gdb
}

func TestTheLogNamesThemAndNotTheirValues(t *testing.T) {
	t.Parallel()
	book := &logbook.Book{}
	service := defaults.New(testsupport.OpenDB(t), slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil))))
	_, err := service.Change(t.Context(), changes{"windows_admin_password": new("correct horse battery"), "packages": nil})
	check.OK(t, err)
	_, err = service.Change(t.Context(), changes{"disk_type": new("ssd")})
	check.Fails(t, err, "")
	lines, _ := book.Lines(logbook.Look{Limit: 10})
	check.Equal(t, "how many lines there are", len(lines), 1)
	check.Equal(t, "what it says", lines[0].Message+" "+lines[0].Details, `install defaults changed variables="packages, windows_admin_password"`)
}

func get(t *testing.T, s *defaults.Service) map[string]string {
	t.Helper()
	return check.Must[map[string]string](t)(s.Get(t.Context()))
}

func TestWhatEveryMachineIsToldIsKept(t *testing.T) {
	service, gdb := start(t)
	check.Equal(t, "what a new server tells them", get(t, service), map[string]string{})

	kept := check.Must[map[string]string](t)(service.Change(t.Context(), changes{"timezone": new(" Europe/Berlin "), "packages": new("htop")}))
	check.Equal(t, "what was kept", kept, map[string]string{"timezone": "Europe/Berlin", "packages": "htop"})
	kept = check.Must[map[string]string](t)(service.Change(t.Context(), changes{"packages": nil, "locale": nil, "motd": new("")}))
	want := map[string]string{"timezone": "Europe/Berlin", "motd": ""}
	check.Equal(t, "what is left of that, and what is new", kept, want)
	check.Equal(t, "what another server on the database reads", get(t, defaults.New(gdb, testsupport.Logger())), want)
}

func TestWhatIsWrongIsSaidUnderItsName(t *testing.T) {
	service, _ := start(t)
	_ = check.Must[map[string]string](t)(service.Change(t.Context(), changes{"packages": new("htop")}))
	_, err := service.Change(t.Context(), changes{"timezone": new("at noon"), "disk_type": new("ssd"), "my disk": new("sda"), "packages": nil})
	check.Field(t, err, "timezone", "timezone is the name of a time zone")
	check.Field(t, err, "disk_type", "disk_type is auto, nvme")
	check.Field(t, err, "my disk", "“my disk” can’t be the name of a variable")
	check.Equal(t, "how many are wrong", len(apierr.FieldsOf(err)), 3)

	_, err = service.Change(t.Context(), changes{"a": new(strings.Repeat("a", 40_000)), "b": new(strings.Repeat("b", 40_000))})
	check.Field(t, err, "variables", "All of them together are too long.")
	check.Equal(t, "what is kept after that", get(t, service), map[string]string{"packages": "htop"})
}

func TestWhatSeveralChangeAtOnceIsAllChanged(t *testing.T) {
	service, _ := start(t)
	want := map[string]string{"a": "1", "b": "1", "c": "1", "d": "1", "e": "1", "f": "1"}
	var wg sync.WaitGroup
	for name := range want {
		wg.Go(func() {
			if _, err := service.Change(t.Context(), changes{name: new("1")}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check.Equal(t, "all of them", get(t, service), want)
}

func TestAFaultOfTheDatabaseIsNoAnswer(t *testing.T) {
	service, gdb := start(t)
	faults := testsupport.FaultsIn(t, gdb)
	faults.Each(t, func() error {
		_, err := service.Change(t.Context(), changes{"packages": new("htop")})
		return err
	})
	faults.Each(t, func() error {
		_, err := service.Get(t.Context())
		return err
	})

	check.OK(t, gdb.Save(&models.Setting{Name: "install.variables", Value: "{"}).Error)
	_, err := service.Get(t.Context())
	check.Fails(t, err, "read the install defaults")
	_, err = service.Change(t.Context(), changes{"packages": nil})
	check.Fails(t, err, "read the install defaults")
}
