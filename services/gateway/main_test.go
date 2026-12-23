package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// newTestGateway wires the same handler stack main uses around a test upstream.
func newTestGateway(t *testing.T, upstreamURL string, rps, burst float64) (http.Handler, *rateLimiter, *metrics) {
	t.Helper()
	target, err := url.Parse(upstreamURL)
	if err != nil {
		t.Fatalf("parse upstream %q: %v", upstreamURL, err)
	}
	limiter := newRateLimiter(rps, burst)
	m := newMetrics()
	return newHandler(newProxy(target), limiter, m), limiter, m
}

func TestEndpoints(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "upstream:"+r.Method+":"+r.URL.RequestURI())
	}))
	defer upstream.Close()

	gateway, _, _ := newTestGateway(t, upstream.URL, 1000, 1000)

	tests := []struct {
		name            string
		path            string
		wantStatus      int
		wantContentType string
		wantBody        []string
	}{
		{
			name:            "healthz returns JSON status",
			path:            "/healthz",
			wantStatus:      http.StatusOK,
			wantContentType: "application/json",
			wantBody:        []string{`"status":"ok"`, `"service":"arus-gateway"`},
		},
		{
			name:            "metrics exposes Prometheus text",
			path:            "/metrics",
			wantStatus:      http.StatusOK,
			wantContentType: "text/plain",
			wantBody: []string{
				"arus_gateway_requests_total",
				"arus_gateway_request_duration_seconds_sum",
				"arus_gateway_request_duration_seconds_count",
				"arus_gateway_rate_limited_total",
			},
		},
		{
			name:            "proxy forwards path and query to upstream",
			path:            "/api/items?limit=2",
			wantStatus:      http.StatusCreated,
			wantContentType: "text/plain",
			wantBody:        []string{"upstream:GET:/api/items?limit=2"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			gateway.ServeHTTP(rec, req)

			res := rec.Result()
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}

			if res.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", res.StatusCode, tc.wantStatus, body)
			}
			if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, tc.wantContentType) {
				t.Fatalf("content-type = %q, want prefix %q", ct, tc.wantContentType)
			}
			for _, want := range tc.wantBody {
				if !strings.Contains(string(body), want) {
					t.Fatalf("body %q does not contain %q", body, want)
				}
			}
		})
	}
}

func TestRateLimit(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()

	const defaultRemote = "203.0.113.7:12345"

	type step struct {
		advance    time.Duration
		path       string
		remote     string
		wantStatus int
		wantBody   string
	}

	tests := []struct {
		name            string
		rps             float64
		burst           float64
		steps           []step
		wantRateLimited uint64
	}{
		{
			name:  "burst exhausted returns 429 JSON",
			rps:   1,
			burst: 2,
			steps: []step{
				{path: "/", wantStatus: http.StatusOK},
				{path: "/", wantStatus: http.StatusOK},
				{path: "/", wantStatus: http.StatusTooManyRequests, wantBody: `{"error":"rate limit exceeded"}`},
			},
			wantRateLimited: 1,
		},
		{
			name:  "tokens refill over time",
			rps:   1,
			burst: 1,
			steps: []step{
				{path: "/", wantStatus: http.StatusOK},
				{path: "/", wantStatus: http.StatusTooManyRequests},
				{advance: time.Second, path: "/", wantStatus: http.StatusOK},
			},
			wantRateLimited: 1,
		},
		{
			name:  "healthz and metrics are exempt",
			rps:   1,
			burst: 1,
			steps: []step{
				{path: "/healthz", wantStatus: http.StatusOK},
				{path: "/healthz", wantStatus: http.StatusOK},
				{path: "/metrics", wantStatus: http.StatusOK},
				{path: "/metrics", wantStatus: http.StatusOK},
			},
			wantRateLimited: 0,
		},
		{
			name:  "buckets are per client IP",
			rps:   1,
			burst: 1,
			steps: []step{
				{path: "/", remote: "198.51.100.1:1000", wantStatus: http.StatusOK},
				{path: "/", remote: "198.51.100.1:1000", wantStatus: http.StatusTooManyRequests},
				{path: "/", remote: "198.51.100.2:2000", wantStatus: http.StatusOK},
			},
			wantRateLimited: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gateway, limiter, m := newTestGateway(t, upstream.URL, tc.rps, tc.burst)

			now := time.Unix(1_700_000_000, 0)
			limiter.now = func() time.Time { return now }

			for i, st := range tc.steps {
				now = now.Add(st.advance)

				req := httptest.NewRequest(http.MethodGet, st.path, nil)
				req.RemoteAddr = st.remote
				if req.RemoteAddr == "" {
					req.RemoteAddr = defaultRemote
				}
				rec := httptest.NewRecorder()
				gateway.ServeHTTP(rec, req)

				if rec.Code != st.wantStatus {
					t.Fatalf("step %d (%s): status = %d, want %d (body %q)",
						i, st.path, rec.Code, st.wantStatus, rec.Body.String())
				}
				if st.wantBody != "" && !strings.Contains(rec.Body.String(), st.wantBody) {
					t.Fatalf("step %d (%s): body %q does not contain %q",
						i, st.path, rec.Body.String(), st.wantBody)
				}
			}

			if got := m.rateLimited.Load(); got != tc.wantRateLimited {
				t.Fatalf("rate limited counter = %d, want %d", got, tc.wantRateLimited)
			}
		})
	}
}

func TestRateLimiterCleanup(t *testing.T) {
	tests := []struct {
		name        string
		rps         float64
		burst       float64
		advance     time.Duration
		minIdle     time.Duration
		wantRemoved int
		wantSize    int
	}{
		{
			name:        "idle and refilled bucket is removed",
			rps:         20,
			burst:       40,
			advance:     2 * time.Minute,
			minIdle:     time.Minute,
			wantRemoved: 1,
			wantSize:    0,
		},
		{
			name:        "active bucket is kept",
			rps:         20,
			burst:       40,
			advance:     0,
			minIdle:     time.Minute,
			wantRemoved: 0,
			wantSize:    1,
		},
		{
			name:        "bucket that is not refilled yet is kept",
			rps:         0.001,
			burst:       100,
			advance:     2 * time.Minute,
			minIdle:     time.Minute,
			wantRemoved: 0,
			wantSize:    1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			limiter := newRateLimiter(tc.rps, tc.burst)
			now := time.Unix(1_700_000_000, 0)
			limiter.now = func() time.Time { return now }

			if !limiter.allow("192.0.2.10") {
				t.Fatal("first request should be allowed")
			}
			now = now.Add(tc.advance)

			if got := limiter.cleanup(tc.minIdle); got != tc.wantRemoved {
				t.Fatalf("cleanup removed %d buckets, want %d", got, tc.wantRemoved)
			}
			if got := limiter.size(); got != tc.wantSize {
				t.Fatalf("bucket count = %d, want %d", got, tc.wantSize)
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		want       string
	}{
		{name: "ipv4 with port", remoteAddr: "192.0.2.1:1234", want: "192.0.2.1"},
		{name: "ipv6 with port", remoteAddr: "[2001:db8::1]:443", want: "2001:db8::1"},
		{name: "no port", remoteAddr: "192.0.2.1", want: "192.0.2.1"},
		{name: "empty", remoteAddr: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			if got := clientIP(req); got != tc.want {
				t.Fatalf("clientIP(%q) = %q, want %q", tc.remoteAddr, got, tc.want)
			}
		})
	}
}
