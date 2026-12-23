// arus-gateway sits in front of the Arus Node server.
// It is intentionally stdlib-only so it builds offline and stays auditable.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	// shutdownTimeout bounds how long in-flight requests may finish after
	// SIGINT/SIGTERM before the listener is closed forcefully.
	shutdownTimeout = 10 * time.Second

	// bucketCleanupEvery is how often idle rate-limit buckets are swept.
	bucketCleanupEvery = time.Minute
	// bucketStaleAfter is the minimum idle time before a bucket may be
	// dropped. Buckets that would not be full yet are always kept.
	bucketStaleAfter = time.Minute
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envFloat(key string, def float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		log.Fatalf("invalid %s=%q: %v", key, v, err)
	}
	return f
}

// ---------------------------------------------------------------------------
// Rate limiting
// ---------------------------------------------------------------------------

// tokenBucket is the per-client state of the token bucket algorithm.
type tokenBucket struct {
	tokens float64
	last   time.Time
}

// rateLimiter is a per-key token bucket. It is safe for concurrent use.
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
	rps     float64
	burst   float64
	now     func() time.Time // injectable clock for tests
}

func newRateLimiter(rps, burst float64) *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]*tokenBucket),
		rps:     rps,
		burst:   burst,
		now:     time.Now,
	}
}

// allow refills the bucket for key based on elapsed time and, if at least one
// token is available, consumes one. It reports whether the request may proceed.
func (l *rateLimiter) allow(key string) bool {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		b = &tokenBucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	} else if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(l.burst, b.tokens+elapsed*l.rps)
		b.last = now
	}

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// cleanup drops buckets that have been idle for at least minIdle and that
// would be completely full by now, since they behave exactly like a bucket
// that was never created. It returns how many buckets were removed.
func (l *rateLimiter) cleanup(minIdle time.Duration) int {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	removed := 0
	for key, b := range l.buckets {
		idle := now.Sub(b.last)
		if idle >= minIdle && b.tokens+idle.Seconds()*l.rps >= l.burst {
			delete(l.buckets, key)
			removed++
		}
	}
	return removed
}

