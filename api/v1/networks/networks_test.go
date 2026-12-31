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

package networks_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type body = map[string]any

// All of them are among the addresses that are kept for examples, so that no address of the
// computer these tests run on is one of them.
const (
	path   = "/api/v1/networks"
	subnet = "198.51.100.0/24"
)

func TestAnOperatorKeepsTheNetworks(t *testing.T) {
	t.Parallel()
	server := apptest.StartWith(t, map[string]string{"public_url": "http://198.51.100.5:8080"})
	operator, viewer := server.As(models.RoleOperator), server.As(models.RoleViewer)

	made := apptest.Read[body](operator.Survive("POST", path, body{
		"name": "Servers", "comment": "Racks 1 to 4", "subnet": subnet, "gateway": "198.51.100.1",
		"name_servers": []string{"198.51.100.53"}, "domain": "example.net", "mtu": 9000,
		"range_from": "198.51.100.150", "range_to": "198.51.100.199",
	}).Is(201))
	check.Equal(t, "what was made", made, body{
		"id": made["id"], "name": "Servers", "comment": "Racks 1 to 4", "subnet": subnet, "gateway": "198.51.100.1",
		"name_servers": []any{"198.51.100.53"}, "domain": "example.net", "mtu": 9000.0,
		"range_from": "198.51.100.150", "range_to": "198.51.100.199",
	})
	refused := apptest.Read[response.ErrorBody](operator.Post(path, body{"name": "servers", "subnet": "198.51.100.128/25"}).Is(422))
	check.Contains(t, refused.Fields["name"], "called Servers already")
	check.Contains(t, refused.Fields["subnet"], "overlaps Servers")

	at := fmt.Sprint(path, "/", made["id"])
	row := &models.Network{ID: uint64(made["id"].(float64))}
	web := seed.Machine(t, server.DB, "web01", seed.On("eno1", "02:00:00:00:00:01", "198.51.100.21"))
	given := seed.Lease(t, server.DB, row, "198.51.100.150", "9c:6b:00:1e:42:a7", func(l *models.Lease) { l.Hostname = "printer" })
	aside := seed.Lease(t, server.DB, row, "198.51.100.158", "", func(l *models.Lease) { l.State = models.LeaseAside })

	list := apptest.Read[response.List[body]](viewer.Survive("GET", path, nil).Is(200))
	of := func(address, kind string, machine any) body {
		return body{"address": address, "kind": kind, "machine_id": machine}
	}
	check.Equal(t, "the addresses that are in use", list.Items[0]["addresses"], []any{
		of("198.51.100.0", "network", nil), of("198.51.100.1", "gateway", nil), of("198.51.100.5", "server", nil),
		of("198.51.100.21", "machine", float64(web.ID)), of("198.51.100.53", "name_server", nil),
		of("198.51.100.150", "lease", nil), of("198.51.100.158", "aside", nil), of("198.51.100.255", "broadcast", nil),
	})

	one := apptest.Read[struct {
		Name      string
		Addresses []body
	}](viewer.Survive("GET", at, nil).Is(200))
	check.Equal(t, "the machine that has one", one.Addresses[3]["machine"].(body)["name"], "web01")
	check.Equal(t, "and its MAC", one.Addresses[3]["mac"], "02:00:00:00:00:01")
	check.Equal(t, "somebody else", []any{one.Addresses[5]["mac"], one.Addresses[5]["hostname"], one.Addresses[5]["lease_id"], one.Addresses[5]["machine"]},
		[]any{"9c:6b:00:1e:42:a7", "printer", float64(given.ID), nil})
	check.Equal(t, "until when", one.Addresses[5]["until"], given.ExpiresAt.Format("2006-01-02T15:04:05.999Z"))

	free := func(query string) response.List[string] {
		return apptest.Read[response.List[string]](viewer.Survive("GET", at+"/free"+query, nil).Is(200))
	}
	check.Equal(t, "the next free one", free("").Items, []string{"198.51.100.2"})
	check.Equal(t, "three of them", free("?count=3").Items, []string{"198.51.100.2", "198.51.100.3", "198.51.100.4"})
	check.Equal(t, "all of them", len(free("?count=1000").Items), 254-6)
	check.Equal(t, "after another one", free("?after=198.51.100.20").Items, []string{"198.51.100.22"})
	web.GroupID = &seed.Group(t, server.DB, "Web servers").ID
	check.OK(t, server.DB.Omit("Interfaces").Save(web).Error)
	check.Equal(t, "beside those of a group", free(fmt.Sprint("?group_id=", *web.GroupID)).Items, []string{"198.51.100.22"})
	viewer.Get(at + "/free?after=x").Is(400)
	viewer.Get(at + "/free?group_id=x").Is(400)

	operator.Survive("DELETE", fmt.Sprint(at, "/leases/", aside.ID), nil).Is(204)
	operator.Delete(fmt.Sprint(at, "/leases/", given.ID)).Is(404)

	changed := apptest.Read[body](operator.Survive("PATCH", at, body{"range_from": "", "range_to": "", "name_servers": []string{}}).Is(200))
	check.Equal(t, "it gives out none now", []any{changed["range_from"], changed["range_to"], changed["name_servers"]}, []any{"", "", []any{}})
	check.Equal(t, "and is otherwise as it was", []any{changed["name"], changed["gateway"]}, []any{"Servers", "198.51.100.1"})

	kept := apptest.Read[response.ErrorBody](operator.Delete(at).Is(409))
	check.Equal(t, "what kind of refusal it is", kept.Code, apierr.CodeInUse)
	check.Contains(t, kept.Error, "Servers still has web01 on it.")
	check.OK(t, server.DB.Delete(web).Error)
	operator.Survive("DELETE", at, nil).Is(204)
	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		operator.Do(method, at, body{}).Is(404)
	}
	viewer.Get(at + "/free").Is(404)
}

func TestHowManyFreeAddressesAreTold(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	network := seed.Network(t, server.DB, "Campus", "198.18.0.0/22")
	viewer := server.As(models.RoleViewer)
	for query, count := range map[string]int{
		"": 1, "?count=1": 1, "?count=7": 7, "?count=1000": 1000, "?count=1001": 1000,
		"?count=0": 1, "?count=-7": 1, "?count=all": 1,
	} {
		free := apptest.Read[response.List[string]](viewer.Get(fmt.Sprintf("%s/%d/free%s", path, network.ID, query)).Is(200))
		check.Equal(t, "how many with "+query, len(free.Items), count)
	}
}

func TestWhatIsNotANetworkIsRefused(t *testing.T) {
	t.Parallel()
	operator := apptest.Start(t).As(models.RoleOperator)
	for _, answer := range []*apptest.Answer{
		operator.Get(path + "/x"), operator.Delete(path + "/0"), operator.Patch(path+"/x", body{}), operator.Get(path + "/x/free"),
		operator.Delete(path + "/x/leases/1"), operator.Delete(path + "/1/leases/x"),
		operator.Post(path, "nonsense"), operator.Patch(path+"/1", "nonsense"), operator.Patch(path+"/1", body{"range_start": ""}),
	} {
		answer.Is(400)
	}
	wrong := apptest.Read[response.ErrorBody](operator.Post(path, `{"name": "Lab", "mtu": "large"}`).Is(422))
	check.Equal(t, "what is wrong", wrong.Fields, map[string]string{"mtu": "This has to be a number."})
}
