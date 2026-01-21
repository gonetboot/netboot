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

package settings

import (
	"context"
	"crypto/subtle"
	"strings"
	"time"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/credential"
)

// digested is before what is kept of the metrics token. Without it, a text is the token
// itself, which is how it is given in the environment.
const digested = "sha256:"

// metricsToken is on a page, but not among what is saved there: the server makes it, and it is
// shown once.
var metricsToken = setting{
	"metrics_token", "METRICS_TOKEN",
	func(v *Values, text string) error {
		digest, already := strings.CutPrefix(text, digested)
		if text != "" && !already {
			digest = credential.Digest(text)
		}
		v.metrics = digest
		return nil
	},
	func(v Values) string { return digested + v.metrics },
}

// Metrics is who can read what this server counts.
type Metrics struct {
	Token bool       // whoever has the token, and otherwise anybody
	Fixed string     // by which variable of the environment, if one says so
	Made  *time.Time // when the token was, if it was made here
}

// Metrics says who can.
func (s *Service) Metrics() Metrics {
	m := Metrics{Token: s.Now().metrics != ""}
	if _, set := s.fixed[metricsToken.name]; set {
		m.Fixed = metricsToken.variable
		return m
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if row, made := s.saved[metricsToken.name]; made {
		m.Made = &row.UpdatedAt
	}
	return m
}

// MayReadMetrics reports whether somebody who gave this as the token can.
func (s *Service) MayReadMetrics(given string) bool {
	digest := s.Now().metrics
	return digest == "" || subtle.ConstantTimeCompare([]byte(credential.Digest(given)), []byte(digest)) == 1
}

// MakeMetricsToken makes one that has to be given from now on. One there was before no longer
// works.
func (s *Service) MakeMetricsToken(ctx context.Context) (string, error) {
	token, digest := credential.New(credential.Metrics)
	return token, s.keepMetricsToken(ctx, digested+digest)
}

// DropMetricsToken lets anybody read them.
func (s *Service) DropMetricsToken(ctx context.Context) error { return s.keepMetricsToken(ctx, "") }

func (s *Service) keepMetricsToken(ctx context.Context, text string) error {
	if _, set := s.fixed[metricsToken.name]; set {
		return apierr.Conflict("%s says what the token is where the server starts.", metricsToken.variable)
	}
	if err := s.keep(ctx, models.Setting{Name: metricsToken.name, Value: text, UpdatedAt: db.Now()}); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "who can read the metrics was changed", "token", text != "")
	return nil
}
