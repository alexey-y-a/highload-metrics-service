package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestRequestID(t *testing.T) {
	t.Run("generates new id", func(t *testing.T) {
		var requestID string

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID = RequestIDFromContext(r.Context())
			_, _ = w.Write([]byte(requestID))
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()

		RequestID()(handler).ServeHTTP(rec, req)

		header := rec.Header().Get(requestIDHeader)
		if header == "" {
			t.Fatal("X-Request-ID header is empty")
		}

		if requestID != header {
			t.Fatalf("context request id = %q, header = %q", requestID, header)
		}

		if rec.Body.String() != header {
			t.Fatalf("body = %q, want %q", rec.Body.String(), header)
		}
	})

	t.Run("keeps existing id", func(t *testing.T) {
		var requestID string

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID = RequestIDFromContext(r.Context())
		})

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set(requestIDHeader, "test-request-id")
		rec := httptest.NewRecorder()

		RequestID()(handler).ServeHTTP(rec, req)

		if requestID != "test-request-id" {
			t.Fatalf("request id = %q, want test-request-id", requestID)
		}

		if got := rec.Header().Get(requestIDHeader); got != "test-request-id" {
			t.Fatalf("header = %q, want test-request-id", got)
		}
	})
}

func TestLogging(t *testing.T) {
	var buf bytes.Buffer

	log := logrus.New()
	log.SetOutput(&buf)
	log.SetLevel(logrus.DebugLevel)
	log.SetFormatter(&logrus.TextFormatter{
		DisableTimestamp: true,
		DisableColors:    true,
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	})

	req := httptest.NewRequest(http.MethodPost, "/test", nil)
	rec := httptest.NewRecorder()

	wrapped := Chain(handler, RequestID(), Logging(logrus.NewEntry(log)))
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}

	output := buf.String()

	for _, want := range []string{"status=201", "path=/test", "request_id="} {
		if !strings.Contains(output, want) {
			t.Fatalf("log output = %q, want substring %q", output, want)
		}
	}
}

func TestRecover(t *testing.T) {
	var buf bytes.Buffer

	log := logrus.New()
	log.SetOutput(&buf)
	log.SetLevel(logrus.ErrorLevel)
	log.SetFormatter(&logrus.TextFormatter{
		DisableTimestamp: true,
		DisableColors:    true,
	})

	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	wrapped := Chain(handler, RequestID(), Recover(logrus.NewEntry(log)))
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	if !strings.Contains(rec.Body.String(), "internal server error") {
		t.Fatalf("body = %q, want internal server error", rec.Body.String())
	}

	if !strings.Contains(buf.String(), "panic recovered") {
		t.Fatalf("log output = %q, want panic recovered", buf.String())
	}
}
