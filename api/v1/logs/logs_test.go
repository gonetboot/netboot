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

package logs_test

import (
	"io"
	"log/slog"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/testsupport/check"
)

type lines struct {
	Items []struct{ Level, Message, Details string }
	Bad   int
}

func TestTheLogCanBeRead(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	log := slog.New(server.Log.Keep(slog.NewTextHandler(io.Discard, nil)))
	logbook.Boots(log).Info("a machine asked to boot", "machine", "web-01")
	log.Warn("a machine has no address", "machine", "web-02")
	log.Info("request", "path", "/")
	admin := server.As(models.RoleAdmin)

	for query, want := range map[string][]string{
		"":                              {"a machine has no address", "a machine asked to boot"},
		"?level=warn":                   {"a machine has no address"},
		"?search=WEB-01":                {"a machine asked to boot"},
		"?boots=true":                   {"a machine asked to boot"},
		"?requests=true":                {"request", "a machine has no address", "a machine asked to boot"},
		"?search=nothing&level=warn":    {},
		"?search=web&requests=nonsense": {"a machine has no address", "a machine asked to boot"},
	} {
		got := apptest.Read[lines](admin.Get("/api/v1/logs" + query).Is(200))
		messages := []string{}
		for _, item := range got.Items {
			messages = append(messages, item.Message)
		}
		check.Equal(t, query, messages, want)
	}
	first := apptest.Read[lines](admin.Get("/api/v1/logs").Is(200))
	check.Equal(t, "what a line is", first.Items[0], struct{ Level, Message, Details string }{"warn", "a machine has no address", "machine=web-02"})
	check.Equal(t, "how much of it is bad", first.Bad, 1)
}
