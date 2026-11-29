// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package dormitories

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/madarlevi/kolikaja/apps/api/internal/audit"
	"github.com/madarlevi/kolikaja/apps/api/internal/authz"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/apierror"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/db"
	"github.com/madarlevi/kolikaja/apps/api/internal/platform/validate"
	"github.com/madarlevi/kolikaja/apps/api/internal/principal"
	"github.com/madarlevi/kolikaja/apps/api/internal/userref"
)

// Invitation is the contract schema Invitation.
type Invitation struct {
	ID        uuid.UUID       `json:"id"`
	Label     *string         `json:"label"`
	CodeHint  string          `json:"code_hint"`
	MaxUses   *int            `json:"max_uses"`
	UseCount  int             `json:"use_count"`
	ExpiresAt time.Time       `json:"expires_at"`
	CreatedAt time.Time       `json:"created_at"`
	CreatedBy userref.UserRef `json:"created_by"`
	RevokedAt *time.Time      `json:"revoked_at"`
	Status    string          `json:"status"`
}

// InvitationPage is the contract schema InvitationPage.
type InvitationPage struct {
	Data       []Invitation `json:"data"`
	NextCursor *string      `json:"next_cursor"`
}

// CreateInvitationRequest is the contract schema CreateInvitationRequest.
type CreateInvitationRequest struct {
	Label         *string `json:"label"`
	MaxUses       *int    `json:"max_uses"`
	ExpiresInDays *int    `json:"expires_in_days"`
}

// InvitationCodeRequest is the contract schema InvitationCodeRequest.
type InvitationCodeRequest struct {
	Code string `json:"code"`
}

