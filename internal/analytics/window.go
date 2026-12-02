package analytics

import (
	"errors"
	"fmt"
	"math"
)

const minStdDev = 1e-9

var (
	ErrInvalidWindowSize = errors.New("invalid window size")
	ErrInvalidValue      = errors.New("invalid value")
)

type Stats struct {
	WindowSize int
	Count      int
	Mean       float64
	StdDev     float64
	ZScore     float64
	Value      float64
}

type Window struct {
	size   int
	values []float64
	next   int
	count  int
	sum    float64
	sumSq  float64
}

func NewWindow(size int) (*Window, error) {
	if size <= 0 {
		return nil, fmt.Errorf("%w: size must be positive", ErrInvalidWindowSize)
	}

	return &Window{
		size:   size,
		values: make([]float64, size),
	}, nil
}

func (w *Window) Observe(value float64) (Stats, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return Stats{}, fmt.Errorf("%w: value must be finite", ErrInvalidValue)
	}

	stats := Stats{
		WindowSize: w.size,
		Count:      w.count,
		Mean:       w.Mean(),
		StdDev:     w.StdDev(),
		Value:      value,
	}

	if w.count >= 2 && stats.StdDev > minStdDev {
		stats.ZScore = (value - stats.Mean) / stats.StdDev
	}

	w.add(value)

	return stats, nil
}

func (w *Window) Mean() float64 {
	if w.count == 0 {
		return 0
	}

	return w.sum / float64(w.count)
}

func (w *Window) StdDev() float64 {
	if w.count == 0 {
		return 0
	}

	mean := w.sum / float64(w.count)
	variance := w.sumSq/float64(w.count) - mean*mean
	if variance < 0 {
		variance = 0
	}

	return math.Sqrt(variance)
}

func (w *Window) Count() int {
	return w.count
}

func (w *Window) Size() int {
	return w.size
}

func (w *Window) Values() []float64 {
	result := make([]float64, 0, w.count)

	for i := 0; i < w.count; i++ {
		index := (w.next - w.count + i + w.size) % w.size
		result = append(result, w.values[index])
	}

	return result
}

func (w *Window) add(value float64) {
	if w.count == w.size {
		old := w.values[w.next]
		w.sum -= old
		w.sumSq -= old * old
	} else {
		w.count++
	}

	w.values[w.next] = value
	w.sum += value
	w.sumSq += value * value
	w.next = (w.next + 1) % w.size
}
