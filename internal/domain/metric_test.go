package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestNewMetric(t *testing.T) {
	validTime := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		deviceID  string
		timestamp time.Time
		cpu       float64
		rps       float64
		wantErr   error
	}{
		{
			name:      "valid",
			deviceID:  "sensor-1",
			timestamp: validTime,
			cpu:       42.5,
			rps:       100,
		},
		{
			name:      "valid boundaries",
			deviceID:  "sensor_1",
			timestamp: validTime,
			cpu:       0,
			rps:       0,
		},
		{
			name:      "trim device id",
			deviceID:  " sensor.1 ",
			timestamp: validTime,
			cpu:       50,
			rps:       10,
		},
		{
			name:      "empty device id",
			deviceID:  "",
			timestamp: validTime,
			cpu:       50,
			rps:       10,
			wantErr:   ErrInvalidDeviceID,
		},
		{
			name:      "whitespace device id",
			deviceID:  "   ",
			timestamp: validTime,
			cpu:       50,
			rps:       10,
			wantErr:   ErrInvalidDeviceID,
		},
		{
			name:      "too long device id",
			deviceID:  strings.Repeat("a", maxDeviceIDLength+1),
			timestamp: validTime,
			cpu:       50,
			rps:       10,
			wantErr:   ErrInvalidDeviceID,
		},
		{
			name:      "invalid character",
			deviceID:  "sensor/1",
			timestamp: validTime,
			cpu:       50,
			rps:       10,
			wantErr:   ErrInvalidDeviceID,
		},
		{
			name:      "zero timestamp",
			deviceID:  "sensor-1",
			timestamp: time.Time{},
			cpu:       50,
			rps:       10,
			wantErr:   ErrInvalidTimestamp,
		},
		{
			name:      "negative cpu",
			deviceID:  "sensor-1",
			timestamp: validTime,
			cpu:       -1,
			rps:       10,
			wantErr:   ErrInvalidCPU,
		},
		{
			name:      "cpu too high",
			deviceID:  "sensor-1",
			timestamp: validTime,
			cpu:       101,
			rps:       10,
			wantErr:   ErrInvalidCPU,
		},
		{
			name:      "nan cpu",
			deviceID:  "sensor-1",
			timestamp: validTime,
			cpu:       math.NaN(),
			rps:       10,
			wantErr:   ErrInvalidCPU,
		},
		{
			name:      "infinite cpu",
			deviceID:  "sensor-1",
			timestamp: validTime,
			cpu:       math.Inf(1),
			rps:       10,
			wantErr:   ErrInvalidCPU,
		},
		{
			name:      "negative rps",
			deviceID:  "sensor-1",
			timestamp: validTime,
			cpu:       50,
			rps:       -1,
			wantErr:   ErrInvalidRPS,
		},
		{
			name:      "nan rps",
			deviceID:  "sensor-1",
			timestamp: validTime,
			cpu:       50,
			rps:       math.NaN(),
			wantErr:   ErrInvalidRPS,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metric, err := NewMetric(tt.deviceID, tt.timestamp, tt.cpu, tt.rps)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}

				if metric != nil {
					t.Fatalf("metric = %v, want nil", metric)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if metric == nil {
				t.Fatal("metric is nil")
			}

			if metric.DeviceID != strings.TrimSpace(tt.deviceID) {
				t.Fatalf("DeviceID = %q, want %q", metric.DeviceID, strings.TrimSpace(tt.deviceID))
			}

			if !metric.Timestamp.Equal(tt.timestamp) {
				t.Fatalf("Timestamp = %v, want %v", metric.Timestamp, tt.timestamp)
			}

			if metric.CPU != tt.cpu {
				t.Fatalf("CPU = %v, want %v", metric.CPU, tt.cpu)
			}

			if metric.RPS != tt.rps {
				t.Fatalf("RPS = %v, want %v", metric.RPS, tt.rps)
			}
		})
	}
}
