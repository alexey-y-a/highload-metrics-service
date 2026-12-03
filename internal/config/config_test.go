package config

import (
	"testing"
	"time"
)

func TestGetServerAddr(t *testing.T) {
	tests := []struct {
		name string
		host string
		port int
		want string
	}{
		{
			name: "ipv4",
			host: "127.0.0.1",
			port: 8080,
			want: "127.0.0.1:8080",
		},
		{
			name: "ipv6",
			host: "::1",
			port: 8080,
			want: "[::1]:8080",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := &Config{
				env: &envSetting{
					ServerHost: test.host,
					ServerPort: test.port,
				},
			}

			got := cfg.GetServerAddr()
			if got != test.want {
				t.Fatalf("GetServerAddr() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestGetAnalyticsConfig(t *testing.T) {
	cfg := &Config{
		env: &envSetting{
			AnalyticsWorkers:    4,
			AnalyticsWindowSize: 50,
			AnalyticsZThreshold: 2.0,
		},
	}

	want := AnalyticsConfig{
		Workers:    4,
		WindowSize: 50,
		ZThreshold: 2.0,
	}

	got := cfg.GetAnalyticsConfig()
	if got != want {
		t.Fatalf("GetAnalyticsConfig() = %+v, want %+v", got, want)
	}
}

func TestGetRedisConfig(t *testing.T) {
	cfg := &Config{
		env: &envSetting{
			RedisAddr:     "localhost:6379",
			RedisPassword: "secret",
			RedisDB:       1,
			CacheTTL:      5 * time.Minute,
		},
	}

	want := RedisConfig{
		Addr:     "localhost:6379",
		Password: "secret",
		DB:       1,
		TTL:      5 * time.Minute,
	}

	got := cfg.GetRedisConfig()
	if got != want {
		t.Fatalf("GetRedisConfig() = %+v, want %+v", got, want)
	}
}
