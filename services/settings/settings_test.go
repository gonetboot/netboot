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

package settings_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

type texts = map[string]string

func start(t *testing.T, gdb *gorm.DB, environment texts) *settings.Service {
	t.Helper()
	return check.Must[*settings.Service](t)(settings.New(t.Context(), gdb, environment, testsupport.Logger()))
}

func TestNothingHasToBeSet(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), nil)
	said, fixed := s.Texts(settings.General)
	check.Equal(t, "what the page says", said, texts{"public_url": "", "trusted_proxies": "", "log_level": "info"})
	check.Equal(t, "what the environment says", fixed, texts{})
	check.Equal(t, "what the server goes by", s.Now(), settings.Values{TFTP: true, DHCP: settings.DHCPOff})
	check.True(t, "anybody can read the metrics", s.MayReadMetrics(""))
}

func TestWhatIsSavedIsGoneByAtOnceAndAfterwards(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	s := start(t, gdb, nil)
	var told []slog.Level
	s.Tell(func(v settings.Values) { told = append(told, v.LogLevel) })

	check.OK(t, s.Save(t.Context(), settings.General, texts{
		"public_url": " HTTP://Boot.example.net:8080/ ", "trusted_proxies": "10.20.0.2,, ::ffff:10.20.0.3  10.1.2.3/8", "log_level": "DEBUG",
	}))
	check.Equal(t, "who it believes", s.Now().TrustedProxies, []netip.Prefix{
		netip.MustParsePrefix("10.20.0.2/32"), netip.MustParsePrefix("10.20.0.3/32"), netip.MustParsePrefix("10.0.0.0/8"),
	})
	want := texts{"public_url": "http://Boot.example.net:8080", "trusted_proxies": "10.20.0.2, 10.20.0.3, 10.0.0.0/8", "log_level": "debug"}
	said, _ := s.Texts(settings.General)
	check.Equal(t, "what the page says", said, want)

	check.OK(t, s.Save(t.Context(), settings.General, texts{"public_url": ""}))
	want["public_url"] = ""
	said, _ = start(t, gdb, nil).Texts(settings.General)
	check.Equal(t, "what it says after a restart", said, want)
	check.Equal(t, "what was told", told, []slog.Level{slog.LevelInfo, slog.LevelDebug, slog.LevelDebug})
}

func TestTheEnvironmentWins(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	check.OK(t, start(t, gdb, nil).Save(t.Context(), settings.General, texts{"public_url": "http://10.0.0.1", "log_level": "warn"}))

	environment := texts{"PUBLIC_URL": "https://boot.example.net"}
	s := start(t, gdb, environment)
	said, fixed := s.Texts(settings.General)
	check.Equal(t, "what the page says", said, texts{"public_url": "https://boot.example.net", "trusted_proxies": "", "log_level": "warn"})
	check.Equal(t, "what says so", fixed, texts{"public_url": "PUBLIC_URL"})
	check.Equal(t, "before anything was read", settings.Before(environment).PublicURL, "https://boot.example.net")

	err := s.Save(t.Context(), settings.General, texts{"public_url": "", "log_level": "error"})
	check.Field(t, err, "public_url", "PUBLIC_URL says this where the server starts.")
	check.Equal(t, "nothing of it was saved", s.Now().LogLevel, slog.LevelWarn)
	check.Equal(t, "what is there once it is left out", start(t, gdb, nil).Now().PublicURL, "http://10.0.0.1")
}

func TestWhatCannotBeReadIsRefused(t *testing.T) {
	t.Parallel()
	s := start(t, testsupport.OpenDB(t), nil)
	for name, wrong := range map[string][]string{
		"public_url":      {"10.20.0.5:8080", "ftp://10.20.0.5", "http://", "http://10.20.0.5/netboot", "http://me@10.20.0.5", "http://10.20.0.5?a", "http://a b"},
		"trusted_proxies": {"a proxy", "10.0.0.0/99", "10.0.0.1, 10.0.0"},
		"log_level":       {"loud", "info+1"},
	} {
		for _, text := range wrong {
			err := s.Save(t.Context(), settings.General, texts{name: text})
			check.Field(t, err, name, ".")
		}
	}
	err := s.Save(t.Context(), settings.General, texts{"log_level": "loud", "public_url": "x"})
	check.Equal(t, "how much is said at once", len(apierr.FieldsOf(err)), 2)
	check.Code(t, s.Save(t.Context(), settings.General, texts{"metrics_token": "mine"}), apierr.CodeBadRequest)

	environment := texts{"LOG_LEVEL": "loud", "TRUSTED_PROXIES": "a proxy"}
	check.Fails(t, settings.Check(environment), `LOG_LEVEL is "loud"`, `TRUSTED_PROXIES is "a proxy"`)
	_, err = settings.New(t.Context(), nil, environment, nil)
	check.Fails(t, err, "LOG_LEVEL")
}