// InvitationPreview is the contract schema InvitationPreview.
type InvitationPreview struct {
	Dormitory Summary   `json:"dormitory"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Crockford base32 without I, L, O and U (docs/DECISIONS.md T-18).
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// newInvitationCode returns 16 characters (80 random bits) formatted XXXX-XXXX-XXXX-XXXX.
func newInvitationCode() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, x := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(crockford[int(x)%len(crockford)])
	}
	return sb.String(), nil
}

// normalizeCode removes separators, upper-cases and maps the Crockford look-alikes; it
// returns "" when the result is not 16 valid characters.
func normalizeCode(raw string) string {
	var sb strings.Builder
	for _, r := range strings.ToUpper(raw) {
		switch r {
		case ' ', '-':
			continue
		case 'I', 'L':
			r = '1'
		case 'O':
			r = '0'
		}
		if !strings.ContainsRune(crockford, r) {
			return ""
		}
		sb.WriteRune(r)
	}
	if sb.Len() != 16 {
		return ""
	}
	return sb.String()
}

func hashCode(normalized string) []byte {
	sum := sha256.Sum256([]byte(normalized))
	return sum[:]
}

var errInvitationInvalid = apierror.New(404, apierror.InvitationInvalid, "This invitation code is not valid.")

// Complete queries are constants (compile-time concatenation only, never input).
const (
	selectInvitationByID = selectInvitations + ` WHERE i.id = $1 AND i.dormitory_id = $2`
	selectInvitationPage = selectInvitations + `
		WHERE i.dormitory_id = $1 AND ($2::timestamptz IS NULL OR (i.created_at, i.id) < ($2::timestamptz, $3::uuid))
		ORDER BY i.created_at DESC, i.id DESC LIMIT $4`
)

const selectInvitations = `
	SELECT i.id, i.label, i.code_hint, i.max_uses, i.use_count, i.expires_at, i.created_at, u.id, u.display_name,
	       u.deleted_at IS NOT NULL, i.revoked_at
	FROM invitations i JOIN users u ON u.id = i.created_by`

func (s *Service) scanInvitation(row pgx.Row) (Invitation, error) {
	var inv Invitation
	var uid uuid.UUID
	var name *string
	var deleted bool
	if err := row.Scan(&inv.ID, &inv.Label, &inv.CodeHint, &inv.MaxUses, &inv.UseCount, &inv.ExpiresAt, &inv.CreatedAt,
		&uid, &name, &deleted, &inv.RevokedAt); err != nil {
		return inv, err
	}
	inv.CreatedBy = userref.New(uid, name, deleted)
	switch {
	case inv.RevokedAt != nil:
		inv.Status = "revoked"
	case !inv.ExpiresAt.After(s.now()):
		inv.Status = "expired"
	case inv.MaxUses != nil && inv.UseCount >= *inv.MaxUses:
		inv.Status = "exhausted"
	default:
		inv.Status = "active"
	}
	return inv, nil
}

// CreateInvitation creates a code (administrators); the full code is returned only here and
// always grants the member role.
func (s *Service) CreateInvitation(ctx context.Context, p principal.Principal, id uuid.UUID, req CreateInvitationRequest) (Invitation, string, error) {
	if err := s.adminWriter(ctx, p, id); err != nil {
		return Invitation{}, "", err
	}
	var v validate.Collector
	label := optionalText(&v, "label", req.Label, 1, 100, false)
	if req.MaxUses != nil && (*req.MaxUses < 1 || *req.MaxUses > 10000) {
		v.Add("max_uses", "out_of_range")
	}
	days := 14
	if req.ExpiresInDays != nil {
		days = *req.ExpiresInDays
		if days < 1 || days > 180 {
			v.Add("expires_in_days", "out_of_range")
		}
	}
	if err := v.Err(); err != nil {
		return Invitation{}, "", err
	}
	code, err := newInvitationCode()
	if err != nil {
		return Invitation{}, "", err
	}
	normalized := normalizeCode(code)
	invID, err := uuid.NewV7()
	if err != nil {
		return Invitation{}, "", err
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Re-check the role with the caller's membership row locked, so that a concurrent
		// demotion or leave (which revokes the caller's codes) cannot miss this code.
		if err := authz.RequireLocked(ctx, tx, id, p.UserID, authz.RoleAdmin); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO invitations (id, dormitory_id, code_hash, code_hint, label, max_uses, expires_at, created_by, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			invID, id, hashCode(normalized), normalized[12:], label, req.MaxUses, now.AddDate(0, 0, days), p.UserID, now); err != nil {
			return fmt.Errorf("dormitories: insert invitation: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did, iid := id, invID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "invitation.created", "invitation", &iid
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return Invitation{}, "", err
	}
	inv, err := s.scanInvitation(s.pool.QueryRow(ctx, selectInvitationByID, invID, id))
	return inv, code, err
}

type invitationCursor struct {
	At time.Time `json:"t"`
	ID uuid.UUID `json:"i"`
}

// ListInvitations lists the dormitory's codes, newest first (administrators).
func (s *Service) ListInvitations(ctx context.Context, p principal.Principal, id uuid.UUID, cursor string, limit int) (InvitationPage, error) {
	if _, err := authz.Access(ctx, s.pool, p, id, authz.RoleAdmin); err != nil {
		return InvitationPage{}, err
	}
	var at *time.Time
	var afterID *uuid.UUID
	if cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		var c invitationCursor
		if err != nil || len(cursor) > 300 || json.Unmarshal(b, &c) != nil || c.ID == uuid.Nil {
			return InvitationPage{}, apierror.BadRequestf("Invalid cursor.")
		}
		at, afterID = &c.At, &c.ID
	}
	rows, err := s.pool.Query(ctx, selectInvitationPage, id, at, afterID, limit+1)
	if err != nil {
		return InvitationPage{}, fmt.Errorf("dormitories: invitations: %w", err)
	}
	defer rows.Close()
	page := InvitationPage{Data: []Invitation{}}
	for rows.Next() {
		inv, err := s.scanInvitation(rows)
		if err != nil {
			return InvitationPage{}, fmt.Errorf("dormitories: invitations scan: %w", err)
		}
		page.Data = append(page.Data, inv)
	}
	if err := rows.Err(); err != nil {
		return InvitationPage{}, err
	}
	if len(page.Data) > limit {
		page.Data = page.Data[:limit]
		last := page.Data[limit-1]
		b, _ := json.Marshal(invitationCursor{At: last.CreatedAt, ID: last.ID})
		next := base64.RawURLEncoding.EncodeToString(b)
		page.NextCursor = &next
	}
	return page, nil
}

// RevokeInvitation revokes a code of the dormitory (administrators).
func (s *Service) RevokeInvitation(ctx context.Context, p principal.Principal, id, invitationID uuid.UUID) error {
	if err := s.adminWriter(ctx, p, id); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invitations WHERE id = $1 AND dormitory_id = $2)`, invitationID, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return apierror.ErrNotFound
		}
		tag, err := tx.Exec(ctx, `UPDATE invitations SET revoked_at = $3, revoked_by = $4 WHERE id = $1 AND dormitory_id = $2 AND revoked_at IS NULL`,
			invitationID, id, s.now().UTC(), p.UserID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		e := audit.Actor(p.UserID, nil)
		did, iid := id, invitationID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "invitation.revoked", "invitation", &iid
		return audit.Write(ctx, tx, e)
	})
}

