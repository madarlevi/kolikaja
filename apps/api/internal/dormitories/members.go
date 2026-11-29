// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package dormitories

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/httpx"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// Member is the contract schema Member.
type Member struct {
	User     userref.UserRef `json:"user"`
	Role     string          `json:"role"`
	Trusted  bool            `json:"is_trusted_reviewer"`
	JoinedAt time.Time       `json:"joined_at"`
}

// MemberPage is the contract schema MemberPage.
type MemberPage struct {
	Data       []Member `json:"data"`
	NextCursor *string  `json:"next_cursor"`
}

// MemberProfile is the contract schema MemberProfile; statistics come from this dormitory only.
type MemberProfile struct {
	Member
	Stats      map[string]any `json:"stats"`
	Reputation map[string]any `json:"reputation"`
}

// UpdateMemberRequest is the contract schema UpdateMemberRequest.
type UpdateMemberRequest struct {
	Role    httpx.Optional[string] `json:"role"`
	Trusted httpx.Optional[bool]   `json:"is_trusted_reviewer"`
}

type memberCursor struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

// ListMembers lists active members (moderators and above), ordered by display name.
func (s *Service) ListMembers(ctx context.Context, p principal.Principal, id uuid.UUID, role, query, cursor string, limit int) (MemberPage, error) {
	if _, err := authz.Access(ctx, s.pool, p, id, authz.RoleModerator); err != nil {
		return MemberPage{}, err
	}
	var v validate.Collector
	if role != "" {
		v.OneOf("role", role, authz.RoleMember, authz.RoleModerator, authz.RoleAdmin)
	}
	query = validate.Text(query)
	if query != "" {
		v.Length("q", query, 1, 100, false)
	}
	if err := v.Err(); err != nil {
		return MemberPage{}, err
	}
	var after *memberCursor
	if cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		var c memberCursor
		if err != nil || len(cursor) > 300 || json.Unmarshal(b, &c) != nil || c.ID == uuid.Nil {
			return MemberPage{}, apierror.BadRequestf("Invalid cursor.")
		}
		after = &c
	}
	var afterName *string
	var afterID *uuid.UUID
	if after != nil {
		afterName, afterID = &after.Name, &after.ID
	}
	pattern := ""
	if query != "" {
		pattern = "%" + escapeLike(query) + "%"
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.display_name, u.deleted_at IS NOT NULL, m.role, m.is_trusted_reviewer, m.joined_at, lower(coalesce(u.display_name, ''))
		FROM dormitory_members m JOIN users u ON u.id = m.user_id
		WHERE m.dormitory_id = $1 AND m.left_at IS NULL
		  AND ($2::text IS NULL OR m.role = $2)
		  AND ($3::text IS NULL OR u.display_name ILIKE $3 ESCAPE '\')
		  AND ($4::text IS NULL OR (lower(coalesce(u.display_name, '')), u.id) > ($4::text, $5::uuid))
		ORDER BY lower(coalesce(u.display_name, '')), u.id
		LIMIT $6`, id, nilIfEmpty(role), nilIfEmpty(pattern), afterName, afterID, limit+1)
	if err != nil {
		return MemberPage{}, fmt.Errorf("dormitories: members: %w", err)
	}
	defer rows.Close()
	page := MemberPage{Data: []Member{}}
	var keys []memberCursor
	for rows.Next() {
		var m Member
		var uid uuid.UUID
		var name *string
		var deleted bool
		var key memberCursor
		if err := rows.Scan(&uid, &name, &deleted, &m.Role, &m.Trusted, &m.JoinedAt, &key.Name); err != nil {
			return MemberPage{}, fmt.Errorf("dormitories: members scan: %w", err)
		}
		m.User, m.JoinedAt, key.ID = userref.New(uid, name, deleted), m.JoinedAt.UTC(), uid
		page.Data = append(page.Data, m)
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return MemberPage{}, err
	}
	if len(page.Data) > limit {
		page.Data = page.Data[:limit]
		b, _ := json.Marshal(keys[limit-1])
		next := base64.RawURLEncoding.EncodeToString(b)
		page.NextCursor = &next
	}
	return page, nil
}

func loadMember(ctx context.Context, q db.Querier, dormitoryID, userID uuid.UUID, lock bool) (Member, error) {
	var m Member
	var name *string
	var deleted bool
	sql := `SELECT u.display_name, u.deleted_at IS NOT NULL, m.role, m.is_trusted_reviewer, m.joined_at
		FROM dormitory_members m JOIN users u ON u.id = m.user_id
		WHERE m.dormitory_id = $1 AND m.user_id = $2 AND m.left_at IS NULL`
	if lock {
		sql += ` FOR UPDATE OF m`
	}
	err := q.QueryRow(ctx, sql, dormitoryID, userID).Scan(&name, &deleted, &m.Role, &m.Trusted, &m.JoinedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, apierror.ErrNotFound
	}
	if err != nil {
		return m, fmt.Errorf("dormitories: member: %w", err)
	}
	m.User, m.JoinedAt = userref.New(userID, name, deleted), m.JoinedAt.UTC()
	return m, nil
}

// GetMember returns a member's profile; statistics count only this dormitory.
func (s *Service) GetMember(ctx context.Context, p principal.Principal, id, userID uuid.UUID) (MemberProfile, error) {
	if _, err := authz.Access(ctx, s.pool, p, id, authz.RoleMember); err != nil {
		return MemberProfile{}, err
	}
	m, err := loadMember(ctx, s.pool, id, userID, false)
	if err != nil {
		return MemberProfile{}, err
	}
	var ratings, recommendations int
	if err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM ratings WHERE dormitory_id = $1 AND user_id = $2 AND deleted_at IS NULL)::int,
		       (SELECT count(*) FROM recommendations WHERE dormitory_id = $1 AND user_id = $2)::int`,
		id, userID).Scan(&ratings, &recommendations); err != nil {
		return MemberProfile{}, fmt.Errorf("dormitories: member stats: %w", err)
	}
	return MemberProfile{
		Member:     m,
		Stats:      map[string]any{"rating_count": ratings, "recommendation_count": recommendations},
		Reputation: map[string]any{"is_trusted_reviewer": m.Trusted},
	}, nil
}