func TestASettingThatWasSavedAndCannotBeReadIsLeftOut(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	check.OK(t, gdb.Create(&[]models.Setting{{Name: "log_level", Value: "loud"}, {Name: "public_url", Value: "http://10.0.0.1"}}).Error)
	var log bytes.Buffer
	s := check.Must[*settings.Service](t)(settings.New(t.Context(), gdb, nil, slog.New(slog.NewTextHandler(&log, nil))))
	check.Equal(t, "the others", s.Now().PublicURL, "http://10.0.0.1")
	check.Equal(t, "what it is instead", s.Now().LogLevel, slog.LevelInfo)
	check.OK(t, s.Refresh(t.Context()))
	check.Equal(t, "how often it is said", strings.Count(log.String(), "cannot be read"), 1)
}

func TestTheMetricsCanTakeAToken(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	s := start(t, gdb, nil)
	check.Equal(t, "who can read them", s.Metrics(), settings.Metrics{})
	first := check.Must[string](t)(s.MakeMetricsToken(t.Context()))
	second := check.Must[string](t)(s.MakeMetricsToken(t.Context()))
	check.True(t, "it can be told for what it is", strings.HasPrefix(second, "nbm_"))
	check.Equal(t, "who can read them now", []bool{s.MayReadMetrics(""), s.MayReadMetrics(first), s.MayReadMetrics(second)}, []bool{false, false, true})
	who := s.Metrics()
	check.True(t, "it says since when", who.Token && who.Made != nil && time.Since(*who.Made) < time.Minute)

	var row models.Setting
	check.OK(t, gdb.Take(&row, "name = ?", "metrics_token").Error)
	check.Lacks(t, row.Value, second)
	check.OK(t, s.DropMetricsToken(t.Context()))
	check.True(t, "anybody can read them again", s.MayReadMetrics(""))

	for _, given := range []string{"mine", "sha256:" + strings.TrimPrefix(row.Value, "sha256:")} {
		fixed := start(t, gdb, texts{"METRICS_TOKEN": given})
		check.Equal(t, "who says so", fixed.Metrics(), settings.Metrics{Token: true, Fixed: "METRICS_TOKEN"})
		check.Equal(t, "whether mine does, and the one that was made", []bool{fixed.MayReadMetrics("mine"), fixed.MayReadMetrics(second)}, []bool{given == "mine", given != "mine"})
		_, err := fixed.MakeMetricsToken(t.Context())
		check.Code(t, err, apierr.CodeConflict)
		check.Code(t, fixed.DropMetricsToken(t.Context()), apierr.CodeConflict)
	}
}

func TestWhatAnotherServerChangesIsFollowed(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	faults := testsupport.FaultsIn(t, gdb)
	book := &logbook.Book{}
	here := check.Must[*settings.Service](t)(settings.New(t.Context(), gdb, nil, slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))))
	there := start(t, gdb, nil)
	here.Hurry()
	changed := make(chan string, 9)
	here.Tell(func(v settings.Values) { changed <- v.PublicURL })
	check.Equal(t, "what it is told at first", <-changed, "")

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { here.Follow(ctx); close(done) }()
	check.OK(t, there.Save(t.Context(), settings.General, texts{"public_url": "http://10.0.0.1"}))
	select {
	case now := <-changed:
		check.Equal(t, "what it is told then", now, "http://10.0.0.1")
	case <-time.After(10 * time.Second):
		t.Fatal("nobody was told")
	}

	// Without a database it goes on as it is, and on trying.
	faults.At(1)
	for began := time.Now(); ; time.Sleep(time.Millisecond) {
		if lines, _ := book.Lines(logbook.Look{Search: "could not see whether", Limit: 1}); len(lines) > 0 {
			break
		}
		check.True(t, "it says when it could not look", time.Since(began) < 10*time.Second)
	}
	check.Equal(t, "what it goes by", here.Now().PublicURL, "http://10.0.0.1")
	stop()
	<-done
	check.Equal(t, "how often it was told", len(changed), 0)
}

func TestSavingSurvivesTheDatabase(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	s := start(t, gdb, nil)
	faults := testsupport.FaultsIn(t, gdb)
	faults.Each(t, func() error {
		return s.Save(t.Context(), settings.General, texts{"public_url": "http://10.0.0.1", "trusted_proxies": ""})
	})
	check.Equal(t, "what came of it", s.Now().PublicURL, "http://10.0.0.1")
	faults.Each(t, func() error { _, err := s.MakeMetricsToken(t.Context()); return err })
	faults.Each(t, func() error { _, err := settings.New(t.Context(), gdb, nil, testsupport.Logger()); return err })
}

// Each variable has to be asked for by config, which alone reads the environment.
func TestEveryVariableIsRead(t *testing.T) {
	for _, variable := range settings.Variables() {
		t.Setenv(variable, "something")
		check.Equal(t, variable, config.Load().Settings[variable], "something")
	}
}
