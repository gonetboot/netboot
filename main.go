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

// Command netboot boots and installs machines over the network.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
	_ "time/tzdata" // An image with nothing in it but this program has no time zones.

	"github.com/gonetboot/netboot/app"
	"github.com/gonetboot/netboot/build"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/initializers"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/services/settings"
)

// Version is put here when a release is built, with -ldflags "-X main.Version=...".
var Version = "dev"

const usage = `netboot boots and installs machines over the network.

Usage:
  netboot                 run the server
  netboot healthcheck     ask the server running here whether it is well
  netboot --version       say which version this is
  netboot --help          say this

What can be set is set in the environment, or in a file called .env in the folder it is
started in. .env.example has all of it.
`

// What a command that did not work exits with.
const (
	exitFailed = 1
	exitUsage  = 2
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	var err error
	switch command {
	case "":
		err = serve(ctx, stdout)
	case "healthcheck":
		err = healthcheck(ctx)
	case "--version", "-v", "version":
		_, err = fmt.Fprintf(stdout, "netboot %s (%s, %s/%s)\n", Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	case "--help", "-h", "help":
		_, err = fmt.Fprint(stdout, usage)
	default:
		_, _ = fmt.Fprintf(stderr, "netboot: there is no command %q\n\n%s", command, usage)
		return exitUsage
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "netboot: %v\n", err)
		return exitFailed
	}
	return 0
}

// configuration is what the server is told, by the environment and the .env file.
func configuration() (config.Config, error) {
	if err := initializers.LoadEnv(".env"); err != nil {
		return config.Config{}, err
	}
	cfg := config.Load()
	return cfg, errors.Join(cfg.Validate(), settings.Check(cfg.Settings))
}

// serve runs the server until ctx is done.
func serve(ctx context.Context, stdout io.Writer) error {
	cfg, err := configuration()
	if err != nil {
		return err
	}
	log, book := initializers.NewLogger(cfg.LogJSON, stdout)
	book.Level.Set(settings.Before(cfg.Settings).LogLevel)
	log.Info("starting", "version", Version, "go", runtime.Version())

	gdb, err := initializers.InitDatabase(ctx, cfg.Database, log)
	if err != nil {
		return err
	}
	defer func() {
		if pool, err := gdb.DB(); err == nil {
			_ = pool.Close()
		}
	}()
	if err := migrations.Up(ctx, gdb, log); err != nil {
		return err
	}

	built := app.Built{Version: Version, Interface: build.Interface(), WindowsPE: build.WindowsPE()}
	server, err := app.New(ctx, cfg, built, gdb, log, book)
	if err != nil {
		return err
	}
	return server.Run(ctx)
}

// healthcheck asks the server running here whether it is well. It is for the container image,
// which has nothing in it but this program, and so nothing else that could ask.
func healthcheck(ctx context.Context) error {
	cfg, err := configuration()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+reachable(cfg.Addr)+"/health", http.NoBody)
	if err != nil {
		return err
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %s", answer.Status)
	}
	return nil
}

// reachable is where a server that listens on addr can be reached from here. One that listens
// on every address this machine has is reached at its own.
func reachable(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if ip := net.ParseIP(host); host == "" || ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
