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

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gonetboot/netboot/app"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/initializers"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/services/actor"
	"github.com/gonetboot/netboot/services/inventoryfile"
)

// asService is where a server has its settings, and the folder it runs in, when it is installed
// as a service. .deploy/netboot.service has them as well.
var asService = struct{ settings, folder string }{"/etc/netboot/netboot.env", "/var/lib/netboot"}

// misused is what is wrong with how a command was given.
type misused string

func (m misused) Error() string { return string(m) }

// export writes the inventory as a file.
func export(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var output string
	flags := flag.NewFlagSet("export", flag.ContinueOnError)
	flags.Func("output", "", func(name string) (err error) {
		if name == "" || name == "-" {
			return errors.New("it takes the name of a file, and without it the terminal has it")
		}
		output, err = filepath.Abs(name) // because the server may well be set up in another folder
		return err
	})
	if files, err := arguments(flags, args); err != nil {
		return err
	} else if files != nil {
		return misused("export takes the name of a file only after --output")
	}

	var text bytes.Buffer
	err := withInventory(ctx, stderr, func(inventory *inventoryfile.Service, _ string) error {
		file, err := inventory.Export(ctx)
		if err != nil {
			return err
		}
		return file.Write(&text)
	})
	if err != nil {
		return err
	}
	if output != "" {
		return replace(output, text.Bytes())
	}
	_, err = text.WriteTo(stdout)
	return err
}

// replace has a file be what it is given, which only its owner can read. Until all of that is
// on the disk the file stays what it was.
func replace(name string, text []byte) error {
	if was, err := os.Lstat(name); err == nil && !was.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file, so it stays what it is", name)
	}
	file, err := os.CreateTemp(filepath.Dir(name), ".netboot-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }() // which has its own name by then, if all went well
	_, err = file.Write(text)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}

// apply has the inventory be what a file says.
func apply(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	var options inventoryfile.Options
	flags := flag.NewFlagSet("apply", flag.ContinueOnError)
	flags.BoolVar(&options.DryRun, "dry-run", false, "")
	flags.BoolVar(&options.Prune, "prune", false, "")
	flags.BoolVar(&options.Install, "install", false, "")
	files, err := arguments(flags, args)
	if err != nil {
		return err
	}
	if len(files) != 1 {
		return misused("apply takes one file, or - for what is piped in")
	}
	name := files[0]
	if name == "-" {
		name = "what was piped in"
	} else {
		opened, err := os.Open(name) //nolint:gosec // it is the one that somebody asks for
		if err != nil {
			return err
		}
		defer func() { _ = opened.Close() }()
		stdin = opened
	}

	file, err := inventoryfile.Read(stdin)
	if err == nil {
		ctx = actor.With(ctx, actor.Actor{User: "netboot apply"})
		err = withInventory(ctx, stderr, func(inventory *inventoryfile.Service, where string) error {
			_, _ = fmt.Fprintf(stderr, "The inventory is in %s.\n", where)
			report, err := inventory.Apply(ctx, file, options)
			if report != nil {
				_, _ = fmt.Fprint(stdout, report)
			}
			return err
		})
	}
	if err == nil {
		return nil
	}
	why := name + " cannot be applied, and nothing has been changed:\n  " + strings.ReplaceAll(err.Error(), "\n", "\n  ")
	if _, would := errors.AsType[inventoryfile.WouldInstall](err); would {
		why += "\nIf that is what the file is for, add --install."
	}
	return errors.New(why)
}

// arguments is what a command is given beside its flags, which can be anywhere among it.
func arguments(flags *flag.FlagSet, args []string) (others []string, err error) {
	flags.SetOutput(io.Discard)
	for {
		if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
			return nil, err
		} else if err != nil {
			return nil, misused(flags.Name() + ": " + err.Error())
		}
		if flags.NArg() == 0 {
			return others, nil
		}
		others, args = append(others, flags.Arg(0)), flags.Args()[1:]
	}
}

// withInventory does something with the inventory of the server that is set up here, and says
// where that is. The server can be running. Its database has to be there and up to date, which
// only the server itself sees to.
func withInventory(ctx context.Context, stderr io.Writer, do func(inventory *inventoryfile.Service, where string) error) (err error) {
	defer func() {
		if err != nil && ctx.Err() != nil {
			err = errors.New("it was interrupted")
		} else if errors.Is(err, fs.ErrPermission) {
			err = fmt.Errorf("%w. Run this as root, or as the user that the server runs as", err)
		}
	}()
	cfg, err := serverHere()
	if err != nil {
		return err
	}
	where := fmt.Sprintf("the database %s on %s", cfg.Database.Name, cfg.Database.Host)
	if cfg.Database.Engine == db.SQLite {
		if where, err = filepath.Abs(cfg.Database.Name); err != nil {
			return err
		}
	}

	gdb, err := initializers.FindDatabase(ctx, cfg.Database)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("there is no database at %s. Run this where the server runs: in the same folder, or with the same DB_NAME", where)
	}
	if err != nil {
		return err
	}
	defer initializers.CloseDatabase(gdb)
	if err := migrations.Current(gdb); err != nil {
		return fmt.Errorf("%s: %w", where, err)
	}
	log, _ := initializers.NewLogger(cfg.LogJSON, stderr)
	inventory, err := app.Inventory(ctx, cfg, gdb, log)
	if err != nil {
		return err
	}
	return do(inventory, where)
}

// serverHere is the configuration of the server that is set up here: in this folder, or else as
// a service. That one has its settings from systemd, and nobody on a terminal does.
func serverHere() (config.Config, error) {
	cfg, err := configuration()
	if err != nil || os.Getenv("DB_DRIVER") != "" || os.Getenv("DB_NAME") != "" {
		return cfg, err
	}
	if _, err := os.Stat(cfg.Database.Name); err == nil {
		return cfg, nil
	}
	if err := initializers.LoadServiceEnv(asService.settings); err != nil {
		return cfg, err
	}
	if err := os.Chdir(asService.folder); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return cfg, err
	}
	return configuration()
}
