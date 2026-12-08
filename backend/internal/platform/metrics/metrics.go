// Package metrics exposes Prometheus metrics on a separate, internal-only
// listener (never through the public gateway). Labels are fixed and low
// cardinality — route patterns, methods, status codes, queue names — so no
// tenant, user or customer data ever reaches the metrics backend.
package metrics

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewRegistry returns a registry with Go runtime and process metrics.
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return reg
}

// Serve runs the /metrics endpoint on addr until ctx ends. An empty addr
// disables it.
func Serve(ctx context.Context, addr string, reg *prometheus.Registry, log *slog.Logger) {
	if addr == "" {
		return
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg}))
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(end)
	}()
	go func() {
		log.Info("metrics listening", "address", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics server stopped", "error", err)
		}
	}()
}

// HTTP records request counts and latencies by chi route pattern.
func HTTP(reg prometheus.Registerer) func(http.Handler) http.Handler {
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "salesflow_http_requests_total",
		Help: "HTTP requests by method, route pattern and status code.",
	}, []string{"method", "route", "status"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "salesflow_http_request_duration_seconds",
		Help:    "HTTP request latency by method and route pattern (the event stream is long-lived by design).",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"method", "route"})
	reg.MustRegister(requests, duration)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			route := "unmatched"
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				route = rc.RoutePattern()
			}
			method := r.Method
			switch method {
			case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
			default:
				method = "other" // arbitrary methods would be unbounded label values
			}
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
			duration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
		})
	}
}

// Pool reports database connection pool statistics.
func Pool(reg prometheus.Registerer, pool *pgxpool.Pool) {
	gauge := func(name, help string, f func(*pgxpool.Stat) float64) {
		reg.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, func() float64 { return f(pool.Stat()) }))
	}
	counter := func(name, help string, f func(*pgxpool.Stat) float64) {
		reg.MustRegister(prometheus.NewCounterFunc(prometheus.CounterOpts{Name: name, Help: help}, func() float64 { return f(pool.Stat()) }))
	}
	gauge("salesflow_db_pool_connections_acquired", "Connections in use.", func(s *pgxpool.Stat) float64 { return float64(s.AcquiredConns()) })
	gauge("salesflow_db_pool_connections_idle", "Idle connections.", func(s *pgxpool.Stat) float64 { return float64(s.IdleConns()) })
	gauge("salesflow_db_pool_connections_max", "Maximum pool size.", func(s *pgxpool.Stat) float64 { return float64(s.MaxConns()) })
	counter("salesflow_db_pool_acquire_waits_total", "Acquires that had to wait for a connection.", func(s *pgxpool.Stat) float64 { return float64(s.EmptyAcquireCount()) })
	counter("salesflow_db_pool_acquire_wait_seconds_total", "Time spent waiting for a connection.", func(s *pgxpool.Stat) float64 { return s.AcquireDuration().Seconds() })
}

// queryCollector runs one cheap, indexed query per scrape. Failures are
// reported through salesflow_metrics_query_errors_total, not as an error page.
type queryCollector struct {
	pool   *pgxpool.Pool
	desc   *prometheus.Desc
	errs   prometheus.Counter
	query  string
	labels int
	vtype  prometheus.ValueType
}

func (c *queryCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.desc; c.errs.Describe(ch) }

func (c *queryCollector) Collect(ch chan<- prometheus.Metric) {
	defer c.errs.Collect(ch)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := c.pool.Query(ctx, c.query)
	if err != nil {
		c.errs.Inc()
		return
	}
	defer rows.Close()
	for rows.Next() {
		var value float64
		labels := make([]string, c.labels)
		dest := make([]any, 0, c.labels+1)
		for i := range labels {
			dest = append(dest, &labels[i])
		}
		if err := rows.Scan(append(dest, &value)...); err != nil {
			c.errs.Inc()
			return
		}
		ch <- prometheus.MustNewConstMetric(c.desc, c.vtype, value, labels...)
	}
	if rows.Err() != nil {
		c.errs.Inc()
	}
}

func queryErrors(name string) prometheus.Counter {
	return prometheus.NewCounter(prometheus.CounterOpts{
		Name:        "salesflow_metrics_query_errors_total",
		Help:        "Failed metric queries against the database.",
		ConstLabels: prometheus.Labels{"collector": name},
	})
}

// Queues reports River jobs waiting or running, by queue and state (worker).
func Queues(reg prometheus.Registerer, pool *pgxpool.Pool) {
	reg.MustRegister(&queryCollector{
		pool: pool,
		desc: prometheus.NewDesc("salesflow_jobs", "River jobs not yet finished, by queue and state.", []string{"queue", "state"}, nil),
		errs: queryErrors("jobs"),
		query: `SELECT queue, state::text, count(*)::float8 FROM river_job
		        WHERE state IN ('available', 'retryable', 'running', 'scheduled') GROUP BY queue, state`,
		labels: 2,
		vtype:  prometheus.GaugeValue,
	})
}

// Outbox reports unpublished outbox events and the age of the oldest
// (scheduler). A growing age means dispatch is stuck.
func Outbox(reg prometheus.Registerer, pool *pgxpool.Pool) {
	reg.MustRegister(&queryCollector{
		pool:  pool,
		desc:  prometheus.NewDesc("salesflow_outbox_pending", "Outbox events not yet dispatched.", nil, nil),
		errs:  queryErrors("outbox_pending"),
		query: `SELECT count(*)::float8 FROM outbox_events WHERE published_at IS NULL`,
		vtype: prometheus.GaugeValue,
	}, &queryCollector{
		pool:  pool,
		desc:  prometheus.NewDesc("salesflow_outbox_oldest_pending_seconds", "Age of the oldest undispatched outbox event (0 when none).", nil, nil),
		errs:  queryErrors("outbox_age"),
		query: `SELECT coalesce(extract(epoch FROM now() - min(occurred_at)), 0)::float8 FROM outbox_events WHERE published_at IS NULL`,
		vtype: prometheus.GaugeValue,
	})
}
