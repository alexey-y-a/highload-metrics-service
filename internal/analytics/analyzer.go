package analytics

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"sync"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/domain"
)

const jobBufferSize = 256

var (
	ErrInvalidWorkerCount = errors.New("invalid worker count")
	ErrInvalidThreshold   = errors.New("invalid threshold")
	ErrAnalyzerClosed     = errors.New("analyzer is closed")
)

type Snapshot struct {
	DeviceID   string    `json:"device_id"`
	Timestamp  time.Time `json:"timestamp"`
	CPU        float64   `json:"cpu"`
	RPS        float64   `json:"rps"`
	WindowSize int       `json:"window_size"`
	Count      int       `json:"count"`
	RollingAvg float64   `json:"rolling_avg"`
	StdDev     float64   `json:"stddev"`
	ZScore     float64   `json:"z_score"`
	Anomaly    bool      `json:"anomaly"`
	Threshold  float64   `json:"threshold"`
}

type Analyzer struct {
	shards     []*shard
	latest     sync.Map
	windowSize int
	threshold  float64

	mu        sync.RWMutex
	closed    bool
	closeOnce sync.Once
	wg        sync.WaitGroup
}

type shard struct {
	jobs chan job
	stop chan struct{}
}

type job struct {
	metric domain.Metric
	reply  chan result
}

type result struct {
	snapshot Snapshot
	err      error
}

func New(workers, windowSize int, threshold float64) (*Analyzer, error) {
	if workers <= 0 {
		return nil, fmt.Errorf("%w: workers must be positive", ErrInvalidWorkerCount)
	}

	if windowSize <= 0 {
		return nil, fmt.Errorf("%w: window size must be positive", ErrInvalidWindowSize)
	}

	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold <= 0 {
		return nil, fmt.Errorf("%w: threshold must be positive finite", ErrInvalidThreshold)
	}

	analyzer := &Analyzer{
		shards:     make([]*shard, 0, workers),
		windowSize: windowSize,
		threshold:  threshold,
	}

	for i := 0; i < workers; i++ {
		s := &shard{
			jobs: make(chan job, jobBufferSize),
			stop: make(chan struct{}),
		}

		analyzer.shards = append(analyzer.shards, s)
		analyzer.wg.Add(1)

		go analyzer.runShard(s)
	}

	return analyzer, nil
}

func (a *Analyzer) Analyze(ctx context.Context, metric domain.Metric) (Snapshot, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.closed {
		return Snapshot{}, ErrAnalyzerClosed
	}

	s := a.shardFor(metric.DeviceID)
	reply := make(chan result, 1)

	task := job{
		metric: metric,
		reply:  reply,
	}

	select {
	case s.jobs <- task:
	case <-ctx.Done():
		return Snapshot{}, fmt.Errorf("enqueue metric: %w", ctx.Err())
	}

	select {
	case res := <-reply:
		if res.err != nil {
			return Snapshot{}, res.err
		}

		return res.snapshot, nil
	case <-ctx.Done():
		return Snapshot{}, fmt.Errorf("wait analysis: %w", ctx.Err())
	}
}

func (a *Analyzer) Latest(deviceID string) (Snapshot, bool) {
	value, ok := a.latest.Load(deviceID)
	if !ok {
		return Snapshot{}, false
	}

	snapshot, ok := value.(Snapshot)
	if !ok {
		return Snapshot{}, false
	}

	return snapshot, true
}

func (a *Analyzer) Close() {
	a.closeOnce.Do(func() {
		a.mu.Lock()
		a.closed = true

		for _, s := range a.shards {
			close(s.stop)
		}

		a.mu.Unlock()
		a.wg.Wait()
	})
}

func (a *Analyzer) shardFor(deviceID string) *shard {
	h := fnv.New32a()
	_, _ = h.Write([]byte(deviceID))

	return a.shards[h.Sum32()%uint32(len(a.shards))]
}

func (a *Analyzer) runShard(s *shard) {
	defer a.wg.Done()

	windows := make(map[string]*Window)

	for {
		select {
		case task := <-s.jobs:
			snapshot, err := a.process(task.metric, windows)
			if err == nil {
				a.latest.Store(task.metric.DeviceID, snapshot)
			}

			task.reply <- result{snapshot: snapshot, err: err}
		case <-s.stop:
			return
		}
	}
}

func (a *Analyzer) process(metric domain.Metric, windows map[string]*Window) (Snapshot, error) {
	window, ok := windows[metric.DeviceID]
	if !ok {
		var err error

		window, err = NewWindow(a.windowSize)
		if err != nil {
			return Snapshot{}, fmt.Errorf("create window: %w", err)
		}
		windows[metric.DeviceID] = window
	}

	stats, err := window.Observe(metric.CPU)
	if err != nil {
		return Snapshot{}, fmt.Errorf("observe cpu: %w", err)
	}

	return Snapshot{
		DeviceID:   metric.DeviceID,
		Timestamp:  metric.Timestamp,
		CPU:        metric.CPU,
		RPS:        metric.RPS,
		WindowSize: stats.WindowSize,
		Count:      stats.Count,
		RollingAvg: stats.Mean,
		StdDev:     stats.StdDev,
		ZScore:     stats.ZScore,
		Anomaly:    math.Abs(stats.ZScore) > a.threshold,
		Threshold:  a.threshold,
	}, nil
}
