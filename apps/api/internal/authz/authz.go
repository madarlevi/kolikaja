// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package authz implements the server-side membership and role checks that every
// dormitory-scoped operation runs before touching data (docs/ARCHITECTURE.md §5.3,
// .claude/skills/authz-tenant-isolation). Roles come only from dormitory_members.
package authz

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
)

// Dormitory roles in ascending order.
const (
	RoleMember    = "member"
	RoleModerator = "moderator"
	RoleAdmin     = "admin"
)

var rank = map[string]int{RoleMember: 1, RoleModerator: 2, RoleAdmin: 3}

// Rank returns the order of a role (member 1, moderator 2, admin 3; 0 for anything else).
func Rank(role string) int { return rank[role] }

// AtLeast reports whether role is at least minRole.
func AtLeast(role, minRole string) bool { return rank[role] >= rank[minRole] && rank[role] > 0 }

// Membership is an active membership of a non-deleted dormitory.
type Membership struct {
	Role     string
	Trusted  bool
	JoinedAt time.Time
}

// Lookup returns the caller's active membership, or nil when there is none or the
// dormitory is deleted.
func Lookup(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID) (*Membership, error) {
	return lookup(ctx, q, dormitoryID, userID, false)
}

func lookup(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID, lock bool) (*Membership, error) {
	var m Membership
	sql := `
		SELECT m.role, m.is_trusted_reviewer, m.joined_at
		FROM dormitory_members m JOIN dormitories d ON d.id = m.dormitory_id
		WHERE m.dormitory_id = $1 AND m.user_id = $2 AND m.left_at IS NULL AND d.deleted_at IS NULL`
	if lock {
		sql += ` FOR SHARE OF m`
	}
	err := q.QueryRow(ctx, sql, dormitoryID, userID).Scan(&m.Role, &m.Trusted, &m.JoinedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("authz: membership: %w", err)
	}
	return &m, nil
}

// LockedRole returns the caller's active role with the membership row locked for the rest of
// the transaction; non-members (and members of a deleted dormitory) get 404.
func LockedRole(ctx context.Context, tx db.Querier, dormitoryID, userID uuid.UUID) (string, error) {
	m, err := lookup(ctx, tx, dormitoryID, userID, true)
	if err != nil {
		return "", err
	}
	if m == nil {
		return "", apierror.ErrNotFound
	}
	return m.Role, nil
}

const lastRoleQuery = `
	SELECT role FROM dormitory_members
	WHERE dormitory_id = $1 AND user_id = $2
	ORDER BY joined_at DESC
	LIMIT 1
	FOR SHARE`

// LastRole returns the role of the user's latest membership in the dormitory, current or former
// (locked for the transaction), and "" when they were never a member. Rank rules about another
// user use it, so leaving or being banned does not lower someone's rank (T-72).
func LastRole(ctx context.Context, tx db.Querier, dormitoryID, userID uuid.UUID) (string, error) {
	var role string
	err := tx.QueryRow(ctx, lastRoleQuery, dormitoryID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("authz: last role: %w", err)
	}
	return role, nil
}

// Require returns the membership when the caller has at least minRole. Non-members get
// 404 (existence is not revealed); members below the role get 403.
func Require(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID, minRole string) (*Membership, error) {
	m, err := Lookup(ctx, q, dormitoryID, userID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, apierror.ErrNotFound
	}
	if !AtLeast(m.Role, minRole) {
		return nil, apierror.Forbiddenf("This action requires the " + minRole + " role.")
	}
	return m, nil
}

// RequireLocked is Require inside a transaction: the caller's membership row stays locked
// (FOR SHARE) until commit, so a concurrent role change or removal waits for this
// transaction and then sees its writes.
func RequireLocked(ctx context.Context, tx db.Querier, dormitoryID, userID uuid.UUID, minRole string) error {
	m, err := lookup(ctx, tx, dormitoryID, userID, true)
	if err != nil {
		return err
	}
	if m == nil {
		return apierror.ErrNotFound
	}
	if !AtLeast(m.Role, minRole) {
		return apierror.Forbiddenf("This action requires the " + minRole + " role.")
	}
	return nil
}

// RequireWritable returns 403 suspended while the user has an active suspension in the
// dormitory or instance-wide (read-only mode, docs/ARCHITECTURE.md §5.4).
func RequireWritable(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID) error {
	var suspended bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_sanctions
			WHERE user_id = $1 AND kind = 'suspension' AND revoked_at IS NULL
			  AND (dormitory_id = $2 OR dormitory_id IS NULL)
			  AND starts_at <= now() AND (ends_at IS NULL OR ends_at > now()))`,
		userID, dormitoryID).Scan(&suspended)
	if err != nil {
		return fmt.Errorf("authz: suspension: %w", err)
	}
	if suspended {
		return apierror.ForbiddenCode(apierror.Suspended, "Your account is read-only in this dormitory for now.")
	}
	return nil
}

// ActiveBan reports whether the user is banned from the dormitory.
func ActiveBan(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID) (bool, error) {
	var banned bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_sanctions
			WHERE user_id = $1 AND dormitory_id = $2 AND kind = 'ban' AND revoked_at IS NULL
			  AND starts_at <= now() AND (ends_at IS NULL OR ends_at > now()))`,
		userID, dormitoryID).Scan(&banned)
	if err != nil {
		return false, fmt.Errorf("authz: ban: %w", err)
	}
	return banned, nil
}

// Access authorizes p on dormitoryID. Users need an active membership with at least minRole.
// API keys must belong to this dormitory (otherwise 404) and hold one of scopes (otherwise
// 403; no scopes means the operation is closed to keys). A key with menus:write acts with the
// moderator role, other keys with the member role (docs/ARCHITECTURE.md §4.7).
func Access(ctx context.Context, q db.Querier, p principal.Principal, dormitoryID uuid.UUID, minRole string, scopes ...string) (*Membership, error) {
	if p.APIKey == nil {
		return Require(ctx, q, dormitoryID, p.UserID, minRole)
	}
	// Instance service keys (no dormitory) never act on dormitory routes.
	if p.APIKey.DormitoryID == uuid.Nil || p.APIKey.DormitoryID != dormitoryID {
		return nil, apierror.ErrNotFound
	}
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM dormitories WHERE id = $1 AND deleted_at IS NULL)`,
		dormitoryID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("authz: dormitory: %w", err)
	}
	if !exists {
		return nil, apierror.ErrNotFound
	}
	if len(scopes) == 0 || !p.APIKey.HasScope(scopes...) {
		return nil, apierror.Forbiddenf("The API key does not have the scope this operation needs.")
	}
	role := RoleMember
	if p.APIKey.HasScope("menus:write") {
		role = RoleModerator
	}
	m := &Membership{Role: role}
	if !AtLeast(m.Role, minRole) {
		return nil, apierror.Forbiddenf("This action requires the " + minRole + " role.")
	}
	return m, nil
}

// Writable is RequireWritable for users; API keys are never suspended.
func Writable(ctx context.Context, q db.Querier, p principal.Principal, dormitoryID uuid.UUID) error {
	if p.APIKey != nil {
		return nil
	}
	return RequireWritable(ctx, q, dormitoryID, p.UserID)
}

// KeyID returns the API key ID of p, or nil for users.
func KeyID(p principal.Principal) *uuid.UUID {
	if p.APIKey == nil {
		return nil
	}
	id := p.APIKey.ID
	return &id
}
