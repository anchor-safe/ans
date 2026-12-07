// Package metrics owns the Prometheus registry and the value-free metrics
// exposed by the backend. It never records secret values, tokens or identities.
package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics is the backend metric surface.
type Metrics struct {
	Registry     *prometheus.Registry
	HTTPRequests *prometheus.CounterVec
	HTTPDuration *prometheus.HistogramVec
	Ready        prometheus.Gauge
	Up           prometheus.Gauge
	AuditDropped prometheus.Counter
}

// New builds a registry with the backend metrics and standard Go/process
// collectors.
func New() *Metrics {
	registry := prometheus.NewRegistry()
	m := &Metrics{
		Registry: registry,
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ans_http_requests_total",
			Help: "HTTP requests by method and status code.",
		}, []string{"method", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "ans_http_request_duration_seconds",
			Help:    "HTTP request latency by method.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method"}),
		Ready: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "ans_ready",
			Help: "1 when the last readiness probe was ready, 0 otherwise.",
		}),
		Up: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "ans_up",
			Help: "1 while the backend process is running.",
		}),
		AuditDropped: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ans_audit_dropped_total",
			Help: "Best-effort audit events dropped because the queue was full.",
		}),
	}
	registry.MustRegister(
		m.HTTPRequests,
		m.HTTPDuration,
		m.Ready,
		m.Up,
		m.AuditDropped,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	m.Up.Set(1)
	return m
}

// Handler returns the Prometheus text handler for this registry.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}
