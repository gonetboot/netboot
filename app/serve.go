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

package app

import (
	"context"
	"io"
	"runtime"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/initializers"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/services/settings"
)

// Serve opens the database, brings it up to date, and runs a server on it until ctx is done. What
// it logs goes to out.
func Serve(ctx context.Context, cfg config.Config, built Built, out io.Writer) error {
	log, book := initializers.NewLogger(cfg.LogJSON, out)
	book.Level.Set(settings.Before(cfg.Settings).LogLevel)
	log.Info("starting", "version", built.Version, "go", runtime.Version())

	gdb, err := initializers.InitDatabase(ctx, cfg.Database, log)
	if err != nil {
		return err
	}
	defer initializers.CloseDatabase(gdb)
	if err := migrations.Up(ctx, gdb, log); err != nil {
		return err
	}
	server, err := New(ctx, cfg, built, gdb, log, book)
	if err != nil {
		return err
	}
	return server.Run(ctx)
}
