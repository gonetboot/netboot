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
	"fmt"
	"log/slog"
	"net/netip"
	"path/filepath"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/inventoryfile"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/settings"
)

// Inventory is the inventory of a server as a file, for a command that works beside that server.
func Inventory(ctx context.Context, cfg config.Config, gdb *gorm.DB, log *slog.Logger) (*inventoryfile.Service, error) {
	set, err := settings.New(ctx, gdb, cfg.Settings, log)
	if err != nil {
		return nil, err
	}
	files, err := library.Load()
	if err != nil {
		return nil, fmt.Errorf("read the starter files: %w", err)
	}
	systems, err := catalogue.Load(filepath.Join(cfg.DataDir, "catalogue.yaml"))
	if err != nil {
		return nil, fmt.Errorf("read which systems there are: %w", err)
	}
	return inventoryfile.New(gdb, log, files, systems, func() []netip.Addr { return ownAddresses(set, log) }), nil
}
