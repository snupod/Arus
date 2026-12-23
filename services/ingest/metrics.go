package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Metrics holds the worker counters exported on /metrics. Counters are
// process-wide and monotonic and carry no labels, so cardinality is fixed.
type Metrics struct {
	filesSeen     atomic.Uint64
	filesUploaded atomic.Uint64
	filesFailed   atomic.Uint64
	filesSkipped  atomic.Uint64
	uploadNanos   atomic.Uint64
	uploads       atomic.Uint64
}

// The recording methods are nil-safe so a Worker without metrics keeps
// working.

func (m *Metrics) fileSeen() {
	if m != nil {
		m.filesSeen.Add(1)
	}
}

func (m *Metrics) fileUploaded(d time.Duration) {
	if m == nil {
		return
	}
	m.filesUploaded.Add(1)
	m.uploadNanos.Add(uint64(d))
	m.uploads.Add(1)
}

func (m *Metrics) fileFailed() {
	if m != nil {
		m.filesFailed.Add(1)
	}
}

func (m *Metrics) fileSkipped() {
	if m != nil {
		m.filesSkipped.Add(1)
	}
}

// writeText renders the metrics in the Prometheus text exposition format.
func (m *Metrics) writeText(w io.Writer) {
	counters := []struct {
		name  string
		help  string
		value uint64
	}{
		{"arus_ingest_files_seen_total", "Files processed by the scan loop.", m.filesSeen.Load()},
		{"arus_ingest_files_uploaded_total", "Files uploaded successfully.", m.filesUploaded.Load()},
		{"arus_ingest_files_failed_total", "Upload attempts that failed.", m.filesFailed.Load()},
		{"arus_ingest_files_skipped_total", "Files skipped because they were already done or out of attempts.", m.filesSkipped.Load()},
	}
	var b strings.Builder
	for _, c := range counters {
		fmt.Fprintf(&b, "# HELP %s %s\n", c.name, c.help)
		fmt.Fprintf(&b, "# TYPE %s counter\n", c.name)
		fmt.Fprintf(&b, "%s %d\n", c.name, c.value)
	}

	seconds := float64(m.uploadNanos.Load()) / float64(time.Second)
	b.WriteString("# HELP arus_ingest_upload_duration_seconds Duration of successful uploads in seconds.\n")
	b.WriteString("# TYPE arus_ingest_upload_duration_seconds summary\n")
	fmt.Fprintf(&b, "arus_ingest_upload_duration_seconds_sum %s\n", strconv.FormatFloat(seconds, 'g', -1, 64))
	fmt.Fprintf(&b, "arus_ingest_upload_duration_seconds_count %d\n", m.uploads.Load())

	io.WriteString(w, b.String())
}

// metricsHandler serves GET /metrics and nothing else.
func metricsHandler(m *Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		m.writeText(w)
	})
	return mux
}

// serveMetrics serves /metrics on ln in the background. The returned stop
// function shuts the server down gracefully and waits for it to exit.
func serveMetrics(ln net.Listener, m *Metrics, logger *slog.Logger) func() {
	srv := &http.Server{Handler: metricsHandler(m)}
	served := make(chan struct{})
	go func() {
		defer close(served)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server", "error", err)
		}
	}()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			logger.Warn("metrics server shutdown", "error", err)
			_ = srv.Close()
		}
		<-served
	}
}

// startMetricsServer binds addr and serves /metrics in the background. The
// returned stop function shuts the server down gracefully; it is meant to run
// together with the worker, e.g. from a defer in runWorker.
func startMetricsServer(addr string, m *Metrics, logger *slog.Logger) (func(), error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen on metrics address %q: %w", addr, err)
	}
	logger.Info("metrics endpoint listening", "addr", ln.Addr().String())
	return serveMetrics(ln, m, logger), nil
}
