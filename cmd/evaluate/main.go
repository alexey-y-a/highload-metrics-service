package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
)

func main() {
	err := run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "evaluate: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	points := flag.Int("points", 5000, "number of synthetic points")
	window := flag.Int("window", 50, "rolling window size")
	threshold := flag.Float64("threshold", 2.0, "z-score anomaly threshold")
	seed := flag.Int64("seed", 42, "random seed")
	noise := flag.Float64("noise", 3.0, "noise standard deviation")
	anomalyRate := flag.Float64("anomaly-rate", 0.01, "anomaly probability")
	spike := flag.Float64("spike", 40.0, "anomaly spike magnitude")
	minAccuracy := flag.Float64("min-accuracy", 70.0, "minimum accuracy percent")
	maxFPR := flag.Float64("max-fpr", 10.0, "maximum false positive rate percent")

	flag.Parse()

	cfg := analytics.SyntheticConfig{
		Points:      *points,
		Seed:        *seed,
		NoiseStdDev: *noise,
		AnomalyRate: *anomalyRate,
		Spike:       *spike,
	}

	series, err := analytics.GenerateSynthetic(cfg)
	if err != nil {
		return fmt.Errorf("generate synthetic: %w", err)
	}

	report, err := analytics.Evaluate(series, *window, *threshold)
	if err != nil {
		return fmt.Errorf("evaluate: %w", err)
	}

	fmt.Println("Synthetic evaluation")
	fmt.Printf("points=%d seed=%d window=%d threshold=%.2f\n", *points, *seed, *window, *threshold)
	fmt.Printf("noise_stddev=%.2f anomaly_rate=%.3f spike=%.2f\n", *noise, *anomalyRate, *spike)
	fmt.Printf("evaluated=%d warmup=%d\n", report.Evaluated, report.Warmup)
	fmt.Printf("MAE=%.3f\n", report.MAE)
	fmt.Printf("accuracy=%.2f%% (target >= %.2f%%)\n", report.AccuracyPercent, *minAccuracy)
	fmt.Printf("TP=%d FP=%d TN=%d FN=%d\n", report.TP, report.FP, report.TN, report.FN)
	fmt.Printf("precision=%.2f%% recall=%.2f%% F1=%.2f%%\n", report.PrecisionPercent, report.RecallPercent, report.F1Percent)
	fmt.Printf("false_positive_rate=%.2f%% (target <= %.2f%%)\n", report.FalsePositiveRatePercent, *maxFPR)

	if !report.Passed(*minAccuracy, *maxFPR) {
		fmt.Println("result=FAIL")
		return fmt.Errorf("quality gates failed")
	}

	fmt.Println("result=PASS")

	return nil
}
