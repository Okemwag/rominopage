package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestHTTPRecordsRoutePatternsNotPaths(t *testing.T) {
	reg := NewRegistry()
	r := chi.NewRouter()
	r.Use(HTTP(reg))
	r.Get("/v1/organizations/{organization_id}/contacts", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/organizations/0190a0b2-1111-7000-8000-000000000001/contacts", nil),
		httptest.NewRequest(http.MethodGet, "/v1/organizations/0190a0b2-2222-7000-8000-000000000002/contacts", nil),
		httptest.NewRequest(http.MethodGet, "/nope/secret-looking-path", nil),
		httptest.NewRequest("PROPFIND", "/v1/organizations/x/contacts", nil),
	} {
		r.ServeHTTP(httptest.NewRecorder(), req)
	}

	want := `
# HELP salesflow_http_requests_total HTTP requests by method, route pattern and status code.
# TYPE salesflow_http_requests_total counter
salesflow_http_requests_total{method="GET",route="/v1/organizations/{organization_id}/contacts",status="201"} 2
salesflow_http_requests_total{method="GET",route="unmatched",status="404"} 1
salesflow_http_requests_total{method="other",route="unmatched",status="405"} 1
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "salesflow_http_requests_total"); err != nil {
		t.Fatal(err)
	}
}

func TestEndpointServesPrometheusFormat(t *testing.T) {
	reg := NewRegistry()
	rec := httptest.NewRecorder()
	promhttp.HandlerFor(reg, promhttp.HandlerOpts{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "go_goroutines") {
		t.Fatalf("status %d, body %.200s", rec.Code, rec.Body.String())
	}
}
