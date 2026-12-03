package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
	"github.com/alicebob/miniredis/v2"
)

func TestRedisSetGet(t *testing.T) {
	mr := miniredis.RunT(t)

	cache, err := NewRedis(context.Background(), RedisConfig{
		Addr: mr.Addr(),
		TTL:  time.Minute,
	})
	if err != nil {
		t.Fatalf("NewRedis: %v", err)
	}

	t.Cleanup(func() {
		_ = cache.Close()
	})

	want := analytics.Snapshot{
		DeviceID:   "sensor-1",
		CPU:        42.5,
		RPS:        100,
		WindowSize: 50,
		Count:      10,
		RollingAvg: 40,
		StdDev:     2,
		ZScore:     1.25,
		Anomaly:    false,
		Threshold:  2,
	}

	err = cache.SetSnapshot(context.Background(), want)
	if err != nil {
		t.Fatalf("SetSnapshot: %v", err)
	}

	got, ok, err := cache.GetSnapshot(context.Background(), want.DeviceID)
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}

	if !ok {
		t.Fatal("GetSnapshot() ok = false, want true")
	}

	if got.DeviceID != want.DeviceID {
		t.Fatalf("DeviceID = %q, want %q", got.DeviceID, want.DeviceID)
	}

	if got.RollingAvg != want.RollingAvg {
		t.Fatalf("RollingAvg = %v, want %v", got.RollingAvg, want.RollingAvg)
	}
}

func TestRedisMiss(t *testing.T) {
	mr := miniredis.RunT(t)

	cache, err := NewRedis(context.Background(), RedisConfig{
		Addr: mr.Addr(),
		TTL:  time.Minute,
	})
	if err != nil {
		t.Fatalf("NewRedis: %v", err)
	}

	t.Cleanup(func() {
		_ = cache.Close()
	})

	_, ok, err := cache.GetSnapshot(context.Background(), "unknown")
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}

	if ok {
		t.Fatal("GetSnapshot() ok = true, want false")
	}
}

func TestRedisTTL(t *testing.T) {
	mr := miniredis.RunT(t)

	cache, err := NewRedis(context.Background(), RedisConfig{
		Addr: mr.Addr(),
		TTL:  time.Second,
	})
	if err != nil {
		t.Fatalf("NewRedis: %v", err)
	}

	t.Cleanup(func() {
		_ = cache.Close()
	})

	err = cache.SetSnapshot(context.Background(), analytics.Snapshot{DeviceID: "sensor-1"})
	if err != nil {
		t.Fatalf("SetSnapshot: %v", err)
	}

	mr.FastForward(2 * time.Second)

	_, ok, err := cache.GetSnapshot(context.Background(), "sensor-1")
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}

	if ok {
		t.Fatal("GetSnapshot() ok = true after TTL, want false")
	}
}

func TestRedisInvalidTTL(t *testing.T) {
	_, err := NewRedis(context.Background(), RedisConfig{
		Addr: "localhost:6379",
		TTL:  0,
	})

	if !errors.Is(err, ErrInvalidTTL) {
		t.Fatalf("error = %v, want %v", err, ErrInvalidTTL)
	}
}

func TestNoop(t *testing.T) {
	cache := NewNoop()

	err := cache.SetSnapshot(context.Background(), analytics.Snapshot{DeviceID: "sensor-1"})
	if err != nil {
		t.Fatalf("SetSnapshot: %v", err)
	}

	_, ok, err := cache.GetSnapshot(context.Background(), "sensor-1")
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}

	if ok {
		t.Fatal("GetSnapshot() ok = true, want false")
	}

	if err := cache.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
