package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
	"github.com/redis/go-redis/v9"
)

const snapshotKeyPrefix = "snapshot:"

var ErrInvalidTTL = errors.New("invalid cache ttl")

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	TTL      time.Duration
}

type Redis struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedis(ctx context.Context, cfg RedisConfig) (*Redis, error) {
	if cfg.TTL <= 0 {
		return nil, fmt.Errorf("%w: ttl must be positive", ErrInvalidTTL)
	}

	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	err := client.Ping(pingCtx).Err()
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return &Redis{
		client: client,
		ttl:    cfg.TTL,
	}, nil
}

func (r *Redis) SetSnapshot(ctx context.Context, snapshot analytics.Snapshot) error {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}

	key := snapshotKey(snapshot.DeviceID)

	err = r.client.Set(ctx, key, data, r.ttl).Err()
	if err != nil {
		return fmt.Errorf("set snapshot: %w", err)
	}

	return nil
}

func (r *Redis) GetSnapshot(ctx context.Context, deviceID string) (analytics.Snapshot, bool, error) {
	key := snapshotKey(deviceID)

	data, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return analytics.Snapshot{}, false, nil
	}

	if err != nil {
		return analytics.Snapshot{}, false, fmt.Errorf("get snapshot: %w", err)
	}

	var snapshot analytics.Snapshot

	err = json.Unmarshal(data, &snapshot)
	if err != nil {
		return analytics.Snapshot{}, false, fmt.Errorf("unmarshal snapshot: %w", err)
	}

	return snapshot, true, nil
}

func (r *Redis) Close() error {
	err := r.client.Close()
	if err != nil {
		return fmt.Errorf("close redis: %w", err)
	}

	return nil
}

func snapshotKey(deviceID string) string {
	return snapshotKeyPrefix + deviceID
}