type validInvitation struct {
	ID, DormitoryID uuid.UUID
	ExpiresAt       time.Time
}

// findInvitation returns a usable invitation (not revoked, expired or exhausted, dormitory
// not deleted); every other case is the same 404 invitation_invalid.
func (s *Service) findInvitation(ctx context.Context, q db.Querier, raw string, lock bool) (validInvitation, error) {
	code := normalizeCode(raw)
	if code == "" {
		return validInvitation{}, errInvitationInvalid
	}
	sql := `SELECT i.id, i.dormitory_id, i.expires_at FROM invitations i JOIN dormitories d ON d.id = i.dormitory_id
		WHERE i.code_hash = $1 AND i.revoked_at IS NULL AND i.expires_at > $2 AND d.deleted_at IS NULL
		  AND (i.max_uses IS NULL OR i.use_count < i.max_uses)`
	if lock {
		sql += ` FOR UPDATE OF i`
	}
	var inv validInvitation
	err := q.QueryRow(ctx, sql, hashCode(code), s.now()).Scan(&inv.ID, &inv.DormitoryID, &inv.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return inv, errInvitationInvalid
	}
	if err != nil {
		return inv, fmt.Errorf("dormitories: invitation: %w", err)
	}
	return inv, nil
}

func summaryOf(d Dormitory, isMember bool) Summary {
	return Summary{ID: d.ID, Slug: d.Slug, Name: d.Name, City: d.City, Description: d.Description,
		Visibility: d.Visibility, JoinPolicy: d.JoinPolicy, MemberCount: d.MemberCount, IsMember: isMember}
}

// PreviewInvitation shows which dormitory a code belongs to without joining.
func (s *Service) PreviewInvitation(ctx context.Context, p principal.Principal, req InvitationCodeRequest) (InvitationPreview, error) {
	inv, err := s.findInvitation(ctx, s.pool, req.Code, false)
	if err != nil {
		return InvitationPreview{}, err
	}
	d, err := getDormitory(ctx, s.pool, inv.DormitoryID)
	if err != nil {
		return InvitationPreview{}, errInvitationInvalid
	}
	m, err := authz.Lookup(ctx, s.pool, inv.DormitoryID, p.UserID)
	if err != nil {
		return InvitationPreview{}, err
	}
	return InvitationPreview{Dormitory: summaryOf(d, m != nil), ExpiresAt: inv.ExpiresAt.UTC()}, nil
}

// RedeemInvitation joins the code's dormitory as member.
func (s *Service) RedeemInvitation(ctx context.Context, p principal.Principal, req InvitationCodeRequest) (Membership, error) {
	now := s.now().UTC()
	var dormitoryID uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		inv, err := s.findInvitation(ctx, tx, req.Code, true)
		if err != nil {
			return err
		}
		dormitoryID = inv.DormitoryID
		banned, err := authz.ActiveBan(ctx, tx, inv.DormitoryID, p.UserID)
		if err != nil {
			return err
		}
		if banned {
			return apierror.ForbiddenCode(apierror.Banned, "You are banned from this dormitory.")
		}
		if err := authz.RequireWritable(ctx, tx, inv.DormitoryID, p.UserID); err != nil {
			return err
		}
		memberID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO dormitory_members (id, dormitory_id, user_id, role, joined_via, invitation_id, joined_at, updated_at)
			VALUES ($1, $2, $3, 'member', 'invitation', $4, $5, $5)`, memberID, inv.DormitoryID, p.UserID, inv.ID, now)
		if db.Is(err, db.UniqueViolation, "dormitory_members_active_key") {
			return apierror.ConflictCode(apierror.AlreadyMember, "You are already a member of this dormitory.")
		}
		if err != nil {
			return fmt.Errorf("dormitories: redeem: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE invitations SET use_count = use_count + 1 WHERE id = $1`, inv.ID); err != nil {
			return fmt.Errorf("dormitories: invitation use: %w", err)
		}
		e := audit.Actor(p.UserID, nil)
		did, iid := inv.DormitoryID, inv.ID
		e.DormitoryID, e.Action, e.TargetType, e.TargetID = &did, "member.joined", "invitation", &iid
		return audit.Write(ctx, tx, e)
	})
	if err != nil {
		return Membership{}, err
	}
	d, err := getDormitory(ctx, s.pool, dormitoryID)
	if err != nil {
		return Membership{}, err
	}
	return Membership{Dormitory: summaryOf(d, true), Role: authz.RoleMember, JoinedAt: now}, nil
}
