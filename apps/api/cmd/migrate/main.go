// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Command migrate applies the embedded database migrations. The API applies them itself on
// start-up (MIGRATE_ON_START, default true); this command is for operators who disable that
// or want to check the schema version.
//
//	migrate up        apply all pending migrations (default)
//	migrate version   print the current schema version
//
// Reverting migrations is intentionally not offered here; restore a backup instead
// (docs/ARCHITECTURE.md §15).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/madarlevi/kolikaja/apps/api/internal/config"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/migrator"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if err := run(cmd, logger); err != nil {
		logger.Error("migrate failed", "error", err)
		os.Exit(1)
	}
}

func run(cmd string, logger *slog.Logger) error {
	if cmd != "up" && cmd != "version" {
		return fmt.Errorf("unknown command %q (use up or version)", cmd)
	}
	dsn, err := config.LoadDatabaseURL(os.Getenv, func(p string) ([]byte, error) { return os.ReadFile(filepath.Clean(p)) })
	if err != nil {
		return err
	}
	if cmd == "up" {
		return migrator.Up(context.Background(), dsn, logger)
	}
	return migrator.Version(context.Background(), dsn, logger)
}
