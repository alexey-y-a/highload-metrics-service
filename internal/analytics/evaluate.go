package analytics

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
)

var (
	ErrNotEnoughPoints = errors.New("not enough points")

	ErrInvalidSyntheticConfig = errors.New("invalid synthetic config")
)

type Point struct {
	Value   float64
	Anomaly bool
}

type Report struct {
	Total     int
	Warmup    int
	Evaluated int

	MAE float64

	AccuracyPercent float64

	TP int
	FP int
	TN int
	FN int

	PrecisionPercent float64
	RecallPercent    float64
	F1Percent        float64

	FalsePositiveRatePercent float64
}

func (r Report) Passed(minAccuracy, maxFalsePositiveRate float64) bool {
	return r.AccuracyPercent >= minAccuracy && r.FalsePositiveRatePercent <= maxFalsePositiveRate
}

type SyntheticConfig struct {
	Points      int
	Seed        int64
	NoiseStdDev float64
	AnomalyRate float64
	Spike       float64
}

func DefaultSyntheticConfig() SyntheticConfig {
	return SyntheticConfig{
		Points:      5000,
		Seed:        42,
		NoiseStdDev: 3,
		AnomalyRate: 0.01,
		Spike:       40,
	}
}

func GenerateSynthetic(cfg SyntheticConfig) ([]Point, error) {
	if cfg.Points <= 0 {
		return nil, fmt.Errorf("%w: points must be positive", ErrInvalidSyntheticConfig)
	}

	if cfg.NoiseStdDev < 0 {
		return nil, fmt.Errorf("%w: noise stddev must be non-negative", ErrInvalidSyntheticConfig)
	}

	if cfg.AnomalyRate < 0 || cfg.AnomalyRate > 1 {
		return nil, fmt.Errorf("%w: anomaly rate must be between 0 and 1", ErrInvalidSyntheticConfig)
	}

	if cfg.Spike <= 0 {
		return nil, fmt.Errorf("%w: spike must be positive", ErrInvalidSyntheticConfig)
	}

	//nolint:gosec // reproducible synthetic data does not require crypto randomness
	rng := rand.New(rand.NewSource(cfg.Seed))
	points := make([]Point, 0, cfg.Points)

	for i := 0; i < cfg.Points; i++ {
		baseline := 50 + 5*math.Sin(float64(i)/20)
		value := baseline + rng.NormFloat64()*cfg.NoiseStdDev

		anomaly := false
		if rng.Float64() < cfg.AnomalyRate {
			anomaly = true

			if rng.Intn(2) == 0 {
				value += cfg.Spike
			} else {
				value -= cfg.Spike
			}
		}

		value = math.Max(0, math.Min(100, value))

		points = append(points, Point{
			Value:   value,
			Anomaly: anomaly,
		})
	}

	return points, nil
}

func Evaluate(points []Point, windowSize int, threshold float64) (Report, error) {
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold <= 0 {
		return Report{}, fmt.Errorf("%w: threshold must be positive finite", ErrInvalidThreshold)
	}

	window, err := NewWindow(windowSize)
	if err != nil {
		return Report{}, err
	}

	if len(points) <= windowSize {
		return Report{}, fmt.Errorf("%w: need more than %d points", ErrNotEnoughPoints, windowSize)
	}

	report := Report{
		Total:  len(points),
		Warmup: windowSize,
	}

	var sumAbsError float64
	var sumAbsActual float64

	for i, point := range points {
		stats, observeErr := window.Observe(point.Value)
		if observeErr != nil {
			return Report{}, fmt.Errorf("observe point %d: %w", i, observeErr)
		}

		if i < windowSize {
			continue
		}

		report.Evaluated++

		absError := math.Abs(point.Value - stats.Mean)
		sumAbsError += absError
		sumAbsActual += math.Abs(point.Value)

		predicted := math.Abs(stats.ZScore) > threshold

		switch {
		case predicted && point.Anomaly:
			report.TP++
		case predicted && !point.Anomaly:
			report.FP++
		case !predicted && point.Anomaly:
			report.FN++
		default:
			report.TN++
		}
	}

	if report.Evaluated == 0 {
		return Report{}, fmt.Errorf("%w: no points after warmup", ErrNotEnoughPoints)
	}

	report.MAE = sumAbsError / float64(report.Evaluated)

	meanAbsActual := sumAbsActual / float64(report.Evaluated)
	if meanAbsActual > 0 {
		report.AccuracyPercent = 100 * (1 - report.MAE/meanAbsActual)
	}

	if report.AccuracyPercent < 0 {
		report.AccuracyPercent = 0
	}

	if report.TP+report.FP > 0 {
		report.PrecisionPercent = 100 * float64(report.TP) / float64(report.TP+report.FP)
	}

	if report.TP+report.FN > 0 {
		report.RecallPercent = 100 * float64(report.TP) / float64(report.TP+report.FN)
	}

	if report.PrecisionPercent+report.RecallPercent > 0 {
		report.F1Percent = 2 * report.PrecisionPercent * report.RecallPercent / (report.PrecisionPercent + report.RecallPercent)
	}

	if report.FP+report.TN > 0 {
		report.FalsePositiveRatePercent = 100 * float64(report.FP) / float64(report.FP+report.TN)
	}

	return report, nil
}
