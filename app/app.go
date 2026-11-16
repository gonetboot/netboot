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

// Package app puts the server together. Everything it consists of is made in New, in order,
// and handed what it needs, so what depends on what can be read there. There is no service
// anywhere that can be had without being handed it.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/api"
	bootapi "github.com/gonetboot/netboot/api/boot"
	"github.com/gonetboot/netboot/api/metrics"
	"github.com/gonetboot/netboot/api/ui"
	v1 "github.com/gonetboot/netboot/api/v1"
	"github.com/gonetboot/netboot/api/v1/general"
	"github.com/gonetboot/netboot/api/v1/preview"
	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/services/drivers"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/fetch"
	"github.com/gonetboot/netboot/services/formats"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/leases"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/machines"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/overview"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/render"
	"github.com/gonetboot/netboot/services/search"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin/secret"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/strangers"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/services/ways"
)

// App is a server, put together and not yet listening.
type App struct {
	cfg    config.Config
	log    *slog.Logger
	engine *gin.Engine

	accounts    *accounts.Service
	ways        *ways.Service
	history     *history.Service
	leases      *leases.Service
	media       *media.Service
	settings    *settings.Service
	templates   *templates.Service
	networkBoot *networkboot.Service

	stopFor time.Duration
}

// Built is what was put into the program when it was compiled. Either folder can be empty, for
// a server does without what is in it.
type Built struct {
	Version   string
	Interface fs.FS // the web interface
	WindowsPE fs.FS // what Windows PE is given along
}

// New puts a server together, on a database that is up to date. The book is what keeps the
// last lines of the log.
func New(ctx context.Context, cfg config.Config, built Built, gdb *gorm.DB, log *slog.Logger, book *logbook.Book) (*App, error) {
	set, err := settings.New(ctx, gdb, log)
	if err != nil {
		return nil, err
	}
	set.Tell(func(now settings.Values) { book.Level.Set(now.LogLevel) })

	box, err := secret.New(cfg.EncryptionKey, cfg.DataDir, log)
	if err != nil {
		return nil, err
	}
	others := ways.New(set, box, log)

	web, err := ui.New(built.Interface)
	if err != nil {
		return nil, fmt.Errorf("read the web interface: %w", err)
	}
	if !web.Built() {
		log.Warn("this server was built without its web interface: make build builds both")
	}

	files, err := library.Load()
	if err != nil {
		return nil, fmt.Errorf("read the starter files: %w", err)
	}
	known, err := directives.Load(files)
	if err != nil {
		return nil, fmt.Errorf("read what an answer file can say: %w", err)
	}
	store, err := media.OpenStore(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open the folder for the files that machines fetch: %w", err)
	}
	added, err := drivers.Open(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open the folder for the drivers of Windows: %w", err)
	}
	systems, err := catalogue.Load(filepath.Join(store.Data, "catalogue.yaml"))
	if err != nil {
		return nil, fmt.Errorf("read which systems there are: %w", err)
	}

	counted := metrics.New(built.Version, log)
	own := func() []netip.Addr { return ownAddresses(set, log) }
	doing, installing, unknown := states.New(gdb), installs.New(gdb, log), strangers.New(gdb, log)
	boots, on := entries.New(gdb, log, doing), networks.New(gdb, log, doing, own)
	plans, answers := plan.New(gdb), templates.New(gdb, log, files)
	grouped := groups.New(gdb, log, doing, installing)
	kept := media.New(media.Deps{
		DB: gdb, Log: log, Store: store, Fetch: fetch.New(cfg.FetchFromHere), Catalogue: systems,
		Entries: boots, Templates: answers, Machines: doing,
	})
	everything := overview.New(gdb, doing, grouped, unknown, kept)
	addresses := leases.New(gdb, log, own)
	renderer := render.New(answers.Snippet)
	writer := boot.New(plans, renderer, store.Editions, store.NetworkDrivers, added.With, built.WindowsPE)
	engine, machinesOnly := newEngine(set, log, counted, web), newEngine(set, log, counted, web)
	a := &App{
		cfg:       cfg,
		log:       log,
		engine:    engine,
		accounts:  accounts.New(gdb, log, others.Directory()),
		ways:      others,
		history:   history.New(gdb, doing),
		leases:    addresses,
		media:     kept,
		settings:  set,
		templates: answers,
		networkBoot: networkboot.New(networkboot.Options{
			DB: gdb, Log: log, Settings: set, Addresses: addresses, Installs: installing, Strangers: unknown,
			TFTPAddr: cfg.Ports.TFTP, DHCPAddr: cfg.Ports.DHCP, ProxyAddr: cfg.Ports.DHCPProxy,
			Dir: store.Media, Addr: cfg.Addr, HTTP: func() *http.Server { return newServer(machinesOnly, log) },
			HTTPS: func() *http.Server { return newServer(engine, log) }, HTTPSAddr: cfg.Ports.HTTPS, Box: box,
			Own: func() []netip.Addr { return computerAddresses(log) },
		}),
		stopFor: stopFor,
	}
	counted.Follow(everything, a.networkBoot)
	deps := api.Deps{
		Version: built.Version,
		DB:      gdb,
		Metrics: counted,
		UI:      web,
		Boot:    bootapi.NewHandler(installing, unknown, writer, a.networkBoot),
		HTTPSAt: a.networkBoot.HTTPSAt,
		V1: v1.Deps{
			Accounts:    a.accounts,
			Ways:        others,
			Defaults:    defaults.New(gdb, log),
			Drivers:     added,
			Editions:    store.Editions,
			Entries:     boots,
			Formats:     formats.New(known, renderer, answers),
			Groups:      grouped,
			History:     a.history,
			Installs:    installing,
			Machines:    machines.New(gdb, log, doing, on, plans),
			Media:       a.media,
			Networks:    on,
			Overview:    everything,
			Plans:       plans,
			Preview:     preview.New(writer, a.networkBoot),
			Search:      search.New(gdb, doing, answers),
			States:      doing,
			Strangers:   unknown,
			Templates:   answers,
			Settings:    set,
			NetworkBoot: a.networkBoot,
			Log:         book,
			Server: general.Server{
				Version: built.Version, StartedAt: db.Now(), Address: cfg.Addr, Engine: cfg.Database.Brand, Database: cfg.Database.Name,
				Files: store.Data, Images: store.ByHand,
			},
		},
	}
	api.RegisterRoutes(a.engine, deps)
	api.RegisterForMachines(machinesOnly, deps)
	return a, nil
}

