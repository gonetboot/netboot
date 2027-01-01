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

// Package networkboot is how a machine finds this server when it asks to boot. It runs TFTP and
// DHCP the way that the settings say, and HTTP where machines have that for themselves, and keeps
// those settings from being such that they cannot work.
//
// It runs HTTPS for the pages as well, which is no way for machines but starts, stops and shares
// the ports of this server like all of these.
package networkboot

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/dhcp"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/signin/secret"
	"github.com/gonetboot/netboot/services/strangers"
	"github.com/gonetboot/netboot/services/tftp"
)

// What it runs, by the names that the log has for them.
const (
	httpName  = "HTTP"
	tftpName  = "TFTP"
	dhcpName  = "DHCP"
	httpsName = "HTTPS"
)

// pace is how often it looks whether this server is at another address by now.
const pace = 15 * time.Second

// Options is what it takes for that.
type Options struct {
	DB  *gorm.DB
	Log *slog.Logger

	Settings  *settings.Service
	Addresses dhcp.Addresses // for machines that have none, where the settings have it give them out
	Installs  *installs.Service
	Strangers *strangers.Service

	// TFTPAddr, DHCPAddr and ProxyAddr are where each listens when no setting says another
	// place. One that has neither does not run.
	TFTPAddr, DHCPAddr, ProxyAddr string

	// Dir is the folder whose files are sent over TFTP. It is made if it is not there.
	Dir string
	// Addr is the host and the port of the web interface. That is where a machine goes next as
	// well, unless a setting says a place for machines alone. HTTP makes the server for that one,
	// of what they fetch and nothing else.
	Addr string
	HTTP func() *http.Server
	// HTTPS makes the server for the web interface once more, for HTTPSAddr when no setting says
	// another place. What it is encrypted with is sealed by Box.
	HTTPS     func() *http.Server
	HTTPSAddr string
	Box       *secret.Box
	// Own is the addresses that this computer has.
	Own func() []netip.Addr
}

// Service does.
type Service struct {
	o         Options
	boots     *slog.Logger // for what machines do, and not this server
	listeners *listeners.Listeners
	pace      time.Duration
	wayOut    func(context.Context) netip.Addr
	lastFound atomic.Value // of its own addresses, a netip.Addr

	mu    sync.Mutex
	plans map[string]plan // that they were started with. There are none until it runs.
}

// New makes one, which does nothing until it runs.
func New(o Options) *Service {
	return &Service{o: o, boots: logbook.Boots(o.Log), listeners: listeners.New(o.Log), pace: pace, wayOut: wayOut}
}

// Run has TFTP and DHCP listen as the settings say, until ctx is done. It returns once nothing
// is under way any more, and cuts short what still is after as long as finish.
func (s *Service) Run(ctx context.Context, finish time.Duration) {
	s.o.Settings.Tell(func(settings.Values) { s.follow(ctx) })
	for {
		select {
		case <-ctx.Done():
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finish)
			defer cancel()
			s.listeners.Close(ctx)
			return
		case <-time.After(s.pace):
			s.follow(ctx)
		}
	}
}

// Again starts what is meant to run and does not, for whoever has put right what kept it from
// that.
func (s *Service) Again(ctx context.Context) {
	s.mu.Lock()
	for name := range s.plans {
		if s.listeners.State(name).Status == listeners.Failed {
			s.plans[name] = nil
		}
	}
	runs := s.plans != nil
	s.mu.Unlock()
	if runs {
		s.follow(ctx)
	}
}

// follow has each of them run as the settings say by now. One that was started that way already
// is left alone, whatever has become of it.
func (s *Service) follow(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := s.plan(ctx, s.o.Settings.Now())
	// They all stop first, because one can be given the port that another has until now.
	for name, was := range s.plans {
		if was != nil && was != want[name] {
			s.listeners.Stop(name)
		}
	}
	for _, name := range []string{httpName, tftpName, dhcpName, httpsName} {
		if plan := want[name]; plan != nil && plan != s.plans[name] {
			s.listeners.Start(ctx, name, func(ctx context.Context) (listeners.Service, error) { return plan.open(ctx, s) })
		}
	}
	s.plans = want
}

