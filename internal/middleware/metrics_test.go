package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	appmetrics "github.com/alexey-y-a/highload-metrics-service/internal/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "metrics",
			path: "/api/v1/metrics",
			want: "/api/v1/metrics",
		},
		{
			name: "latest",
			path: "/api/v1/metrics/latest",
			want: "/api/v1/metrics/latest",
		},
		{
			name: "analyze",
			path: "/analyze",
			want: "/analyze",
		},
		{
			name: "healthz",
			path: "/healthz",
			want: "/healthz",
		},
		{
			name: "prometheus",
			path: "/metrics",
			want: "/metrics",
		},
		{
			name: "unknown",
			path: "/api/v1/unknown",
			want: "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizePath(tt.path); got != tt.want {
				t.Fatalf("normalizePath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestMetrics(t *testing.T) {
	method := http.MethodGet
	path := "/healthz"
	status := http.StatusOK

	before := testutil.ToFloat64(appmetrics.HTTPRequestsTotal.WithLabelValues(method, path, "200"))

	handler := Metrics()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))

	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	after := testutil.ToFloat64(appmetrics.HTTPRequestsTotal.WithLabelValues(method, path, "200"))
	if after != before+1 {
		t.Fatalf("http_requests_total = %v, want %v", after, before+1)
	}
}
