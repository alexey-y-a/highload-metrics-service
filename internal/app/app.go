package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/pprof"

	"github.com/alexey-y-a/highload-metrics-service/internal/analytics"
	"github.com/alexey-y-a/highload-metrics-service/internal/cache"
	"github.com/alexey-y-a/highload-metrics-service/internal/config"
	metricshandler "github.com/alexey-y-a/highload-metrics-service/internal/handler/metrics"
	"github.com/alexey-y-a/highload-metrics-service/internal/logger"
	"github.com/alexey-y-a/highload-metrics-service/internal/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/sirupsen/logrus"
)

func Run(ctx context.Context) {
	cfg, err := config.Load()
	if err != nil {
		logrus.WithError(err).Panic("load config")
	}

	log := logger.New(cfg.GetLogLevel(), cfg.GetLogFormat())

	analyticsCfg := cfg.GetAnalyticsConfig()

	analyzer, err := analytics.New(analyticsCfg.Workers, analyticsCfg.WindowSize, analyticsCfg.ZThreshold)
	if err != nil {
		log.WithError(err).Panic("create analyzer")
	}
	defer analyzer.Close()

	redisCfg := cfg.GetRedisConfig()

	var snapshotCache cache.Cache

	redisCache, err := cache.NewRedis(ctx, cache.RedisConfig{
		Addr:     redisCfg.Addr,
		Password: redisCfg.Password,
		DB:       redisCfg.DB,
		TTL:      redisCfg.TTL,
	})
	if err != nil {
		log.WithError(err).Warn("redis cache disabled")
		snapshotCache = cache.NewNoop()
	} else {
		defer func() {
			closeErr := redisCache.Close()
			if closeErr != nil {
				log.WithError(closeErr).Warn("close redis cache")
			}
		}()

		snapshotCache = redisCache
		log.WithField("addr", redisCfg.Addr).Info("redis cache enabled")
	}

	log.WithFields(logger.Fields{
		"addr":        cfg.GetServerAddr(),
		"log_level":   cfg.GetLogLevel(),
		"log_format":  cfg.GetLogFormat(),
		"workers":     analyticsCfg.Workers,
		"window_size": analyticsCfg.WindowSize,
		"z_threshold": analyticsCfg.ZThreshold,
	}).Info("application starting")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthzHandler)
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)

	metricsHandler := metricshandler.New(analyzer, snapshotCache, log)
	metricsHandler.RegisterRoutes(mux)

	handler := middleware.Chain(
		mux,
		middleware.RequestID(),
		middleware.Logging(log),
		middleware.Metrics(),
		middleware.Recover(log),
	)

	server := &http.Server{
		Addr:              cfg.GetServerAddr(),
		Handler:           handler,
		ReadHeaderTimeout: cfg.GetReadHeaderTimeout(),
	}

	serverErr := make(chan error, 1)

	go func() {
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		err = normalizeServerError(err)
		if err != nil {
			log.WithError(err).Panic("http server failed")
		}

		return
	case <-ctx.Done():
		log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.GetShutdownTimeout())
	defer cancel()

	err = server.Shutdown(shutdownCtx)
	if err != nil {
		log.WithError(err).Panic("shutdown http server")
	}

	err = <-serverErr
	err = normalizeServerError(err)
	if err != nil {
		log.WithError(err).Panic("http server failed")
	}

	log.Info("application stopped")
}

func normalizeServerError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return fmt.Errorf("http server: %w", err)
}

func healthzHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
