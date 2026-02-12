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
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestWhatEveryMachineIsToldIsKept(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	service := defaults.New(gdb)
	check.Equal(t, "what a new server tells them", check.Must[map[string]string](t)(service.Get(t.Context())), map[string]string{})

	kept := check.Must[map[string]string](t)(service.Set(t.Context(), map[string]string{"timezone": " Europe/Berlin ", "packages": "htop"}))
	want := map[string]string{"timezone": "Europe/Berlin", "packages": "htop"}
	check.Equal(t, "what was kept", kept, want)
	check.Equal(t, "what another server on the database reads", check.Must[map[string]string](t)(defaults.New(gdb).Get(t.Context())), want)

	_, err := service.Set(t.Context(), map[string]string{"timezone": "at noon"})
	check.Field(t, err, "variables", "timezone is the name of a time zone")
	check.Equal(t, "what is kept after that", check.Must[map[string]string](t)(service.Get(t.Context())), want)

	_ = check.Must[map[string]string](t)(service.Set(t.Context(), nil))
	check.Equal(t, "what is left without any", check.Must[map[string]string](t)(service.Get(t.Context())), map[string]string{})
}

func TestAFaultOfTheDatabaseIsNoAnswer(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	service := defaults.New(gdb)
	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		if _, err := service.Set(t.Context(), map[string]string{"packages": "htop"}); err != nil {
			return err
		}
		_, err := service.Get(t.Context())
		return err
	})

	check.OK(t, gdb.Save(&models.Setting{Name: "install.variables", Value: "{"}).Error)
	_, err := service.Get(t.Context())
	check.Fails(t, err, "read the install defaults")
}
