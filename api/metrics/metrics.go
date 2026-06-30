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

// Package metrics is what Prometheus can read of this server.
package metrics

import (
	"log/slog"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
)

// Metrics is what one server counts. Not in the library's own registry, which there is one of
// for the whole process, and which a second server in a test would find taken.
type Metrics struct {
	log      *slog.Logger
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight prometheus.Gauge
}

// New counts for a server of this version.
func New(version string, log *slog.Logger) *Metrics {
	m := &Metrics{
		log:      log,
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "netboot_http_requests_total",
			Help: "HTTP requests that were answered.",
		}, []string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "netboot_http_request_duration_seconds",
			Help: "How long HTTP requests took to answer.",
			// Up to the minutes an installer takes to fetch an image over a slow link.
			Buckets: []float64{.005, .025, .1, .5, 1, 5, 30, 120, 600},
		}, []string{"method", "route"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "netboot_http_requests_in_flight",
			Help: "HTTP requests being answered now.",
		}),
	}
	about := prometheus.NewGauge(prometheus.GaugeOpts{
		Name:        "netboot_build_info",
		Help:        "Always 1. The labels say what is running.",
		ConstLabels: prometheus.Labels{"version": version, "goversion": runtime.Version()},
	})
	about.Set(1)
	m.registry.MustRegister(m.requests, m.duration, m.inFlight, about,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

// Count counts every request, under the route it matched. Under its address there would be
// a series for each machine.
func (m *Metrics) Count() gin.HandlerFunc {
	return func(c *gin.Context) {
		began := time.Now()
		m.inFlight.Inc()
		defer m.inFlight.Dec()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "none"
		}
		method := methodOf(c.Request)
		m.requests.WithLabelValues(method, route, strconv.Itoa(c.Writer.Status())).Inc()
		m.duration.WithLabelValues(method, route).Observe(time.Since(began).Seconds())
	}
}

// methodOf is the method of a request, or other for one that nothing here is ever asked with.
// Anybody can make up as many as they like of those, and each would have a series of its own for
// as long as the server runs.
func methodOf(r *http.Request) string {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return r.Method
	}
	return "other"
}

// Serve answers with all of it, to whoever may read it with the token they give. What cannot be
// looked up is left out, because the rest is wanted most when something is wrong.
func (m *Metrics) Serve(may func(token string) bool) gin.HandlerFunc {
	handler := promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{
		ErrorHandling: promhttp.ContinueOnError, ErrorLog: slog.NewLogLogger(m.log.Handler(), slog.LevelWarn),
	})
	return func(c *gin.Context) {
		given, _ := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !may(given) {
			response.Fail(c, apierr.Unauthorized("The metrics need their token."))
			return
		}
		handler.ServeHTTP(c.Writer, c.Request)
	}
}
