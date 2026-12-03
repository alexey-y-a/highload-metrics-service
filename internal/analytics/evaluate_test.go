package analytics

import (
	"errors"
	"math"
	"testing"
)

func TestEvaluateConstantSeries(t *testing.T) {
	points := make([]Point, 100)
	for i := range points {
		points[i] = Point{Value: 10}
	}

	report, err := Evaluate(points, 10, 2)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if report.AccuracyPercent != 100 {
		t.Fatalf("AccuracyPercent = %v, want 100", report.AccuracyPercent)
	}

	if report.FalsePositiveRatePercent != 0 {
		t.Fatalf("FalsePositiveRatePercent = %v, want 0", report.FalsePositiveRatePercent)
	}

	if report.TP != 0 || report.FP != 0 || report.FN != 0 {
		t.Fatalf("TP=%d FP=%d FN=%d, want all 0", report.TP, report.FP, report.FN)
	}
}

func TestEvaluateDetectsAnomaly(t *testing.T) {
	points := []Point{
		{Value: 10},
		{Value: 12},
		{Value: 14},
		{Value: 16},
		{Value: 18},
		{Value: 10},
		{Value: 12},
		{Value: 14},
		{Value: 16},
		{Value: 18},
		{Value: 100, Anomaly: true},
	}

	report, err := Evaluate(points, 5, 2)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if report.TP != 1 {
		t.Fatalf("TP = %d, want 1", report.TP)
	}

	if report.FP != 0 {
		t.Fatalf("FP = %d, want 0", report.FP)
	}

	if report.FN != 0 {
		t.Fatalf("FN = %d, want 0", report.FN)
	}
}

func TestEvaluateSynthetic(t *testing.T) {
	series, err := GenerateSynthetic(DefaultSyntheticConfig())
	if err != nil {
		t.Fatalf("GenerateSynthetic: %v", err)
	}

	report, err := Evaluate(series, 50, 2)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	t.Logf("accuracy=%.2f%% fpr=%.2f%% TP=%d FP=%d TN=%d FN=%d",
		report.AccuracyPercent,
		report.FalsePositiveRatePercent,
		report.TP,
		report.FP,
		report.TN,
		report.FN,
	)

	if report.AccuracyPercent < 70 {
		t.Fatalf("AccuracyPercent = %.2f, want >= 70", report.AccuracyPercent)
	}

	if report.FalsePositiveRatePercent > 10 {
		t.Fatalf("FalsePositiveRatePercent = %.2f, want <= 10", report.FalsePositiveRatePercent)
	}

	if report.TP == 0 {
		t.Fatal("TP = 0, want > 0")
	}
}

func TestGenerateSyntheticDeterministic(t *testing.T) {
	cfg := DefaultSyntheticConfig()

	first, err := GenerateSynthetic(cfg)
	if err != nil {
		t.Fatalf("GenerateSynthetic first: %v", err)
	}

	second, err := GenerateSynthetic(cfg)
	if err != nil {
		t.Fatalf("GenerateSynthetic second: %v", err)
	}

	for i := 0; i < 10; i++ {
		if math.Abs(first[i].Value-second[i].Value) > 1e-9 {
			t.Fatalf("point %d differs: %v != %v", i, first[i].Value, second[i].Value)
		}
	}
}

func TestEvaluateInvalid(t *testing.T) {
	tests := []struct {
		name       string
		points     []Point
		windowSize int
		threshold  float64
		wantErr    error
	}{
		{
			name:       "empty points",
			windowSize: 10,
			threshold:  2,
			wantErr:    ErrNotEnoughPoints,
		},
		{
			name:       "zero window",
			points:     []Point{{Value: 1}, {Value: 2}},
			windowSize: 0,
			threshold:  2,
			wantErr:    ErrInvalidWindowSize,
		},
		{
			name:       "zero threshold",
			points:     []Point{{Value: 1}, {Value: 2}},
			windowSize: 1,
			threshold:  0,
			wantErr:    ErrInvalidThreshold,
		},
		{
			name:       "not enough after warmup",
			points:     []Point{{Value: 1}, {Value: 2}, {Value: 3}},
			windowSize: 3,
			threshold:  2,
			wantErr:    ErrNotEnoughPoints,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Evaluate(tt.points, tt.windowSize, tt.threshold)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestGenerateSyntheticInvalid(t *testing.T) {
	tests := []struct {
		name string
		cfg  SyntheticConfig
	}{
		{
			name: "zero points",
			cfg:  SyntheticConfig{Points: 0, NoiseStdDev: 1, AnomalyRate: 0.1, Spike: 1},
		},
		{
			name: "negative noise",
			cfg:  SyntheticConfig{Points: 10, NoiseStdDev: -1, AnomalyRate: 0.1, Spike: 1},
		},
		{
			name: "invalid anomaly rate",
			cfg:  SyntheticConfig{Points: 10, NoiseStdDev: 1, AnomalyRate: 1.1, Spike: 1},
		},
		{
			name: "zero spike",
			cfg:  SyntheticConfig{Points: 10, NoiseStdDev: 1, AnomalyRate: 0.1, Spike: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := GenerateSynthetic(tt.cfg)
			if !errors.Is(err, ErrInvalidSyntheticConfig) {
				t.Fatalf("error = %v, want %v", err, ErrInvalidSyntheticConfig)
			}
		})
	}
}

func TestReportPassed(t *testing.T) {
	report := Report{
		AccuracyPercent:          80,
		FalsePositiveRatePercent: 5,
	}

	if !report.Passed(70, 10) {
		t.Fatal("Passed(70, 10) = false, want true")
	}

	if report.Passed(90, 10) {
		t.Fatal("Passed(90, 10) = true, want false")
	}

	if report.Passed(70, 3) {
		t.Fatal("Passed(70, 3) = true, want false")
	}
}
