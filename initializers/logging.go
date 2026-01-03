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

package initializers

import (
	"io"
	"log/slog"

	"github.com/gonetboot/netboot/config"
)

// NewLogger makes the logger, and the one for whatever cannot be handed it: a library that
// logs by itself comes out the same way.
//
// It writes to one stream, which is standard output. How bad a line is, its level says.
func NewLogger(cfg config.Log, out io.Writer) *slog.Logger {
	options := &slog.HandlerOptions{
		Level: cfg.Level,
		// Where in the code a line comes from is of use to whoever is looking for a fault,
		// and that is when they ask for debug.
		AddSource: cfg.Level <= slog.LevelDebug,
	}
	var handler slog.Handler = slog.NewTextHandler(out, options)
	if cfg.JSON {
		handler = slog.NewJSONHandler(out, options)
	}
	log := slog.New(handler)
	slog.SetDefault(log)
	return log
}