// plan is all that one of them goes by. With another plan it has to be started anew.
type plan interface {
	open(ctx context.Context, s *Service) (listeners.Service, error)
}

// plan is what is meant to run.
func (s *Service) plan(ctx context.Context, now settings.Values) map[string]plan {
	want := map[string]plan{}
	if now.HTTPAddr != "" {
		want[httpName] = httpPlan{addr: now.HTTPAddr}
	}
	if addr := s.tftpAt(now); now.TFTP && addr != "" {
		want[tftpName] = tftpPlan{addr: addr}
	}
	if addr := s.dhcpAt(now); now.DHCP != settings.DHCPOff && addr != "" {
		at := s.address(ctx, now)
		dhcp := dhcpPlan{addr: addr, at: at, script: s.script(now, at), server: now.DHCP == settings.DHCPServer}
		if !dhcp.server {
			dhcp.proxyAddr = s.proxyAt(now)
		}
		want[dhcpName] = dhcp
	}
	if addr := s.httpsAt(now); now.HTTPS.On && addr != "" {
		want[httpsName] = httpsPlan{addr: addr, certificate: now.HTTPS.Certificate, key: now.HTTPS.Key}
	}
	return want
}

type tftpPlan struct{ addr string }

func (p tftpPlan) open(ctx context.Context, s *Service) (listeners.Service, error) {
	if err := os.MkdirAll(s.o.Dir, 0o750); err != nil {
		return nil, err
	}
	return tftp.Listen(ctx, tftp.Options{Addr: p.addr, Dir: s.o.Dir, MayAsk: s.mayBoot}, s.boots)
}

func (s *Service) mayBoot(from netip.Addr) bool { return s.o.Settings.Now().MayBoot(from) }

type dhcpPlan struct {
	addr, proxyAddr string
	at              netip.Addr // where machines find this server
	script          string     // that iPXE is sent to
	server          bool       // it gives out addresses too
}

func (p dhcpPlan) open(ctx context.Context, s *Service) (listeners.Service, error) {
	o := dhcp.Options{Addr: p.addr, ProxyAddr: p.proxyAddr, ServerIP: p.at, ScriptURL: p.script, Asked: s.asked, NoAddress: s.noAddress}
	if p.server {
		o.Addresses = s.o.Addresses
	}
	return dhcp.Listen(ctx, o, s.o.Log)
}

// State is how all of it is.
type State struct {
	// Address is where machines are told to find this server when nobody has said it. There is
	// none when it cannot tell.
	Address netip.Addr
	// GivesOut is whether there is a network with addresses for machines that have none.
	GivesOut bool
	// URL is where machines are sent over HTTP. There is none either when it cannot tell.
	URL string

	Running
}

// Running is how each of them is. HTTP is off where machines have none for themselves, and HTTPS
// is that of the pages.
type Running struct{ HTTP, TFTP, DHCP, HTTPS listeners.State }

// State tells it.
func (s *Service) State(ctx context.Context) (*State, error) {
	var ranges int64
	if err := s.o.DB.WithContext(ctx).Model(&models.Network{}).Where("range_from IS NOT NULL").Count(&ranges).Error; err != nil {
		return nil, err
	}
	now := s.o.Settings.Now()
	return &State{Address: s.found(ctx, now), GivesOut: ranges > 0, URL: s.base(now, s.address(ctx, now)), Running: s.Running()}, nil
}

// Running is known at once, and also without the database.
func (s *Service) Running() Running {
	return Running{
		HTTP: s.listeners.State(httpName), TFTP: s.listeners.State(tftpName), DHCP: s.listeners.State(dhcpName),
		HTTPS: s.listeners.State(httpsName),
	}
}
