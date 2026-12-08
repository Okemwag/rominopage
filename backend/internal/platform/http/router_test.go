package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mw "github.com/Okemwag/rominopage/backend/internal/platform/middleware"
)

type checker struct{ err error }

func (c checker) Check(context.Context) error { return c.err }

func newTestRouter(checkErr error, mutate ...func(*Options)) http.Handler {
	opts := Options{
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
		Readiness:       checker{err: checkErr},
		WebOrigins:      []string{"http://localhost:3000"},
		RequestTimeout:  time.Second,
		MaxBodyBytes:    64,
		RateLimitPerSec: 1000,
		RateLimitBurst:  1000,
	}
	for _, m := range mutate {
		m(&opts)
	}
	return NewRouter(opts)
}

func TestPlatformRoutes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		method, path string
		checkErr     error
		status       int
		body         string
	}{
		{"GET", "/healthz", errors.New("database down"), 200, `"ok"`},
		{"GET", "/readyz", nil, 200, `"ready"`},
		{"GET", "/readyz", errors.New("database down"), 503, `"unavailable"`},
		{"GET", "/v1/system", nil, 200, `"foundation"`},
		{"GET", "/api/v1/system", nil, 404, `"RESOURCE_NOT_FOUND"`},
		{"GET", "/v1/missing", nil, 404, `"RESOURCE_NOT_FOUND"`},
		{"POST", "/v1/system", nil, 405, `"METHOD_NOT_ALLOWED"`},
	} {
		t.Run(tc.method+tc.path+tc.body, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newTestRouter(tc.checkErr).ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tc.body) {
				t.Fatalf("body = %q, expected %q", rec.Body.String(), tc.body)
			}
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") && got != "application/problem+json" {
				t.Fatalf("content type = %q", got)
			}
			if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Request-ID") == "" {
				t.Fatalf("missing security or request ID headers: %v", rec.Header())
			}
		})
	}
}

func TestEnvelopes(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	newTestRouter(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/system", nil))
	var ok struct {
		Data map[string]string `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ok); err != nil || ok.Data["api_version"] != "v1" || ok.Meta.RequestID == "" {
		t.Fatalf("bad success envelope %s (%v)", rec.Body, err)
	}

	rec = httptest.NewRecorder()
	newTestRouter(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/nope", nil))
	var bad struct {
		Type, Title, Code, Detail string
		Status                    int
		RequestID                 string `json:"request_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &bad); err != nil || bad.Code != "RESOURCE_NOT_FOUND" || bad.Status != 404 ||
		bad.Type != "/errors/resource-not-found" || bad.Title == "" || bad.Detail == "" || bad.RequestID == "" {
		t.Fatalf("bad problem body %s (%v)", rec.Body, err)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("problem content type = %q", ct)
	}
}

func TestCORS(t *testing.T) {
	t.Parallel()
	preflight := httptest.NewRequest("OPTIONS", "/v1/system", nil)
	preflight.Header.Set("Origin", "http://localhost:3000")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	newTestRouter(nil).ServeHTTP(rec, preflight)
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" || rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight from allowed origin: %d %v", rec.Code, rec.Header())
	}

	foreign := httptest.NewRequest("GET", "/v1/system", nil)
	foreign.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	newTestRouter(nil).ServeHTTP(rec, foreign)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign origin must not be allowed")
	}
}

func TestBodyLimit(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/system", strings.NewReader(strings.Repeat("x", 65)))
	newTestRouter(nil).ServeHTTP(rec, req)
	if rec.Code != 413 || !strings.Contains(rec.Body.String(), "PAYLOAD_TOO_LARGE") {
		t.Fatalf("oversize body: %d %s", rec.Code, rec.Body)
	}
}

func TestRateLimit(t *testing.T) {
	t.Parallel()
	router := newTestRouter(nil, func(o *Options) { o.RateLimitPerSec, o.RateLimitBurst = 0.001, 2 })
	var last *httptest.ResponseRecorder
	for range 3 {
		last = httptest.NewRecorder()
		router.ServeHTTP(last, httptest.NewRequest("GET", "/v1/system", nil))
	}
	if last.Code != 429 || last.Header().Get("Retry-After") == "" || !strings.Contains(last.Body.String(), "RATE_LIMIT_EXCEEDED") {
		t.Fatalf("third request: %d %v %s", last.Code, last.Header(), last.Body)
	}
	// Probes are never rate limited.
	probe := httptest.NewRecorder()
	router.ServeHTTP(probe, httptest.NewRequest("GET", "/healthz", nil))
	if probe.Code != 200 {
		t.Fatalf("healthz was limited: %d", probe.Code)
	}
}

func TestPanicRecovery(t *testing.T) {
	t.Parallel()
	// Exercise the middleware directly with a panicking handler.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	panicking := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })
	recoverMW(panicking).ServeHTTP(rec, req)
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "INTERNAL_ERROR") || strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("panic response: %d %s", rec.Code, rec.Body)
	}
}
func recoverMW(next http.Handler) http.Handler {
	return mw.Recover(slog.New(slog.NewTextHandler(io.Discard, nil)))(next)
}

func TestForwardedClient(t *testing.T) {
	for xff, want := range map[string]string{
		"":                                 "",
		"203.0.113.9":                      "",            // not written by the load balancer
		"6.6.6.6,203.0.113.9, 34.120.1.1":  "203.0.113.9", // repeated header lines, joined
		"203.0.113.9, 34.120.1.1":          "203.0.113.9",
		"6.6.6.6, 203.0.113.9, 34.120.1.1": "203.0.113.9", // a spoofed entry is ignored
		"2001:db8::1, 34.120.1.1":          "2001:db8::1",
		"not-an-ip, 34.120.1.1":            "",
	} {
		if got := forwardedClient(xff); got != want {
			t.Errorf("forwardedClient(%q) = %q, want %q", xff, got, want)
		}
	}
}
