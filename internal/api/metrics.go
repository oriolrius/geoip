package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/oriolrius/geoip/internal/geodb"
)

// Metrics are the Prometheus metrics of the service.
type Metrics struct {
	reg      *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	built    *prometheus.GaugeVec
	loaded   *prometheus.GaugeVec
	reloads  *prometheus.CounterVec
	errors   *prometheus.CounterVec
}

// NewMetrics registers the metrics in a new registry (with the Go and process
// collectors).
func NewMetrics() *Metrics {
	m := &Metrics{
		reg: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "geoip_http_requests_total", Help: "HTTP requests by route and status code.",
		}, []string{"route", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "geoip_http_request_duration_seconds", Help: "HTTP request duration by route.",
			Buckets: []float64{.0001, .00025, .0005, .001, .0025, .005, .01, .05, .25},
		}, []string{"route"}),
		built: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "geoip_database_build_timestamp_seconds", Help: "Build time (metadata build_epoch) of the loaded database.",
		}, []string{"kind"}),
		loaded: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "geoip_database_loaded_timestamp_seconds", Help: "When the loaded database was read from disk.",
		}, []string{"kind"}),
		reloads: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "geoip_database_loads_total", Help: "Successful database loads.",
		}, []string{"kind"}),
		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "geoip_database_load_errors_total", Help: "Failed database loads (the previous version keeps serving).",
		}, []string{"kind"}),
	}
	m.reg.MustRegister(m.requests, m.duration, m.built, m.loaded, m.reloads, m.errors,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

// Track connects the load hooks of db to the metrics.
func (m *Metrics) Track(db *geodb.Database) {
	kind := db.Kind()
	db.OnReload = func(_ *geodb.Database, s *geodb.Snapshot) {
		m.built.WithLabelValues(kind).Set(float64(s.Built.Unix()))
		m.loaded.WithLabelValues(kind).Set(float64(s.LoadedAt.Unix()))
		m.reloads.WithLabelValues(kind).Inc()
	}
	db.OnError = func(_ *geodb.Database, _ error) { m.errors.WithLabelValues(kind).Inc() }
}

// Handler serves the metrics.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

func (m *Metrics) observe(route string, code int, d time.Duration) {
	m.requests.WithLabelValues(route, strconv.Itoa(code)).Inc()
	m.duration.WithLabelValues(route).Observe(d.Seconds())
}