// UpdateMember changes a member's role (administrators) or trusted-reviewer flag
// (moderators and above). Nobody changes themselves or a member with an equal or higher
// role; the last administrator cannot be demoted (kept as defense in depth); a demoted
// administrator's API keys and invitations are revoked.
func (s *Service) UpdateMember(ctx context.Context, p principal.Principal, id, userID uuid.UUID, req UpdateMemberRequest) (Member, error) {
	caller, err := authz.Access(ctx, s.pool, p, id, authz.RoleModerator)
	if err != nil {
		return Member{}, err
	}
	if !req.Role.Set && !req.Trusted.Set {
		return Member{}, errEmptyUpdate()
	}
	var v validate.Collector
	if req.Role.Set {
		if req.Role.Null {
			v.Add("role", "invalid_value")
		} else {
			v.OneOf("role", req.Role.Value, authz.RoleMember, authz.RoleModerator, authz.RoleAdmin)
		}
	}
	if req.Trusted.Set && req.Trusted.Null {
		v.Add("is_trusted_reviewer", "invalid_value")
	}
	if err := v.Err(); err != nil {
		return Member{}, err
	}
	if userID == p.UserID {
		return Member{}, apierror.Forbiddenf("You cannot change your own role or reviewer status.")
	}
	if req.Role.Set && caller.Role != authz.RoleAdmin {
		return Member{}, apierror.Forbiddenf("Only administrators can change roles.")
	}
	if err := authz.Writable(ctx, s.pool, p, id); err != nil {
		return Member{}, err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock order (dormitory, then member rows) matches Leave, see lockAdmins.
		if err := lockAdmins(ctx, tx, id); err != nil {
			return err
		}
		// The caller's role is re-read under the lock: a concurrent demotion must not leave a
		// window in which the old role still counts.
		current, err := callerRole(ctx, tx, id, p.UserID)
		if err != nil {
			return err
		}
		if req.Role.Set && current != authz.RoleAdmin {
			return apierror.Forbiddenf("Only administrators can change roles.")
		}
		target, err := loadMember(ctx, tx, id, userID, true)
		if err != nil {
			return err
		}
		// Nobody acts on an equal or higher role, administrators included: an administrator
		// cannot demote another administrator (ARCHITECTURE §5.2, DECISIONS T-57).
		if authz.AtLeast(target.Role, current) {
			return apierror.Forbiddenf("You cannot change a member with an equal or higher role.")
		}
		role, trusted := target.Role, target.Trusted
		if req.Role.Set {
			role = req.Role.Value
		}
		if req.Trusted.Set {
			trusted = req.Trusted.Value
		}
		if target.Role == authz.RoleAdmin && role != authz.RoleAdmin {
			if err := ensureOtherAdmin(ctx, tx, id, userID, false); err != nil {
				return err
			}
			if err := revokeCredentialsOf(ctx, tx, id, userID, p.UserID, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE dormitory_members SET role = $3, is_trusted_reviewer = $4, updated_at = $5
			WHERE dormitory_id = $1 AND user_id = $2 AND left_at IS NULL`, id, userID, role, trusted, now); err != nil {
			return fmt.Errorf("dormitories: update member: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did, uid := id, userID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "member.updated", "user", &uid
		e.Metadata = map[string]any{"from_role": target.Role, "role": role, "is_trusted_reviewer": trusted}
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return Member{}, err
	}
	return loadMember(ctx, s.pool, id, userID, false)
}

// callerRole re-reads the caller's role inside a transaction that holds lockAdmins; a
// caller who lost moderator rights in the meantime gets 403, one who left gets 404.
func callerRole(ctx context.Context, tx pgx.Tx, dormitoryID, userID uuid.UUID) (string, error) {
	m, err := loadMember(ctx, tx, dormitoryID, userID, true)
	if err != nil {
		return "", err
	}
	if !authz.AtLeast(m.Role, authz.RoleModerator) {
		return "", apierror.Forbiddenf("This action requires the moderator role.")
	}
	return m.Role, nil
}

// RemoveMember ends another member's membership. Nobody removes a user with an equal or
// higher role (so administrators cannot be removed, and moderators remove only members).
func (s *Service) RemoveMember(ctx context.Context, p principal.Principal, id, userID uuid.UUID) error {
	if _, err := authz.Access(ctx, s.pool, p, id, authz.RoleModerator); err != nil {
		return err
	}
	if userID == p.UserID {
		return apierror.Forbiddenf("Use leave to end your own membership.")
	}
	if err := authz.Writable(ctx, s.pool, p, id); err != nil {
		return err
	}
	now := s.now().UTC()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Same lock order as UpdateMember and Leave; the caller's role is re-read under it.
		if err := lockAdmins(ctx, tx, id); err != nil {
			return err
		}
		current, err := callerRole(ctx, tx, id, p.UserID)
		if err != nil {
			return err
		}
		target, err := loadMember(ctx, tx, id, userID, true)
		if err != nil {
			return err
		}
		if authz.AtLeast(target.Role, current) {
			return apierror.Forbiddenf("You cannot remove a member with an equal or higher role.")
		}
		if _, err := tx.Exec(ctx, `UPDATE dormitory_members SET left_at = $3, leave_reason = 'removed', removed_by = $4, updated_at = $3
			WHERE dormitory_id = $1 AND user_id = $2 AND left_at IS NULL`, id, userID, now, p.UserID); err != nil {
			return fmt.Errorf("dormitories: remove member: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did, uid := id, userID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "member.removed", "user", &uid
		return audit.Write(ctx, tx, e)
	})
}
