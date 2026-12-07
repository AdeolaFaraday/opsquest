package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/AdeolaFaraday/opsquest/internal/config"
	"github.com/AdeolaFaraday/opsquest/internal/platform/httpserver"
	"github.com/AdeolaFaraday/opsquest/internal/platform/logger"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "application error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log, err := logger.New(cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	srv := httpserver.New(cfg, log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		log.Info("starting http server",
			slog.String("app", cfg.AppName),
			slog.String("version", cfg.AppVersion),
			slog.String("addr", cfg.HTTPAddr),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	var errs []error
	var serverExited bool

	select {
	case err := <-serverErr:
		serverExited = true
		if err != nil {
			errs = append(errs, fmt.Errorf("listen and serve: %w", err))
			log.Error("http server stopped unexpectedly", slog.String("error", err.Error()))
		}
	case <-ctx.Done():
		log.Info("shutdown signal received", slog.Duration("timeout", cfg.ShutdownTimeout))
	}

	// Common shutdown path for both OS signals and unexpected server failures.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		errs = append(errs, fmt.Errorf("graceful shutdown: %w", err))
		log.Error("graceful shutdown failed, forcing close", slog.String("error", err.Error()))
		if closeErr := srv.Close(); closeErr != nil {
			errs = append(errs, fmt.Errorf("force close: %w", closeErr))
		}
	}

	if !serverExited {
		if err := <-serverErr; err != nil {
			errs = append(errs, fmt.Errorf("listen and serve: %w", err))
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	log.Info("http server stopped cleanly")
	return nil
}
