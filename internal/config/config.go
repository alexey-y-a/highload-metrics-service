package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
)

const envFileName = ".env"

type Config struct {
	env *envSetting
}

type AnalyticsConfig struct {
	Workers    int
	WindowSize int
	ZThreshold float64
}

type envSetting struct {
	ServerHost string `env:"SERVER_HOST" env-default:"0.0.0.0"`
	ServerPort int    `env:"SERVER_PORT" env-default:"8080"`

	LogLevel  string `env:"LOG_LEVEL" env-default:"info"`
	LogFormat string `env:"LOG_FORMAT" env-default:"text"`

	ShutdownTimeout   time.Duration `env:"SHUTDOWN_TIMEOUT" env-default:"10s"`
	ReadHeaderTimeout time.Duration `env:"READ_HEADER_TIMEOUT" env-default:"3s"`

	AnalyticsWorkers    int     `env:"ANALYTICS_WORKERS" env-default:"4"`
	AnalyticsWindowSize int     `env:"ANALYTICS_WINDOW_SIZE" env-default:"50"`
	AnalyticsZThreshold float64 `env:"ANALYTICS_Z_THRESHOLD" env-default:"2.0"`
}

func Load() (*Config, error) {
	env := &envSetting{}

	_, err := os.Stat(envFileName)
	switch {
	case err == nil:
		loadErr := godotenv.Load(envFileName)
		if loadErr != nil {
			return nil, fmt.Errorf("load config file %s: %w", envFileName, loadErr)
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, fmt.Errorf("stat config file %s: %w", envFileName, err)
	}

	readErr := cleanenv.ReadEnv(env)
	if readErr != nil {
		return nil, fmt.Errorf("read environment: %w", readErr)
	}

	return &Config{env: env}, nil
}

func (c *Config) GetServerAddr() string {
	return net.JoinHostPort(c.env.ServerHost, strconv.Itoa(c.env.ServerPort))
}

func (c *Config) GetLogLevel() string {
	return c.env.LogLevel
}

func (c *Config) GetLogFormat() string {
	return c.env.LogFormat
}

func (c *Config) GetShutdownTimeout() time.Duration {
	return c.env.ShutdownTimeout
}

func (c *Config) GetReadHeaderTimeout() time.Duration {
	return c.env.ReadHeaderTimeout
}

func (c *Config) GetAnalyticsConfig() AnalyticsConfig {
	return AnalyticsConfig{
		Workers:    c.env.AnalyticsWorkers,
		WindowSize: c.env.AnalyticsWindowSize,
		ZThreshold: c.env.AnalyticsZThreshold,
	}
}
