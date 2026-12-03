package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
	"github.com/alexey-y-a/highload-metrics-service/internal/cache"
	"github.com/alexey-y-a/highload-metrics-service/internal/domain"
	appmetrics "github.com/alexey-y-a/highload-metrics-service/internal/metrics"
	"github.com/sirupsen/logrus"
)

const maxRequestBodySize = 1 << 20

type Analyzer interface {
	Analyze(ctx context.Context, metric domain.Metric) (analytics.Snapshot, error)
	Latest(deviceID string) (analytics.Snapshot, bool)
}

type Handler struct {
	analyzer      Analyzer
	snapshotCache cache.Cache
	log           *logrus.Entry
}

func New(analyzer Analyzer, snapshotCache cache.Cache, log *logrus.Entry) *Handler {
	return &Handler{
		analyzer:      analyzer,
		snapshotCache: snapshotCache,
		log:           log,
	}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/metrics", h.createMetric)
	mux.HandleFunc("GET /analyze", h.analyze)
	mux.HandleFunc("GET /api/v1/metrics/latest", h.latest)
}

type metricRequest struct {
	DeviceID  string    `json:"device_id"`
	Timestamp time.Time `json:"timestamp"`
	CPU       float64   `json:"cpu"`
	RPS       float64   `json:"rps"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) createMetric(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodySize)

	var req metricRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&req)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	metric, err := domain.NewMetric(req.DeviceID, req.Timestamp, req.CPU, req.RPS)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	snapshot, err := h.analyzer.Analyze(r.Context(), *metric)
	if err != nil {
		h.handleAnalyzeError(w, err)
		return
	}

	appmetrics.ObserveSnapshot(snapshot)

	err = h.snapshotCache.SetSnapshot(r.Context(), snapshot)
	if err != nil {
		h.log.WithError(err).Warn("cache snapshot")
	}

	h.writeJSON(w, http.StatusCreated, snapshot)
}

func (h *Handler) analyze(w http.ResponseWriter, r *http.Request) {
	deviceID := r.URL.Query().Get("device_id")
	if deviceID == "" {
		h.writeError(w, http.StatusBadRequest, "device_id is required")
		return
	}

	snapshot, ok := h.analyzer.Latest(deviceID)
	if !ok {
		h.writeError(w, http.StatusNotFound, "device not found")
		return
	}

	h.writeJSON(w, http.StatusOK, snapshot)
}

func (h *Handler) latest(w http.ResponseWriter, r *http.Request) {
	deviceID := r.URL.Query().Get("device_id")
	if deviceID == "" {
		h.writeError(w, http.StatusBadRequest, "device_id is required")
		return
	}

	snapshot, hit, err := h.snapshotCache.GetSnapshot(r.Context(), deviceID)
	if err != nil {
		h.log.WithError(err).Warn("get snapshot from cache")
	}

	if hit {
		appmetrics.ObserveCacheHit()
		w.Header().Set("X-Cache", "HIT")
		h.writeJSON(w, http.StatusOK, snapshot)
		return
	}

	appmetrics.ObserveCacheMiss()

	snapshot, ok := h.analyzer.Latest(deviceID)
	if !ok {
		w.Header().Set("X-Cache", "MISS")
		h.writeError(w, http.StatusNotFound, "device not found")
		return
	}

	err = h.snapshotCache.SetSnapshot(r.Context(), snapshot)
	if err != nil {
		h.log.WithError(err).Warn("set snapshot to cache")
	}

	w.Header().Set("X-Cache", "MISS")
	h.writeJSON(w, http.StatusOK, snapshot)
}

func (h *Handler) handleAnalyzeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		h.writeError(w, http.StatusRequestTimeout, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		h.writeError(w, http.StatusGatewayTimeout, "request timeout")
	case errors.Is(err, analytics.ErrAnalyzerClosed):
		h.writeError(w, http.StatusServiceUnavailable, "analyzer is closed")
	default:
		h.log.WithError(err).Error("analyze metric")
		h.writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	err := json.NewEncoder(w).Encode(value)
	if err != nil {
		h.log.WithError(err).Error("encode response")
	}
}

func (h *Handler) writeError(w http.ResponseWriter, status int, message string) {
	h.writeJSON(w, status, errorResponse{Error: message})
}
