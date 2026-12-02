package domain

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxDeviceIDLength = 64
	minCPU            = 0.0
	maxCPU            = 100.0
	minRPS            = 0.0
)

var (
	ErrInvalidDeviceID  = errors.New("invalid device_id")
	ErrInvalidTimestamp = errors.New("invalid timestamp")
	ErrInvalidCPU       = errors.New("invalid cpu")
	ErrInvalidRPS       = errors.New("invalid rps")
)

type Metric struct {
	DeviceID  string    `json:"device_id"`
	Timestamp time.Time `json:"timestamp"`
	CPU       float64   `json:"cpu"`
	RPS       float64   `json:"rps"`
}

func NewMetric(deviceID string, timestamp time.Time, cpu, rps float64) (*Metric, error) {
	deviceID = strings.TrimSpace(deviceID)

	err := validateDeviceID(deviceID)
	if err != nil {
		return nil, err
	}

	if timestamp.IsZero() {
		return nil, fmt.Errorf("%w: timestamp is zero", ErrInvalidTimestamp)
	}

	if math.IsNaN(cpu) || math.IsInf(cpu, 0) || cpu < minCPU || cpu > maxCPU {
		return nil, fmt.Errorf("%w: cpu must be between %.0f and %.0f", ErrInvalidCPU, minCPU, maxCPU)
	}

	if math.IsNaN(rps) || math.IsInf(rps, 0) || rps < minRPS {
		return nil, fmt.Errorf("%w: rps must be a finite non-negative number", ErrInvalidRPS)
	}

	return &Metric{
		DeviceID:  deviceID,
		Timestamp: timestamp,
		CPU:       cpu,
		RPS:       rps,
	}, nil
}

func validateDeviceID(deviceID string) error {
	if deviceID == "" {
		return fmt.Errorf("%w: device_id is empty", ErrInvalidDeviceID)
	}

	if utf8.RuneCountInString(deviceID) > maxDeviceIDLength {
		return fmt.Errorf("%w: device_id is longer than %d characters", ErrInvalidDeviceID, maxDeviceIDLength)
	}

	for _, r := range deviceID {
		if isAllowedDeviceIDChar(r) {
			continue
		}
		return fmt.Errorf("%w: device_id contains invalid character %q", ErrInvalidDeviceID, r)
	}

	return nil
}

func isAllowedDeviceIDChar(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z':
		return true
	case r >= 'A' && r <= 'Z':
		return true
	case r >= '0' && r <= '9':
		return true
	case r == '-', r == '_', r == '.':
		return true
	default:
		return false
	}
}
