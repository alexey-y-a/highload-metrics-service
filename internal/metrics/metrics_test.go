package metrics

import (
	"testing"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestObserveHTTPRequest(t *testing.T) {
	method := "PATCH"
	path := "/test-metrics-http"
	status := 204

	before := testutil.ToFloat64(HTTPRequestsTotal.WithLabelValues(method, path, "204"))

	ObserveHTTPRequest(method, path, status, 10*time.Millisecond)

	after := testutil.ToFloat64(HTTPRequestsTotal.WithLabelValues(method, path, "204"))
	if after != before+1 {
		t.Fatalf("http_requests_total = %v, want %v", after, before+1)
	}
}

func TestObserveSnapshot(t *testing.T) {
	snapshot := analytics.Snapshot{
		DeviceID:   "test-device-metrics",
		RollingAvg: 12,
		StdDev:     4,
		ZScore:     3.25,
		WindowSize: 50,
		Count:      5,
		Anomaly:    true,
	}

	beforeIngested := testutil.ToFloat64(MetricsIngestedTotal.WithLabelValues(snapshot.DeviceID))
	beforeAnomalies := testutil.ToFloat64(AnalyticsAnomaliesTotal.WithLabelValues(snapshot.DeviceID))

	ObserveSnapshot(snapshot)

	afterIngested := testutil.ToFloat64(MetricsIngestedTotal.WithLabelValues(snapshot.DeviceID))
	if afterIngested != beforeIngested+1 {
		t.Fatalf("metrics_ingested_total = %v, want %v", afterIngested, beforeIngested+1)
	}

	afterAnomalies := testutil.ToFloat64(AnalyticsAnomaliesTotal.WithLabelValues(snapshot.DeviceID))
	if afterAnomalies != beforeAnomalies+1 {
		t.Fatalf("analytics_anomalies_total = %v, want %v", afterAnomalies, beforeAnomalies+1)
	}

	if got := testutil.ToFloat64(AnalyticsRollingAverage.WithLabelValues(snapshot.DeviceID)); got != snapshot.RollingAvg {
		t.Fatalf("analytics_rolling_average = %v, want %v", got, snapshot.RollingAvg)
	}

	if got := testutil.ToFloat64(AnalyticsStdDev.WithLabelValues(snapshot.DeviceID)); got != snapshot.StdDev {
		t.Fatalf("analytics_stddev = %v, want %v", got, snapshot.StdDev)
	}

	if got := testutil.ToFloat64(AnalyticsZScore.WithLabelValues(snapshot.DeviceID)); got != snapshot.ZScore {
		t.Fatalf("analytics_zscore = %v, want %v", got, snapshot.ZScore)
	}

	if got := testutil.ToFloat64(AnalyticsWindowSize.WithLabelValues(snapshot.DeviceID)); got != float64(snapshot.WindowSize) {
		t.Fatalf("analytics_window_size = %v, want %v", got, snapshot.WindowSize)
	}

	if got := testutil.ToFloat64(AnalyticsSampleCount.WithLabelValues(snapshot.DeviceID)); got != float64(snapshot.Count) {
		t.Fatalf("analytics_sample_count = %v, want %v", got, snapshot.Count)
	}
}

func TestObserveCache(t *testing.T) {
	beforeHit := testutil.ToFloat64(CacheHitsTotal)
	beforeMiss := testutil.ToFloat64(CacheMissesTotal)

	ObserveCacheHit()
	ObserveCacheMiss()

	afterHit := testutil.ToFloat64(CacheHitsTotal)
	if afterHit != beforeHit+1 {
		t.Fatalf("cache_hits_total = %v, want %v", afterHit, beforeHit+1)
	}

	afterMiss := testutil.ToFloat64(CacheMissesTotal)
	if afterMiss != beforeMiss+1 {
		t.Fatalf("cache_misses_total = %v, want %v", afterMiss, beforeMiss+1)
	}
}
