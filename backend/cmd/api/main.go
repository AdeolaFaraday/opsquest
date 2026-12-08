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

// main is the entry point (like index.js in Node).
// We keep it tiny and delegate to run() so `defer` cleanup always runs
// before we exit on error (calling os.Exit directly skips defers).
func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "application error: %v\n", err)
		os.Exit(1) // Similar to process.exit(1) in Node.js.
	}
}

// run wires dependencies (config -> logger -> server) and manages the app lifecycle.
func run() error {
	// 1. Load & validate env vars upfront (similar to validating process.env at boot).
	cfg, err := config.Load()
	if err != nil {
		// %w wraps the original error so callers can still inspect it later.
		return fmt.Errorf("load config: %w", err)
	}

	// 2. Create a structured JSON logger writing to stdout (like pino/winston in Node).
	log, err := logger.New(cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	// 3. Build the HTTP server with explicit dependencies (no global state).
	srv := httpserver.New(cfg, log)

	// 4. Listen for OS stop signals (Ctrl+C / SIGTERM, like process.on('SIGTERM') in Node).
	// When a signal arrives, ctx.Done() closes automatically.
	// `defer stop()` schedules cleanup to run right before run() returns (like try/finally).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 5. Start the server in a background goroutine (lightweight thread).
	// Unlike Node's non-blocking event loop, srv.ListenAndServe() blocks its goroutine,
	// so we run it with `go func() { ... }()` and send any result back over a channel.
	// Capacity 1 (buffered) ensures the goroutine can send and exit without blocking.
	serverErr := make(chan error, 1)
	go func() {
		log.Info("starting http server",
			slog.String("app", cfg.AppName),
			slog.String("version", cfg.AppVersion),
			slog.String("addr", cfg.HTTPAddr),
		)
		// http.ErrServerClosed is expected when srv.Shutdown() stops the server.
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	var errs []error
	var serverExited bool

	// 6. Wait for whichever happens first: a server crash OR an OS shutdown signal.
	// `select` is like Promise.race() across channels.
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

	// 7. Common graceful shutdown path (like server.close() with a timeout in Node).
	// Give in-flight requests up to cfg.ShutdownTimeout to finish cleanly.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		errs = append(errs, fmt.Errorf("graceful shutdown: %w", err))
		log.Error("graceful shutdown failed, forcing close", slog.String("error", err.Error()))
		// Fallback: forcefully close remaining connections if graceful shutdown timed out.
		if closeErr := srv.Close(); closeErr != nil {
			errs = append(errs, fmt.Errorf("force close: %w", closeErr))
		}
	}

	// 8. If we entered shutdown via an OS signal, wait for the server goroutine
	// to finish exiting so we don't leak it or miss a late error.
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
