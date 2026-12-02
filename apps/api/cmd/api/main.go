// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Command api runs the KoliKaja HTTP API. "api healthcheck" probes the local readiness
// endpoint and is used as the container health check (the image has no shell or curl).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // dormitory time zones work in minimal images

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/madarlevi/kolikaja/apps/api/internal/config"
	httpapi "github.com/madarlevi/kolikaja/apps/api/internal/http"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/migrator"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/secretfile"
	"github.com/madarlevi/kolikaja/apps/api/internal/stockphotos"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.FromEnvironment()
	if err != nil {
		return err
	}
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var logger *slog.Logger
	if cfg.Env == "production" {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, opts))
	} else {
		logger = slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	slog.SetDefault(logger)
	// LogValue lists only non-secret settings.
	logger.Info("starting", "version", version, "config", cfg.LogValue())
	for _, w := range cfg.Warnings() {
		logger.Warn(w)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Without JWT_SECRET the key lives in the data directory: generated on the first start,
	// reused afterwards (docs/DECISIONS.md T-65). The value is never logged.
	if cfg.JWTSecret == nil {
		secret, created, err := secretfile.LoadOrCreate(cfg.DataDir, "jwt_secret", 48)
		if err != nil {
			return fmt.Errorf("JWT signing key: %w (set JWT_SECRET or make DATA_DIR writable)", err)
		}
		cfg.JWTSecret = secret
		if created {
			logger.Info("generated a new JWT signing key", "data_dir", cfg.DataDir)
		}
	}
	if cfg.MigrateOnStart {
		if err := migrator.Up(ctx, cfg.DatabaseURL, logger); err != nil {
			return fmt.Errorf("database migrations: %w", err)
		}
	}

	pool, err := connect(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Internet photos for dishes without a user photo (docs/DECISIONS.md T-69, T-74): the sources
	// the operator allows; those that need a key only with one. The User-Agent names the software
	// and its source code, never the operator.
	stock := stockphotos.New(pool, stockphotos.Options{
		AccessKey: cfg.UnsplashAccessKey, AppName: cfg.UnsplashAppName, RequestsPerHour: cfg.UnsplashRequestsPerHour,
		Sources: cfg.OfferedStockSources(), PexelsKey: cfg.PexelsAPIKey, PixabayKey: cfg.PixabayAPIKey,
		Budgets: cfg.SourceRequestsPerHour, DataDir: cfg.DataDir,
		UserAgent: "KoliKaja/" + version + " (+" + cfg.SourceCodeURL + ")",
		Now:       time.Now, Logger: logger,
	})
	// The worker stops before the pool closes (deferred functions run in reverse order).
	var workers sync.WaitGroup
	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer func() {
		stopWorkers()
		workers.Wait()
		_ = stock.Close()
	}()
	if stock.Available() {
		workers.Add(1)
		go func() {
			defer workers.Done()
			stock.Run(workerCtx)
		}()
	}

	handler, err := httpapi.NewRouter(httpapi.Deps{
		Config: *cfg, Pool: pool, Logger: logger, Now: time.Now, ServerVersion: version, StockPhotos: stock,
	})
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.HTTPAddr)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// connect retries for a while so that the API can start before the database is ready.
func connect(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*pgxpool.Pool, error) {
	deadline := time.Now().Add(60 * time.Second)
	for {
		pool, err := db.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns, cfg.DBStatementTimeout)
		if err == nil {
			return pool, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, fmt.Errorf("database unavailable: %w", err)
		}
		logger.Warn("database not ready, retrying", "error", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func healthcheck() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		port = "8080"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	probe := "http://" + net.JoinHostPort("127.0.0.1", port) + "/readyz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probe, nil) // #nosec G704 -- loopback probe of this container.
	if err != nil {
		return 1
	}
	resp, err := http.DefaultClient.Do(req) // #nosec G704 G107 -- loopback probe of this container; the port comes from its own HTTP_ADDR.
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
