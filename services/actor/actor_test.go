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

package actor_test

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestEveryLineSaysWhoItIsFor(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	plain := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey || a.Key == slog.LevelKey {
			return slog.Attr{}
		}
		return a
	}}
	log := slog.New(actor.Named(slog.NewTextHandler(&out, plain)))
	alice := actor.With(t.Context(), actor.Actor{User: "alice"})
	script := actor.With(alice, actor.Actor{User: "ben", Token: "Rack labels"})

	log.InfoContext(t.Context(), "starting")
	log.With("machine", "web-01").InfoContext(alice, "changed", "id", 3)
	log.InfoContext(script, "added")
	log.WithGroup("tftp").InfoContext(alice, "stopped")
	check.Equal(t, "what was logged", out.String(), `msg=starting
msg=changed machine=web-01 id=3 by=alice
msg=added by=ben through="Rack labels"
msg=stopped tftp.by=alice
`)
	check.Equal(t, "who a script is", actor.From(script), actor.Actor{User: "ben", Token: "Rack labels"})
	check.Equal(t, "who the server is", actor.From(t.Context()), actor.Actor{})
}
