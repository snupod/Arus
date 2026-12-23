package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetricsText(t *testing.T) {
	m := &Metrics{}
	m.fileSeen()
	m.fileUploaded(1500 * time.Millisecond)
	m.fileFailed()
	m.fileSkipped()

	var b strings.Builder
	m.writeText(&b)
	text := b.String()

	for _, name := range []string{
		"arus_ingest_files_seen_total",
		"arus_ingest_files_uploaded_total",
		"arus_ingest_files_failed_total",
		"arus_ingest_files_skipped_total",
		"arus_ingest_upload_duration_seconds_sum",
		"arus_ingest_upload_duration_seconds_count",
	} {
		if !strings.Contains(text, name) {
			t.Errorf("metrics text does not contain %q:\n%s", name, text)
		}
	}
	for _, want := range []string{
		"arus_ingest_files_seen_total 1",
		"arus_ingest_files_uploaded_total 1",
		"arus_ingest_files_failed_total 1",
		"arus_ingest_files_skipped_total 1",
		"arus_ingest_upload_duration_seconds_sum 1.5",
		"arus_ingest_upload_duration_seconds_count 1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("metrics text does not contain %q:\n%s", want, text)
		}
	}
	// Four counters plus one summary family.
	if got := strings.Count(text, "# TYPE "); got != 5 {
		t.Errorf("TYPE lines = %d, want 5:\n%s", got, text)
	}
}

func TestMetricsAddrConfig(t *testing.T) {
	env := map[string]string{
		"ARUS_INGEST_DIR":        t.TempDir(),
		"ARUS_API_KEY":           "key",
		"ARUS_DOCUMENT_STORE_ID": "store",
	}
	getenv := func(key string) string { return env[key] }

	cfg, err := parseConfig(nil, getenv, io.Discard)
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}
	if cfg.MetricsAddr != "" {
		t.Errorf("MetricsAddr = %q, want empty (disabled) by default", cfg.MetricsAddr)
	}

	env["ARUS_INGEST_METRICS_ADDR"] = ":9091"
	cfg, err = parseConfig(nil, getenv, io.Discard)
	if err != nil {
		t.Fatalf("parseConfig with env: %v", err)
	}
	if cfg.MetricsAddr != ":9091" {
		t.Errorf("MetricsAddr = %q, want :9091 from env", cfg.MetricsAddr)
	}

	cfg, err = parseConfig([]string{"--metrics-addr", ":9092"}, getenv, io.Discard)
	if err != nil {
		t.Fatalf("parseConfig with flag: %v", err)
	}
	if cfg.MetricsAddr != ":9092" {
		t.Errorf("MetricsAddr = %q, want :9092 from flag", cfg.MetricsAddr)
	}
}

func TestMetricsHandler(t *testing.T) {
	m := &Metrics{}
	m.fileSeen()
	srv := httptest.NewServer(metricsHandler(m))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q, want text/plain", ct)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), "arus_ingest_files_seen_total 1") {
		t.Errorf("body does not contain the seen counter:\n%s", body)
	}

	resp, err = http.Post(srv.URL+"/metrics", "text/plain", strings.NewReader(""))
	if err != nil {
		t.Fatalf("POST /metrics: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want 405", resp.StatusCode)
	}

	resp, err = http.Get(srv.URL + "/other")
	if err != nil {
		t.Fatalf("GET /other: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("GET /other status = %d, want 404", resp.StatusCode)
	}
}

func TestMetricsServerShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	stop := serveMetrics(ln, &Metrics{}, testLogger())
	url := "http://" + ln.Addr().String() + "/metrics"

	resp, err := http.Get(url)
	if err != nil {
		stop()
		t.Fatalf("GET %s: %v", url, err)
	}
	resp.Body.Close()

	done := make(chan struct{})
	go func() {
		stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("graceful shutdown did not finish")
	}

	if resp, err := http.Get(url); err == nil {
		resp.Body.Close()
		t.Error("metrics server still accepting connections after shutdown")
	}
}

func TestMetricsCountersAfterScan(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "a.txt", "a")
	writeTestFile(t, dir, "b.txt", "b")

	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		io.WriteString(w, `{"docId":"doc-1"}`)
	}))
	defer srv.Close()

	m := &Metrics{}
	// A stepping clock makes the measured duration deterministic even on
	// machines with a coarse monotonic clock.
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var clockCalls atomic.Int64
	worker := &Worker{
		cfg:      Config{Dir: dir, MaxAttempts: 3, Timeout: time.Minute, Metadata: "{}"},
		target:   Target{DocID: "loader-1"},
		state:    NewState(filepath.Join(t.TempDir(), "state.json")),
		uploader: newTestUploader(srv),
		logger:   testLogger(),
		now: func() time.Time {
			return base.Add(time.Duration(clockCalls.Add(1)) * time.Second)
		},
		metrics: m,
	}
	ctx := context.Background()

	stats, err := worker.scan(ctx, nil)
	if err != nil {
		t.Fatalf("first scan: %v", err)
	}
	if stats.uploaded != 2 {
		t.Fatalf("first scan uploaded = %d, want 2", stats.uploaded)
	}
	if got := m.filesSeen.Load(); got != 2 {
		t.Errorf("files_seen = %d, want 2", got)
	}
	if got := m.filesUploaded.Load(); got != 2 {
		t.Errorf("files_uploaded = %d, want 2", got)
	}
	if got := m.filesFailed.Load(); got != 0 {
		t.Errorf("files_failed = %d, want 0", got)
	}
	if got := m.filesSkipped.Load(); got != 0 {
		t.Errorf("files_skipped = %d, want 0", got)
	}
	if got := m.uploads.Load(); got != 2 {
		t.Errorf("upload duration count = %d, want 2", got)
	}
	if got, want := m.uploadNanos.Load(), uint64(2*time.Second); got != want {
		t.Errorf("upload duration sum = %d ns, want %d ns", got, want)
	}

	// A second scan sees the same files again but uploads nothing.
	if _, err := worker.scan(ctx, nil); err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if got := m.filesSeen.Load(); got != 4 {
		t.Errorf("files_seen after second scan = %d, want 4", got)
	}
	if got := m.filesSkipped.Load(); got != 2 {
		t.Errorf("files_skipped after second scan = %d, want 2", got)
	}
	if got := m.filesUploaded.Load(); got != 2 {
		t.Errorf("files_uploaded after second scan = %d, want 2", got)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("server requests = %d, want 2", got)
	}
}

func TestMetricsFailedUpload(t *testing.T) {
	dir := t.TempDir()
	file := writeTestFile(t, dir, "bad.txt", "x")
	c := candidateFor(t, file)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "boom")
	}))
	defer srv.Close()

	m := &Metrics{}
	worker := &Worker{
		cfg:      Config{MaxAttempts: 3, Timeout: time.Minute, Metadata: "{}"},
		target:   Target{DocID: "loader-1"},
		state:    NewState(filepath.Join(t.TempDir(), "state.json")),
		uploader: newTestUploader(srv),
		logger:   testLogger(),
		now:      time.Now,
		metrics:  m,
	}

	if got := worker.process(context.Background(), c); got != outcomeFailed {
		t.Fatalf("outcome = %s, want failed", got)
	}
	if got := m.filesFailed.Load(); got != 1 {
		t.Errorf("files_failed = %d, want 1", got)
	}
	if got := m.filesUploaded.Load(); got != 0 {
		t.Errorf("files_uploaded = %d, want 0", got)
	}
	if got := m.uploads.Load(); got != 0 {
		t.Errorf("upload duration count = %d, want 0", got)
	}
}
