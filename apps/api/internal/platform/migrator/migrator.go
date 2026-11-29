// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package migrator applies the embedded database migrations. The API runs it on start-up
// (MIGRATE_ON_START, default true) and cmd/migrate offers it as a command. golang-migrate
// takes a database lock, so several starting processes cannot apply a migration twice.
package migrator

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/migrations"
)

// Up waits for the database, applies all pending migrations and logs the schema version.
// A dirty schema is an error (restore a backup or fix the failed migration manually).
func Up(ctx context.Context, dsn string, logger *slog.Logger) error {
	return run(ctx, dsn, logger, true)
}

// Version waits for the database and logs the schema version without changing it.
func Version(ctx context.Context, dsn string, logger *slog.Logger) error {
	return run(ctx, dsn, logger, false)
}

func run(ctx context.Context, dsn string, logger *slog.Logger, up bool) error {
	if err := WaitForDatabase(ctx, dsn, logger); err != nil {
		return err
	}
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return err
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, toPgx5(dsn))
	if err != nil {
		return errors.New("cannot open the migration target (check the database settings)")
	}
	defer func() { _, _ = m.Close() }()

	if up {
		start := time.Now()
		if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return err
		}
		logger.Info("migrations applied", "duration_ms", time.Since(start).Milliseconds())
	}
	v, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		logger.Info("schema version", "version", 0)
		return nil
	}
	if err != nil {
		return err
	}
	logger.Info("schema version", "version", v, "dirty", dirty)
	if dirty {
		return errors.New("the schema is dirty; restore a backup or fix the failed migration manually")
	}
	return nil
}

func toPgx5(dsn string) string {
	for _, scheme := range []string{"postgres://", "postgresql://"} {
		if strings.HasPrefix(dsn, scheme) {
			return "pgx5://" + strings.TrimPrefix(dsn, scheme)
		}
	}
	return dsn
}

// WaitForDatabase retries for up to a minute so that the process can start before the
// database is ready (Compose starts both at the same time).
func WaitForDatabase(ctx context.Context, dsn string, logger *slog.Logger) error {
	deadline := time.Now().Add(60 * time.Second)
	for {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		conn, err := pgx.Connect(attempt, dsn)
		if err == nil {
			err = conn.Ping(attempt)
			_ = conn.Close(attempt)
		}
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return errors.New("database unavailable")
		}
		logger.Warn("database not ready, retrying")
		select {
		case <-ctx.Done():
			return errors.New("database unavailable")
		case <-time.After(2 * time.Second):
		}
	}
}
