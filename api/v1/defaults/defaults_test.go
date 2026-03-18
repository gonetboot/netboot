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

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

const at = "/api/v1/settings/install"

type body = map[string]any

func TestAnOperatorSaysWhatEveryMachineIsGiven(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	check.Equal(t, "at first", apptest.Read[body](operator.Survive("GET", at, nil).Is(200)), body{"variables": body{}})
	saved := operator.Survive("PATCH", at, body{"variables": body{"timezone": "Europe/Berlin", "windows_admin_password": "correct horse battery"}})
	want := body{"variables": body{"timezone": "Europe/Berlin", "windows_admin_password": "correct horse battery"}}
	check.Equal(t, "what was saved", apptest.Read[body](saved.Is(200)), want)

	operator.Patch(at, body{"variables": body{"timezone": nil}}).Is(200)
	delete(want["variables"].(body), "timezone")
	check.Equal(t, "what is left", apptest.Read[body](operator.Get(at).Is(200)), want)

	wrong := apptest.Read[response.ErrorBody](operator.Patch(at, body{"variables": body{"timezone": "at noon"}}).Is(422))
	check.Contains(t, wrong.Fields["timezone"], "is the name of a time zone")
	operator.Patch(at, "nonsense").Is(400)
}
