package middleware

import (
	"net/http"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/logger"
	"github.com/sirupsen/logrus"
)

type responseWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}

	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}

	written, err := w.ResponseWriter.Write(data)
	w.bytes += written

	return written, err
}

func Logging(log *logrus.Entry) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			wrapped := &responseWriter{ResponseWriter: w}

			next.ServeHTTP(wrapped, r)

			status := wrapped.status
			if status == 0 {
				status = http.StatusOK
			}

			fields := logger.Fields{
				"request_id":  RequestIDFromContext(r.Context()),
				"method":      r.Method,
				"path":        r.URL.Path,
				"status":      status,
				"duration_ms": float64(time.Since(start).Microseconds()) / 1000,
				"bytes":       wrapped.bytes,
				"remote_addr": r.RemoteAddr,
			}

			switch {
			case status >= http.StatusInternalServerError:
				log.WithFields(fields).Error("http request")
			case status >= http.StatusBadRequest:
				log.WithFields(fields).Warn("http request")
			default:
				log.WithFields(fields).Debug("http request")
			}
		})
	}
}
