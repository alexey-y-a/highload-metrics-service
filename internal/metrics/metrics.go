package metrics

import (
	"strconv"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests by method, path and status.",
		},
		[]string{"method", "path", "status"},
	)

	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds by method and path.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)

	MetricsIngestedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "metrics_ingested_total",
			Help: "Total number of ingested metrics by device.",
		},
		[]string{"device_id"},
	)

	AnalyticsAnomaliesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "analytics_anomalies_total",
			Help: "Total number of detected anomalies by device.",
		},
		[]string{"device_id"},
	)

	AnalyticsRollingAverage = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "analytics_rolling_average",
			Help: "Current rolling average by device.",
		},
		[]string{"device_id"},
	)

	AnalyticsStdDev = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "analytics_stddev",
			Help: "Current standard deviation by device.",
		},
		[]string{"device_id"},
	)

	AnalyticsZScore = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "analytics_zscore",
			Help: "Current z-score by device.",
		},
		[]string{"device_id"},
	)

	AnalyticsWindowSize = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "analytics_window_size",
			Help: "Configured analytics window size by device.",
		},
		[]string{"device_id"},
	)

	AnalyticsSampleCount = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "analytics_sample_count",
			Help: "Current number of samples in the window by device.",
		},
		[]string{"device_id"},
	)

	CacheHitsTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "cache_hits_total",
			Help: "Total number of cache hits.",
		},
	)

	CacheMissesTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "cache_misses_total",
			Help: "Total number of cache misses.",
		},
	)
)

func ObserveHTTPRequest(method, path string, status int, duration time.Duration) {
	HTTPRequestsTotal.WithLabelValues(method, path, strconv.Itoa(status)).Inc()
	HTTPRequestDuration.WithLabelValues(method, path).Observe(duration.Seconds())
}

func ObserveSnapshot(snapshot analytics.Snapshot) {
	deviceID := snapshot.DeviceID

	MetricsIngestedTotal.WithLabelValues(deviceID).Inc()
	AnalyticsRollingAverage.WithLabelValues(deviceID).Set(snapshot.RollingAvg)
	AnalyticsStdDev.WithLabelValues(deviceID).Set(snapshot.StdDev)
	AnalyticsZScore.WithLabelValues(deviceID).Set(snapshot.ZScore)
	AnalyticsWindowSize.WithLabelValues(deviceID).Set(float64(snapshot.WindowSize))
	AnalyticsSampleCount.WithLabelValues(deviceID).Set(float64(snapshot.Count))

	if snapshot.Anomaly {
		AnalyticsAnomaliesTotal.WithLabelValues(deviceID).Inc()
	}
}

func ObserveCacheHit() {
	CacheHitsTotal.Inc()
}

func ObserveCacheMiss() {
	CacheMissesTotal.Inc()
}
