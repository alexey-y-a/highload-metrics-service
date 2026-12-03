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
	"github.com/alexey-y-a/highload-metrics-service/internal/cache"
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

type stubCache struct {
	setFunc   func(ctx context.Context, snapshot analytics.Snapshot) error
	getFunc   func(ctx context.Context, deviceID string) (analytics.Snapshot, bool, error)
	closeFunc func() error
}

func (s *stubCache) SetSnapshot(ctx context.Context, snapshot analytics.Snapshot) error {
	if s.setFunc == nil {
		return nil
	}

	return s.setFunc(ctx, snapshot)
}

func (s *stubCache) GetSnapshot(ctx context.Context, deviceID string) (analytics.Snapshot, bool, error) {
	if s.getFunc == nil {
		return analytics.Snapshot{}, false, nil
	}

	return s.getFunc(ctx, deviceID)
}

func (s *stubCache) Close() error {
	if s.closeFunc == nil {
		return nil
	}

	return s.closeFunc()
}

func TestCreateMetricSuccess(t *testing.T) {
	var captured domain.Metric
	var cached analytics.Snapshot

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

	cacheStub := &stubCache{
		setFunc: func(_ context.Context, snapshot analytics.Snapshot) error {
			cached = snapshot
			return nil
		},
	}

	handler := newTestHandlerWithCache(t, stub, cacheStub)

	body := `{"device_id":"sensor-1","timestamp":"2026-12-03T12:00:00Z","cpu":42.5,"rps":100}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.createMetric(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}

	if captured.DeviceID != "sensor-1" {
		t.Fatalf("DeviceID = %q, want sensor-1", captured.DeviceID)
	}

	if cached.DeviceID != "sensor-1" {
		t.Fatalf("cached DeviceID = %q, want sensor-1", cached.DeviceID)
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

func TestCreateMetricCacheError(t *testing.T) {
	stub := &stubAnalyzer{
		analyzeFunc: func(_ context.Context, metric domain.Metric) (analytics.Snapshot, error) {
			return analytics.Snapshot{DeviceID: metric.DeviceID}, nil
		},
	}

	cacheStub := &stubCache{
		setFunc: func(_ context.Context, _ analytics.Snapshot) error {
			return errors.New("cache is down")
		},
	}

	handler := newTestHandlerWithCache(t, stub, cacheStub)

	body := `{"device_id":"sensor-1","timestamp":"2026-12-03T12:00:00Z","cpu":42,"rps":100}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.createMetric(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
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
			body: `{"device_id":"","timestamp":"2026-12-03T12:00:00Z","cpu":42,"rps":100}`,
		},
		{
			name: "unknown field",
			body: `{"device_id":"sensor-1","timestamp":"2026-12-03T12:00:00Z","cpu":42,"rps":100,"extra":1}`,
		},
		{
			name: "cpu too high",
			body: `{"device_id":"sensor-1","timestamp":"2026-12-03T12:00:00Z","cpu":101,"rps":100}`,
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

			body := `{"device_id":"sensor-1","timestamp":"2026-12-03T12:00:00Z","cpu":42,"rps":100}`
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

func TestLatestCacheHit(t *testing.T) {
	want := analytics.Snapshot{DeviceID: "sensor-1", CPU: 42}

	analyzerStub := &stubAnalyzer{
		latestFunc: func(string) (analytics.Snapshot, bool) {
			t.Fatal("analyzer should not be called on cache hit")
			return analytics.Snapshot{}, false
		},
	}

	cacheStub := &stubCache{
		getFunc: func(_ context.Context, deviceID string) (analytics.Snapshot, bool, error) {
			if deviceID != "sensor-1" {
				t.Fatalf("deviceID = %q, want sensor-1", deviceID)
			}

			return want, true, nil
		},
	}

	handler := newTestHandlerWithCache(t, analyzerStub, cacheStub)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest?device_id=sensor-1", nil)
	rec := httptest.NewRecorder()

	handler.latest(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if got := rec.Header().Get("X-Cache"); got != "HIT" {
		t.Fatalf("X-Cache = %q, want HIT", got)
	}
}

func TestLatestCacheMiss(t *testing.T) {
	want := analytics.Snapshot{DeviceID: "sensor-1", CPU: 42}
	cached := false

	analyzerStub := &stubAnalyzer{
		latestFunc: func(deviceID string) (analytics.Snapshot, bool) {
			return want, true
		},
	}

	cacheStub := &stubCache{
		getFunc: func(_ context.Context, _ string) (analytics.Snapshot, bool, error) {
			return analytics.Snapshot{}, false, nil
		},
		setFunc: func(_ context.Context, snapshot analytics.Snapshot) error {
			cached = true
			return nil
		},
	}

	handler := newTestHandlerWithCache(t, analyzerStub, cacheStub)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest?device_id=sensor-1", nil)
	rec := httptest.NewRecorder()

	handler.latest(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if got := rec.Header().Get("X-Cache"); got != "MISS" {
		t.Fatalf("X-Cache = %q, want MISS", got)
	}

	if !cached {
		t.Fatal("snapshot was not written back to cache")
	}
}

func TestLatestNotFound(t *testing.T) {
	handler := newTestHandler(t, &stubAnalyzer{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest?device_id=unknown", nil)
	rec := httptest.NewRecorder()

	handler.latest(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestLatestMissingDeviceID(t *testing.T) {
	handler := newTestHandler(t, &stubAnalyzer{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest", nil)
	rec := httptest.NewRecorder()

	handler.latest(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestLatestCacheErrorFallsBack(t *testing.T) {
	want := analytics.Snapshot{DeviceID: "sensor-1", CPU: 42}

	analyzerStub := &stubAnalyzer{
		latestFunc: func(string) (analytics.Snapshot, bool) {
			return want, true
		},
	}

	cacheStub := &stubCache{
		getFunc: func(_ context.Context, _ string) (analytics.Snapshot, bool, error) {
			return analytics.Snapshot{}, false, errors.New("cache is down")
		},
	}

	handler := newTestHandlerWithCache(t, analyzerStub, cacheStub)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/metrics/latest?device_id=sensor-1", nil)
	rec := httptest.NewRecorder()

	handler.latest(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if got := rec.Header().Get("X-Cache"); got != "MISS" {
		t.Fatalf("X-Cache = %q, want MISS", got)
	}
}

func newTestHandler(t *testing.T, analyzer Analyzer) *Handler {
	t.Helper()

	return newTestHandlerWithCache(t, analyzer, &stubCache{})
}

func newTestHandlerWithCache(t *testing.T, analyzer Analyzer, snapshotCache cache.Cache) *Handler {
	t.Helper()

	log := logrus.New()
	log.SetOutput(io.Discard)

	return New(analyzer, snapshotCache, logrus.NewEntry(log))
}
