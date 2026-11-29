// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
)

// First-run setup (docs/DECISIONS.md T-65): a new instance has no account at all; the first
// account is created through completeSetup and becomes the global administrator. Registration
// waits until then. Setup is open only while the users table is empty. Accounts are never
// hard-deleted (deletion leaves a tombstone row, ARCHITECTURE §4.8), so setup can never open
// again on an instance that has been used, not even when every administrator is gone.

var (
	errSetupRequired  = apierror.ForbiddenCode(apierror.SetupRequired, "This instance is not set up yet; the operator creates the first administrator account first.")
	errSetupCompleted = apierror.ConflictCode(apierror.SetupCompleted, "This instance is already set up.")
	errSetupHost      = apierror.ForbiddenCode(apierror.SetupHostNotAllowed,
		"Open this instance by its IP address (for example http://192.168.1.10:8080) or by the address in PUBLIC_BASE_URL to complete the setup.")
)

// SetupHostAllowed reports whether the first-run setup may be completed through a request
// sent to host (the Host header). A DNS-rebinding page has to use a public DNS name that the
// attacker controls, so only addresses such a page cannot use are accepted: IP literals,
// localhost, single-label names (a NAS called "nas"), the private-use suffixes .local, .lan,
// .home.arpa and .internal, and the host of PUBLIC_BASE_URL (publicHost, may be empty).
func SetupHostAllowed(host, publicHost string) bool {
	h := normalizeHost(host)
	if h == "" {
		return false
	}
	if p := normalizeHost(publicHost); p != "" && h == p {
		return true
	}
	if _, err := netip.ParseAddr(h); err == nil {
		return true
	}
	if h == "localhost" || !strings.Contains(h, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".lan", ".home.arpa", ".internal"} {
		if strings.HasSuffix(h, suffix) && len(h) > len(suffix) {
			return true
		}
	}
	return false
}

// normalizeHost strips the port and IPv6 brackets, lower-cases the name and removes one
// trailing dot ("Example.LAN.:8080" -> "example.lan", "[::1]:80" -> "::1").
func normalizeHost(host string) string {
	h := strings.TrimSpace(host)
	if hp, _, err := net.SplitHostPort(h); err == nil {
		h = hp
	}
	h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if strings.ContainsAny(h, "/ @") {
		return ""
	}
	return h
}

// setupLockKey serializes concurrent setup attempts (pg_advisory_xact_lock).
const setupLockKey int64 = 0x6b6f6c696b616a61 // "kolikaja"

const (
	sqlAnyUser          = `SELECT EXISTS (SELECT 1 FROM users)`
	sqlSetupLock        = `SELECT pg_advisory_xact_lock($1)`
	sqlInsertFirstAdmin = `
		INSERT INTO users (id, email, password_hash, display_name, locale, is_global_admin, password_changed_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, true, $6, $6, $6)`
)

// setupDone caches the answer once an account exists; it can never become false again.
type setupFlag struct{ done atomic.Bool }

// SetupRequired reports whether the instance still needs its first administrator.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	if s.setup.done.Load() {
		return false, nil
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, sqlAnyUser).Scan(&exists); err != nil {
		return false, fmt.Errorf("auth: setup state: %w", err)
	}
	if exists {
		s.setup.done.Store(true)
	}
	return !exists, nil
}

// CompleteSetup creates the first account as global administrator. It does not log in.
func (s *Service) CompleteSetup(ctx context.Context, req RegisterRequest, client ClientInfo) (CurrentUser, error) {
	if required, err := s.SetupRequired(ctx); err != nil {
		return CurrentUser{}, err
	} else if !required {
		return CurrentUser{}, errSetupCompleted
	}
	reg, err := s.validateRegistration(ctx, req)
	if err != nil {
		return CurrentUser{}, err
	}
	now := s.now().UTC()
	// READ COMMITTED on purpose: every statement takes a new snapshot, so the re-check after
	// pg_advisory_xact_lock sees an account committed by a concurrent setup that held the lock
	// before us. Under REPEATABLE READ the snapshot could predate that commit.
	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, sqlSetupLock, setupLockKey); err != nil {
			return fmt.Errorf("auth: setup lock: %w", err)
		}
		var exists bool
		if err := tx.QueryRow(ctx, sqlAnyUser).Scan(&exists); err != nil {
			return fmt.Errorf("auth: setup state: %w", err)
		}
		if exists {
			return errSetupCompleted
		}
		if _, err := tx.Exec(ctx, sqlInsertFirstAdmin, reg.id, reg.email, reg.hash, reg.name, reg.locale, now); err != nil {
			if db.Is(err, db.UniqueViolation, "users_email_key") {
				return errSetupCompleted
			}
			return fmt.Errorf("auth: insert first administrator: %w", err)
		}
		id := reg.id
		var network *netip.Prefix
		if client.Network != nil {
			if p, err := netip.ParsePrefix(*client.Network); err == nil {
				network = &p
			}
		}
		return audit.Write(ctx, tx, audit.Entry{
			ActorType: audit.ActorUser, ActorUserID: &id, Action: "admin.global_admin_granted",
			TargetType: "user", TargetID: &id, RequestID: client.RequestID, Network: network,
			Metadata: map[string]any{"via": "setup"},
		})
	})
	if err != nil {
		if errors.Is(err, errSetupCompleted) {
			s.setup.done.Store(true)
		}
		return CurrentUser{}, err
	}
	s.setup.done.Store(true)
	return currentUser(ctx, s.pool, reg.id)
}

// registration is a validated RegisterRequest with the password already hashed.
type registration struct {
	id                        uuid.UUID
	email, hash, name, locale string
}
