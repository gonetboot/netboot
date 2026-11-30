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

// Command server is Netboot for the tests that need a whole one, which are those in a browser and
// those with real machines. It is no part of a release.
//
// No machine on the network of whoever runs a test may ever hear from it. So TFTP and DHCP are
// answered where only this computer can ask, on ports that are free, and not where every machine
// does. It also fetches systems from this computer, because the mirror of a test is there, and has
// the newest list of them where NEWEST_LIST says. All the rest is as it is in the server itself.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/gonetboot/netboot/app"
	"github.com/gonetboot/netboot/build"
	"github.com/gonetboot/netboot/config"
)

const nobody = "127.0.0.1:0"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cfg := config.Load()
	cfg.Ports = config.Ports{TFTP: nobody, DHCP: nobody, DHCPProxy: nobody, HTTPS: nobody}
	cfg.FetchFromHere, cfg.NewestList = true, os.Getenv("NEWEST_LIST")
	err := cfg.Validate()
	if err == nil {
		err = app.Serve(ctx, cfg, app.Built{Version: "test", Interface: build.Interface(), WindowsPE: build.WindowsPE()}, os.Stdout)
	}
	if err != nil {
		stop()
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
