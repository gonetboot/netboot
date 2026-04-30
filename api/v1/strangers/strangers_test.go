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

package strangers_test

import (
	"testing"
	"time"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type body = map[string]any

func TestMachinesThatNobodyHasAdded(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	operator := server.As(models.RoleOperator)
	const path = "/api/v1/strangers"
	check.Equal(t, "without any", string(operator.Get(path).Is(200).Body), `{"items":[]}`)

	at := db.Now()
	for i, mac := range []models.MAC{"9c:6b:00:1e:42:a7", "9c:6b:00:1e:42:b1", "9c:6b:00:1e:42:c4"} {
		one := models.Stranger{MAC: mac, Times: i + 1, FirstAt: at.Add(-time.Hour), LastAt: at.Add(time.Duration(i) * time.Second)}
		if i == 0 {
			one.Address = seed.IP("198.51.100.151")
		}
		check.OK(t, server.DB.Create(&one).Error)
	}
	all := apptest.Read[response.List[body]](server.As(models.RoleViewer).Survive("GET", path, nil).Is(200)).Items
	check.Equal(t, "the last to ask comes first", []any{all[0]["mac"], all[1]["mac"], all[0]["address"], all[0]["times"]},
		[]any{"9c:6b:00:1e:42:c4", "9c:6b:00:1e:42:b1", "", 3.0})
	check.Equal(t, "what there is to know of one", all[2], body{
		"mac": "9c:6b:00:1e:42:a7", "address": "198.51.100.151", "times": 1.0,
		"first_at": at.Add(-time.Hour).Format("2006-01-02T15:04:05.999Z"), "last_at": at.Format("2006-01-02T15:04:05.999Z"),
	})

	operator.Survive("DELETE", path+"/9C-6B-00-1E-42-C4", nil).Is(204)
	operator.Delete(path + "/9c:6b:00:1e:42:c4").Is(404)
	operator.Delete(path + "/c4").Is(400)
	operator.Post("/api/v1/machines", body{"name": "web01", "interfaces": []body{{"mac": "9c:6b:00:1e:42:b1"}}}).Is(201)
	all = apptest.Read[response.List[body]](operator.Get(path).Is(200)).Items
	check.Equal(t, "who is left", []any{len(all), all[0]["mac"]}, []any{1, "9c:6b:00:1e:42:a7"})
}
