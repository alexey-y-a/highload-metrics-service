package analytics

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/domain"
)

var testTime = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		workers    int
		windowSize int
		threshold  float64
		wantErr    error
	}{
		{
			name:       "valid",
			workers:    2,
			windowSize: 50,
			threshold:  2,
		},
		{
			name:       "zero workers",
			workers:    0,
			windowSize: 50,
			threshold:  2,
			wantErr:    ErrInvalidWorkerCount,
		},
		{
			name:       "zero window",
			workers:    1,
			windowSize: 0,
			threshold:  2,
			wantErr:    ErrInvalidWindowSize,
		},
		{
			name:       "zero threshold",
			workers:    1,
			windowSize: 50,
			threshold:  0,
			wantErr:    ErrInvalidThreshold,
		},
		{
			name:       "nan threshold",
			workers:    1,
			windowSize: 50,
			threshold:  math.NaN(),
			wantErr:    ErrInvalidThreshold,
		},
		{
			name:       "infinite threshold",
			workers:    1,
			windowSize: 50,
			threshold:  math.Inf(1),
			wantErr:    ErrInvalidThreshold,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analyzer, err := New(tt.workers, tt.windowSize, tt.threshold)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}

				if analyzer != nil {
					t.Fatalf("analyzer = %v, want nil", analyzer)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if analyzer == nil {
				t.Fatal("analyzer is nil")
			}

			analyzer.Close()
		})
	}
}

func TestAnalyze(t *testing.T) {
	analyzer := mustAnalyzer(t, 1, 5, 2)

	for i := 0; i < 4; i++ {
		snapshot := mustAnalyze(t, analyzer, "sensor-1", 10)

		wantMean := 10.0
		if i == 0 {
			wantMean = 0
		}

		assertFloat(t, "RollingAvg", snapshot.RollingAvg, wantMean)
		assertFloat(t, "StdDev", snapshot.StdDev, 0)
		assertFloat(t, "ZScore", snapshot.ZScore, 0)

		if snapshot.Anomaly {
			t.Fatal("Anomaly = true, want false")
		}
	}

	snapshot := mustAnalyze(t, analyzer, "sensor-1", 20)
	assertFloat(t, "RollingAvg", snapshot.RollingAvg, 10)
	assertFloat(t, "StdDev", snapshot.StdDev, 0)
	assertFloat(t, "ZScore", snapshot.ZScore, 0)

	snapshot = mustAnalyze(t, analyzer, "sensor-1", 25)
	assertFloat(t, "RollingAvg", snapshot.RollingAvg, 12)
	assertFloat(t, "StdDev", snapshot.StdDev, 4)
	assertFloat(t, "ZScore", snapshot.ZScore, 3.25)

	if !snapshot.Anomaly {
		t.Fatal("Anomaly = false, want true")
	}

	if snapshot.Threshold != 2 {
		t.Fatalf("Threshold = %v, want 2", snapshot.Threshold)
	}
}

func TestAnalyzeDeviceIsolation(t *testing.T) {
	analyzer := mustAnalyzer(t, 1, 5, 2)

	for i := 0; i < 3; i++ {
		mustAnalyze(t, analyzer, "sensor-a", 10)
		mustAnalyze(t, analyzer, "sensor-b", 100)
	}

	snapshotA := mustAnalyze(t, analyzer, "sensor-a", 10)
	snapshotB := mustAnalyze(t, analyzer, "sensor-b", 100)

	assertFloat(t, "sensor-a RollingAvg", snapshotA.RollingAvg, 10)
	assertFloat(t, "sensor-b RollingAvg", snapshotB.RollingAvg, 100)
}

func TestAnalyzeContextCanceled(t *testing.T) {
	analyzer := mustAnalyzer(t, 1, 5, 2)
	metric := mustMetric(t, "sensor-1", 10)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := analyzer.Analyze(ctx, metric)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestLatest(t *testing.T) {
	analyzer := mustAnalyzer(t, 1, 5, 2)

	if _, ok := analyzer.Latest("unknown"); ok {
		t.Fatal("Latest(unknown) = true, want false")
	}

	want := mustAnalyze(t, analyzer, "sensor-1", 42)

	got, ok := analyzer.Latest("sensor-1")
	if !ok {
		t.Fatal("Latest(sensor-1) = false, want true")
	}

	if got.DeviceID != want.DeviceID {
		t.Fatalf("DeviceID = %q, want %q", got.DeviceID, want.DeviceID)
	}

	assertFloat(t, "CPU", got.CPU, want.CPU)
}

func TestClose(t *testing.T) {
	analyzer := mustAnalyzer(t, 1, 5, 2)
	analyzer.Close()
	analyzer.Close()

	metric := mustMetric(t, "sensor-1", 10)

	_, err := analyzer.Analyze(context.Background(), metric)
	if !errors.Is(err, ErrAnalyzerClosed) {
		t.Fatalf("error = %v, want %v", err, ErrAnalyzerClosed)
	}
}

func mustAnalyzer(t *testing.T, workers, windowSize int, threshold float64) *Analyzer {
	t.Helper()

	analyzer, err := New(workers, windowSize, threshold)
	if err != nil {
		t.Fatalf("New(%d, %d, %v): %v", workers, windowSize, threshold, err)
	}

	t.Cleanup(analyzer.Close)

	return analyzer
}

func mustAnalyze(t *testing.T, analyzer *Analyzer, deviceID string, cpu float64) Snapshot {
	t.Helper()

	snapshot, err := analyzer.Analyze(context.Background(), mustMetric(t, deviceID, cpu))
	if err != nil {
		t.Fatalf("Analyze(%s, %v): %v", deviceID, cpu, err)
	}

	return snapshot
}

func mustMetric(t *testing.T, deviceID string, cpu float64) domain.Metric {
	t.Helper()

	metric, err := domain.NewMetric(deviceID, testTime, cpu, 100)
	if err != nil {
		t.Fatalf("NewMetric(%s, %v): %v", deviceID, cpu, err)
	}

	return *metric
}
