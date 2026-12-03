package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
	"github.com/alexey-y-a/highload-metrics-service/internal/domain"
	"github.com/sirupsen/logrus"
)

type stubAnalyzer struct {
	analyzeFunc func(ctx context.Context, metric domain.Metric) (analytics.Snapshot, error)
	latestFunc  func(deviceID string) (analytics.Snapshot, bool)
}

func (s *stubAnalyzer) Analyze(ctx context.Context, metric domain.Metric) (analytics.Snapshot, error) {
	if s.analyzeFunc == nil {
		return analytics.Snapshot{}, nil
	}

	return s.analyzeFunc(ctx, metric)
}

func (s *stubAnalyzer) Latest(deviceID string) (analytics.Snapshot, bool) {
	if s.latestFunc == nil {
		return analytics.Snapshot{}, false
	}

	return s.latestFunc(deviceID)
}

func TestCreateMetricSuccess(t *testing.T) {
	var captured domain.Metric

	stub := &stubAnalyzer{
		analyzeFunc: func(_ context.Context, metric domain.Metric) (analytics.Snapshot, error) {
			captured = metric

			return analytics.Snapshot{
				DeviceID:  metric.DeviceID,
				Timestamp: metric.Timestamp,
				CPU:       metric.CPU,
				RPS:       metric.RPS,
				ZScore:    1.5,
				Anomaly:   false,
			}, nil
		},
	}

	handler := newTestHandler(t, stub)

	body := `{"device_id":"sensor-1","timestamp":"2026-12-02T12:00:00Z","cpu":42.5,"rps":100}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.createMetric(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}

	if captured.DeviceID != "sensor-1" {
		t.Fatalf("DeviceID = %q, want sensor-1", captured.DeviceID)
	}

	var snapshot analytics.Snapshot

	err := json.NewDecoder(rec.Body).Decode(&snapshot)
	if err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if snapshot.DeviceID != "sensor-1" {
		t.Fatalf("snapshot.DeviceID = %q, want sensor-1", snapshot.DeviceID)
	}

	if snapshot.CPU != 42.5 {
		t.Fatalf("snapshot.CPU = %v, want 42.5", snapshot.CPU)
	}
}

func TestCreateMetricValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "invalid json",
			body: `{"device_id":`,
		},
		{
			name: "empty device id",
			body: `{"device_id":"","timestamp":"2026-12-02T12:00:00Z","cpu":42,"rps":100}`,
		},
		{
			name: "unknown field",
			body: `{"device_id":"sensor-1","timestamp":"2026-12-02T12:00:00Z","cpu":42,"rps":100,"extra":1}`,
		},
		{
			name: "cpu too high",
			body: `{"device_id":"sensor-1","timestamp":"2026-12-02T12:00:00Z","cpu":101,"rps":100}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			stub := &stubAnalyzer{
				analyzeFunc: func(_ context.Context, _ domain.Metric) (analytics.Snapshot, error) {
					called = true
					return analytics.Snapshot{}, nil
				},
			}

			handler := newTestHandler(t, stub)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			handler.createMetric(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}

			if called {
				t.Fatal("analyzer was called for invalid request")
			}
		})
	}
}

func TestCreateMetricAnalyzerErrors(t *testing.T) {
	tests := []struct {
		name       string
		analyzeErr error
		wantStatus int
	}{
		{
			name:       "analyzer closed",
			analyzeErr: analytics.ErrAnalyzerClosed,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "context canceled",
			analyzeErr: context.Canceled,
			wantStatus: http.StatusRequestTimeout,
		},
		{
			name:       "deadline exceeded",
			analyzeErr: context.DeadlineExceeded,
			wantStatus: http.StatusGatewayTimeout,
		},
		{
			name:       "internal error",
			analyzeErr: errors.New("boom"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubAnalyzer{
				analyzeFunc: func(_ context.Context, _ domain.Metric) (analytics.Snapshot, error) {
					return analytics.Snapshot{}, tt.analyzeErr
				},
			}

			handler := newTestHandler(t, stub)

			body := `{"device_id":"sensor-1","timestamp":"2026-12-02T12:00:00Z","cpu":42,"rps":100}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", strings.NewReader(body))
			rec := httptest.NewRecorder()

			handler.createMetric(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestAnalyze(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		latestFunc func(deviceID string) (analytics.Snapshot, bool)
		wantStatus int
	}{
		{
			name: "found",
			url:  "/analyze?device_id=sensor-1",
			latestFunc: func(deviceID string) (analytics.Snapshot, bool) {
				return analytics.Snapshot{DeviceID: deviceID, CPU: 42}, true
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "missing device id",
			url:        "/analyze",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "not found",
			url:        "/analyze?device_id=unknown",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubAnalyzer{latestFunc: tt.latestFunc}
			handler := newTestHandler(t, stub)

			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			rec := httptest.NewRecorder()

			handler.analyze(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func newTestHandler(t *testing.T, analyzer Analyzer) *Handler {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)

	return New(analyzer, logrus.NewEntry(log))
}
