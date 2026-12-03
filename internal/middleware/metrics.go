package middleware

import (
	"net/http"
	"time"

	appmetrics "github.com/alexey-y-a/highload-metrics-service/internal/metrics"
)

func Metrics() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			wrapped := &responseWriter{ResponseWriter: w}

			next.ServeHTTP(wrapped, r)

			status := wrapped.status
			if status == 0 {
				status = http.StatusOK
			}

			appmetrics.ObserveHTTPRequest(
				r.Method,
				normalizePath(r.URL.Path),
				status,
				time.Since(start),
			)
		})
	}
}

func normalizePath(path string) string {
	switch path {
	case "/api/v1/metrics", "/api/v1/metrics/latest", "/analyze", "/healthz", "/metrics":
		return path
	default:
		return "unknown"
	}
}
