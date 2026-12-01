package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/alexey-y-a/highload-metrics-service/internal/config"
	"github.com/alexey-y-a/highload-metrics-service/internal/logger"
	"github.com/sirupsen/logrus"
)

func Run(ctx context.Context) {
	cfg, err := config.Load()
	if err != nil {
		logrus.WithError(err).Panic("load config")
	}

	log := logger.New(cfg.GetLogLevel(), cfg.GetLogFormat())

	log.WithFields(logger.Fields{
		"addr":       cfg.GetServerAddr(),
		"log_level":  cfg.GetLogLevel(),
		"log_format": cfg.GetLogFormat(),
	}).Info("application starting")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthzHandler)

	server := &http.Server{
		Addr:              cfg.GetServerAddr(),
		Handler:           mux,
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
			logrus.WithError(err).Panic("http server failed")
		}

		return
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.GetShutdownTimeout())
	defer cancel()

	err = server.Shutdown(shutdownCtx)
	if err != nil {
		logrus.WithError(err).Panic("shutdown http server")
	}

	err = <-serverErr
	err = normalizeServerError(err)
	if err != nil {
		logrus.WithError(err).Panic("http server failed")
	}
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
