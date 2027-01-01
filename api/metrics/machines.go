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

package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/overview"
)

// lookFor is how long the database gets when somebody reads the metrics. Prometheus itself
// waits for ten seconds unless it is told otherwise.
const lookFor = 8 * time.Second

var (
	inState = prometheus.NewDesc("netboot_machines",
		"Machines, by how each is doing.", []string{"state"}, nil)
	unknown = prometheus.NewDesc("netboot_strangers",
		"Machines that asked to boot and that nobody has added.", nil, nil)
	ended = prometheus.NewDesc("netboot_installs_total",
		"Installs that ended, by how they did.", []string{"outcome"}, nil)
	runs = prometheus.NewDesc("netboot_service_up",
		"Whether a service runs that is meant to. One that is off is not here.", []string{"service"}, nil)
)

// machines is what is looked up each time that the metrics are read, and not counted as it
// happens: another server on the same database would count what this one does not see.
type machines struct {
	overview *overview.Service
	boot     *networkboot.Service
}

// Follow adds how the machines are doing, and whether what they ask runs.
func (m *Metrics) Follow(all *overview.Service, boot *networkboot.Service) {
	m.registry.MustRegister(&machines{overview: all, boot: boot})
}

func (m *machines) Describe(to chan<- *prometheus.Desc) {
	for _, one := range []*prometheus.Desc{inState, unknown, ended, runs} {
		to <- one
	}
}

func (m *machines) Collect(to chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), lookFor)
	defer cancel()
	is := func(what *prometheus.Desc, kind prometheus.ValueType, n int, labels ...string) {
		to <- prometheus.MustNewConstMetric(what, kind, float64(n), labels...)
	}

	if figures, err := m.overview.Figures(ctx); err != nil {
		to <- prometheus.NewInvalidMetric(inState, err)
	} else {
		for state, n := range figures.States {
			is(inState, prometheus.GaugeValue, n, string(state))
		}
		for outcome, n := range figures.Installs {
			is(ended, prometheus.CounterValue, n, string(outcome))
		}
		is(unknown, prometheus.GaugeValue, figures.Strangers)
	}

	now := m.boot.Running()
	for name, one := range map[string]listeners.State{"http": now.HTTP, "tftp": now.TFTP, "dhcp": now.DHCP, "https": now.HTTPS} {
		switch one.Status {
		case listeners.Listening:
			is(runs, prometheus.GaugeValue, 1, name)
		case listeners.Failed:
			is(runs, prometheus.GaugeValue, 0, name)
		}
	}
}
