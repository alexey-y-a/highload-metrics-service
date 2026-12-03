package cache

import (
	"context"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
)

type Cache interface {
	SetSnapshot(ctx context.Context, snapshot analytics.Snapshot) error
	GetSnapshot(ctx context.Context, deviceID string) (analytics.Snapshot, bool, error)
	Close() error
}

type Noop struct{}

func NewNoop() *Noop {
	return &Noop{}
}

func (n *Noop) SetSnapshot(_ context.Context, _ analytics.Snapshot) error {
	return nil
}

func (n *Noop) GetSnapshot(_ context.Context, _ string) (analytics.Snapshot, bool, error) {
	return analytics.Snapshot{}, false, nil
}

func (n *Noop) Close() error {
	return nil
}
