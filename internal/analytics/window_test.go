package analytics

import (
	"errors"
	"math"
	"testing"
)

func TestNewWindow(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		wantErr error
	}{
		{
			name: "valid",
			size: 50,
		},
		{
			name:    "zero size",
			size:    0,
			wantErr: ErrInvalidWindowSize,
		},
		{
			name:    "negative size",
			size:    -1,
			wantErr: ErrInvalidWindowSize,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window, err := NewWindow(tt.size)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}

				if window != nil {
					t.Fatalf("window = %v, want nil", window)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if window == nil {
				t.Fatal("window is nil")
			}

			if window.Size() != tt.size {
				t.Fatalf("Size() = %d, want %d", window.Size(), tt.size)
			}
		})
	}
}

func TestWindowMeanAndStdDev(t *testing.T) {
	tests := []struct {
		name       string
		size       int
		values     []float64
		wantCount  int
		wantMean   float64
		wantStdDev float64
		wantValues []float64
	}{
		{
			name:      "empty",
			size:      3,
			wantMean:  0,
			wantCount: 0,
		},
		{
			name:      "one value",
			size:      3,
			values:    []float64{10},
			wantCount: 1,
			wantMean:  10,
		},
		{
			name:       "three values",
			size:       3,
			values:     []float64{1, 2, 3},
			wantCount:  3,
			wantMean:   2,
			wantStdDev: math.Sqrt(2.0 / 3.0),
			wantValues: []float64{1, 2, 3},
		},
		{
			name:       "sliding window",
			size:       3,
			values:     []float64{1, 2, 3, 4},
			wantCount:  3,
			wantMean:   3,
			wantStdDev: math.Sqrt(2.0 / 3.0),
			wantValues: []float64{2, 3, 4},
		},
		{
			name:       "wraparound",
			size:       3,
			values:     []float64{1, 2, 3, 4, 5, 6, 7},
			wantCount:  3,
			wantMean:   6,
			wantStdDev: math.Sqrt(2.0 / 3.0),
			wantValues: []float64{5, 6, 7},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := mustWindow(t, tt.size)

			for _, value := range tt.values {
				mustObserve(t, window, value)
			}

			if window.Count() != tt.wantCount {
				t.Fatalf("Count() = %d, want %d", window.Count(), tt.wantCount)
			}

			assertFloat(t, "Mean()", window.Mean(), tt.wantMean)
			assertFloat(t, "StdDev()", window.StdDev(), tt.wantStdDev)

			if tt.wantValues != nil {
				assertValues(t, window.Values(), tt.wantValues)
			}
		})
	}
}

func TestWindowObserveStats(t *testing.T) {
	window := mustWindow(t, 5)

	for i := 0; i < 4; i++ {
		stats := mustObserve(t, window, 10)
		assertFloat(t, "ZScore", stats.ZScore, 0)
	}

	stats := mustObserve(t, window, 20)
	if stats.Count != 4 {
		t.Fatalf("Count = %d, want 4", stats.Count)
	}
	assertFloat(t, "Mean", stats.Mean, 10)
	assertFloat(t, "StdDev", stats.StdDev, 0)
	assertFloat(t, "ZScore", stats.ZScore, 0)

	stats = mustObserve(t, window, 20)
	assertFloat(t, "Mean", stats.Mean, 12)
	assertFloat(t, "StdDev", stats.StdDev, 4)
	assertFloat(t, "ZScore", stats.ZScore, 2)
}

func TestWindowObserveAnomaly(t *testing.T) {
	window := mustWindow(t, 5)

	for _, value := range []float64{10, 12, 14, 16, 18} {
		mustObserve(t, window, value)
	}

	stats := mustObserve(t, window, 25)

	if stats.ZScore <= 2 {
		t.Fatalf("ZScore = %v, want > 2", stats.ZScore)
	}
}

func TestWindowObserveInvalidValue(t *testing.T) {
	tests := []struct {
		name  string
		value float64
	}{
		{
			name:  "nan",
			value: math.NaN(),
		},
		{
			name:  "positive infinity",
			value: math.Inf(1),
		},
		{
			name:  "negative infinity",
			value: math.Inf(-1),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window := mustWindow(t, 3)

			_, err := window.Observe(tt.value)

			if !errors.Is(err, ErrInvalidValue) {
				t.Fatalf("error = %v, want %v", err, ErrInvalidValue)
			}

			if window.Count() != 0 {
				t.Fatalf("Count() = %d, want 0", window.Count())
			}
		})
	}
}

func TestWindowValuesReturnsCopy(t *testing.T) {
	window := mustWindow(t, 3)

	for _, value := range []float64{1, 2, 3} {
		mustObserve(t, window, value)
	}

	values := window.Values()
	values[0] = 100

	assertValues(t, window.Values(), []float64{1, 2, 3})
}

func mustWindow(t *testing.T, size int) *Window {
	t.Helper()

	window, err := NewWindow(size)
	if err != nil {
		t.Fatalf("NewWindow(%d): %v", size, err)
	}

	return window
}

func mustObserve(t *testing.T, window *Window, value float64) Stats {
	t.Helper()

	stats, err := window.Observe(value)
	if err != nil {
		t.Fatalf("Observe(%v): %v", value, err)
	}

	return stats
}

func assertFloat(t *testing.T, name string, got, want float64) {
	t.Helper()

	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func assertValues(t *testing.T, got, want []float64) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("len(values) = %d, want %d", len(got), len(want))
	}

	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("Values()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}