// newEngine sets what every request goes through, and in which order:
//
//	TrustProxies  first, because what follows goes by the address it settles on
//	Begin         next, because what follows logs with the logger it makes
//	Log, Count    around Recover, so that a panic is logged and counted as the error it is
//	Recover       before anything that could panic
//	Secure        before anything writes
func newEngine(set *settings.Service, log *slog.Logger, counted *metrics.Metrics, web *ui.UI) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(
		middlewares.TrustProxies(func() []netip.Prefix { return set.Now().TrustedProxies }),
		middlewares.Begin(log),
		middlewares.Log(func() bool { return set.Now().LogRequests }, "/health", "/metrics", "/api/v1/logs", "/api/v1/media", "/api/v1/media/bootloaders",
			"/api/v1/formats/:format/read", "/api/v1/formats/:format/place", "/api/v1/formats/:format/take-out", "/api/v1/templates/:id/preview"),
		counted.Count(),
		middlewares.Recover(),
		middlewares.Secure(web.Policy()),
	)

	// Otherwise a wrong method would get the page of the interface.
	engine.HandleMethodNotAllowed = true
	engine.NoMethod(func(c *gin.Context) {
		response.Fail(c, apierr.NoMethod("%s is not something that this address does.", c.Request.Method))
	})

	// Gin trusts every proxy until it is told not to. TrustProxies does this for it.
	if err := engine.SetTrustedProxies(nil); err != nil {
		panic(err) // It only fails to read a list, and there is none.
	}
	return engine
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.engine.ServeHTTP(w, r) }

// Routes is every address this server answers at, for the test that says who may use each.
func (a *App) Routes() gin.RoutesInfo { return a.engine.Routes() }

const (
	// stopFor is how long requests that are being answered, and files that are being sent, get
	// to finish when the server is told to stop.
	stopFor = 20 * time.Second

	// Nothing keeps a connection that says nothing, and nothing is slower than two minutes.
	// Handlers that send images set their own limit.
	headerFor = 10 * time.Second
	readFor   = 30 * time.Second
	writeFor  = 2 * time.Minute
	idleFor   = 2 * time.Minute
)

func newServer(handler http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: headerFor,
		ReadTimeout:       readFor,
		WriteTimeout:      writeFor,
		IdleTimeout:       idleFor,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
}

// Run serves until ctx is done, and then finishes what it is in the middle of.
func (a *App) Run(ctx context.Context) error {
	if err := a.templates.Bring(ctx); err != nil {
		return err
	}
	server := newServer(a, a.log)
	server.Addr = a.cfg.Addr

	group, stopping := errgroup.WithContext(ctx)
	group.Go(func() error {
		a.log.Info("listening", "addr", a.cfg.Addr)
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})
	group.Go(func() error {
		a.keepUp(stopping)
		return nil
	})
	group.Go(func() error {
		a.settings.Follow(stopping)
		return nil
	})
	group.Go(func() error {
		a.ways.Run(stopping)
		return nil
	})
	group.Go(func() error {
		a.networkBoot.Run(stopping, a.stopFor)
		return nil
	})
	group.Go(func() error {
		a.media.Run(stopping)
		return nil
	})
	group.Go(func() error {
		<-stopping.Done()
		a.log.Info("stopping")
		// Not from the context that is done, or nothing would get to finish.
		finishing, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.stopFor)
		defer cancel()
		err := server.Shutdown(finishing)
		if errors.Is(err, context.DeadlineExceeded) {
			// A machine in the middle of a large image takes longer than anybody waits for a stop.
			a.log.Warn("stopping before every answer was finished")
			err = server.Close()
		}
		if err != nil {
			return fmt.Errorf("stop: %w", err)
		}
		return nil
	})
	return group.Wait()
}

// keepUp does what has to be done now and then: when the server starts, and once a day.
func (a *App) keepUp(ctx context.Context) {
	for {
		for _, prune := range []func(context.Context) error{a.accounts.Prune, a.history.Prune, a.leases.Prune} {
			if err := prune(ctx); err != nil && ctx.Err() == nil {
				a.log.Warn("could not tidy up", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}