func (l *rateLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

// clientIP returns the IP part of the TCP peer address. X-Forwarded-For is
// deliberately not trusted: it is client controlled unless a trusted proxy
// strips it, and this gateway does not assume one.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func rateLimitMiddleware(l *rateLimiter, m *metrics, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Health checks and metric scrapes must never be throttled.
		if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		if !l.allow(clientIP(r)) {
			m.rateLimited.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit exceeded"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------------------
// Metrics (hand-written Prometheus text exposition)
// ---------------------------------------------------------------------------

type metrics struct {
	requests      [5]atomic.Uint64 // index statusClass-1: 1xx..5xx
	durationNanos atomic.Uint64
	durationCount atomic.Uint64
	rateLimited   atomic.Uint64
}

func newMetrics() *metrics { return &metrics{} }

func (m *metrics) observe(status int, d time.Duration) {
	class := status / 100
	switch {
	case class < 1:
		class = 1
	case class > 5:
		class = 5
	}
	m.requests[class-1].Add(1)
	m.durationNanos.Add(uint64(d))
	m.durationCount.Add(1)
}

// statusRecorder captures the final response status without hiding optional
// interfaces (flush, hijack, ...) of the underlying writer.
type statusRecorder struct {
	http.ResponseWriter
	status  int
	written bool
}

func (r *statusRecorder) WriteHeader(code int) {
	// Informational responses (except 101 Switching Protocols) are not
	// final: the real status arrives later.
	if code >= 100 && code <= 199 && code != http.StatusSwitchingProtocols {
		r.ResponseWriter.WriteHeader(code)
		return
	}
	if !r.written {
		r.status = code
		r.written = true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.written {
		r.status = http.StatusOK
		r.written = true
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer so the
// reverse proxy keeps flushing and websocket upgrades working.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func metricsMiddleware(m *metrics, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		m.observe(rec.status, time.Since(start))
	})
}

func (m *metrics) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	var b strings.Builder

	b.WriteString("# HELP arus_gateway_requests_total HTTP requests handled by the gateway, by status class.\n")
	b.WriteString("# TYPE arus_gateway_requests_total counter\n")
	for i := range m.requests {
		fmt.Fprintf(&b, "arus_gateway_requests_total{status_class=%q} %d\n",
			fmt.Sprintf("%dxx", i+1), m.requests[i].Load())
	}

	b.WriteString("# HELP arus_gateway_request_duration_seconds HTTP request duration in seconds.\n")
	b.WriteString("# TYPE arus_gateway_request_duration_seconds summary\n")
	sum := float64(m.durationNanos.Load()) / float64(time.Second)
	fmt.Fprintf(&b, "arus_gateway_request_duration_seconds_sum %s\n", strconv.FormatFloat(sum, 'g', -1, 64))
	fmt.Fprintf(&b, "arus_gateway_request_duration_seconds_count %d\n", m.durationCount.Load())

	b.WriteString("# HELP arus_gateway_rate_limited_total Requests rejected by the rate limiter.\n")
	b.WriteString("# TYPE arus_gateway_rate_limited_total counter\n")
	fmt.Fprintf(&b, "arus_gateway_rate_limited_total %d\n", m.rateLimited.Load())

	_, _ = w.Write([]byte(b.String()))
}

// ---------------------------------------------------------------------------
// HTTP wiring
// ---------------------------------------------------------------------------

func newProxy(target *url.URL) *httputil.ReverseProxy {
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("upstream error for %s %s: %v", r.Method, r.URL.Path, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"upstream unavailable"}`))
	}
	return proxy
}

func newHandler(proxy http.Handler, limiter *rateLimiter, m *metrics) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"arus-gateway"}`))
	})
	mux.HandleFunc("/metrics", m.handle)
	mux.Handle("/", proxy)

	return metricsMiddleware(m, rateLimitMiddleware(limiter, m, mux))
}

func main() {
	addr := flag.String("addr", envOr("ARUS_GATEWAY_ADDR", ":8080"), "listen address")
	upstream := flag.String("upstream", envOr("ARUS_UPSTREAM", "http://127.0.0.1:3000"), "upstream server URL")
	rps := flag.Float64("rps", envFloat("ARUS_RATE_LIMIT_RPS", 20), "rate limit in requests per second per client IP")
	burst := flag.Float64("burst", envFloat("ARUS_RATE_LIMIT_BURST", 40), "rate limit burst size per client IP")
	flag.Parse()

	if *rps <= 0 {
		log.Fatalf("rate limit rps must be > 0, got %v", *rps)
	}
	if *burst < 1 {
		log.Fatalf("rate limit burst must be >= 1, got %v", *burst)
	}

	target, err := url.Parse(*upstream)
	if err != nil {
		log.Fatalf("invalid upstream %q: %v", *upstream, err)
	}

	limiter := newRateLimiter(*rps, *burst)
	m := newMetrics()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Periodically drop idle buckets so per-IP memory stays bounded.
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		ticker := time.NewTicker(bucketCleanupEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if removed := limiter.cleanup(bucketStaleAfter); removed > 0 {
					log.Printf("rate limiter: removed %d stale buckets", removed)
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           newHandler(newProxy(target), limiter, m),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("arus-gateway listening on %s -> %s (rate limit %g rps, burst %g)",
			*addr, target, *rps, *burst)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("gateway error: %v", err)
		}
	case <-ctx.Done():
		// Restore default signal handling: a second signal kills immediately.
		stop()
		log.Printf("shutting down (timeout %s)", shutdownTimeout)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
			_ = srv.Close()
		}
		<-cleanupDone
		log.Printf("arus-gateway stopped")
	}
}
