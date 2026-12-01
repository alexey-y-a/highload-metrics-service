package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sirupsen/logrus"
)

const (
	defaultAddr     = ":8080"
	shutdownTimeout = 10 * time.Second
)

func Run(ctx context.Context) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthzHandler)

	server := &http.Server{
		Addr:              defaultAddr,
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	err := server.Shutdown(shutdownCtx)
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
